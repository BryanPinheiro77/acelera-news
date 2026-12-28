package publication

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestSyntheticOfficialReleaseFlow(t *testing.T) {
	const sourceID = "synthetic-release-news"
	const releaseURL = "https://go.dev/doc/go1.99"
	const releaseTitle = "Go 1.99 introduces the synthetic example switch."
	const releaseSummary = "The switch is available in fixture mode only."
	const conflictingSummary = "The switch is available in all modes."
	const runID = "synthetic-release-run"
	const attemptID = "synthetic-release-check"
	source := sources.Source{ID: sourceID, Name: "Synthetic News", FeedURL: "https://news.invalid/feed",
		WebsiteURL: "https://news.invalid/", PermissionURL: "https://news.invalid/permissions"}
	candidate := articles.Candidate{ExternalID: "fixture-release", URL: "https://news.invalid/release",
		Title: releaseTitle, Summary: releaseSummary, Language: "en"}

	for _, test := range []struct {
		name, verdict, status, reason, excerpt string
		calls                                  int
		blockBudget, denyArticle, expired      bool
		accountRefused                         bool
		expiresDuringRights                    bool
		changeAfterAssessment                  string
		applyErr                               error
	}{
		{name: "supported", verdict: "supported", status: "published", reason: "offline_policy_satisfied", excerpt: releaseTitle + " " + releaseSummary, calls: 2},
		// ADR 0042: the supported title is published alone; the unsupported
		// summary sentence is never displayed.
		{name: "insufficient", verdict: "insufficient", status: "published", reason: "partial_summary", excerpt: releaseTitle, calls: 2},
		{name: "contradicted", verdict: "contradicted", status: "withheld", reason: "contradictory_evidence", excerpt: releaseTitle + " " + conflictingSummary, calls: 2},
		{name: "budget denied", blockBudget: true, status: "withheld", reason: "budget_exhausted"},
		// An exhausted provider balance or rejected key is not the article's
		// fault: it stops the round without spending an attempt (issue #224).
		{name: "provider account refused", accountRefused: true, status: "withheld", reason: "budget_exhausted"},
		{name: "source denied", denyArticle: true, status: "withheld", reason: "retrieval_failure"},
		{name: "expired evidence", expired: true, status: "withheld", reason: "retrieval_failure", excerpt: releaseTitle, calls: 1},
		{name: "expires during rights check", expiresDuringRights: true, status: "withheld", reason: "retrieval_failure", excerpt: releaseTitle, calls: 1},
		{name: "corrected during check", verdict: "supported", status: "withheld", reason: "stale_content",
			excerpt: releaseTitle + " " + releaseSummary, calls: 2, changeAfterAssessment: "correct"},
		{name: "withdrawn during check", verdict: "supported", status: "withdrawn", reason: "superseded_check",
			excerpt: releaseTitle + " " + releaseSummary, calls: 2, changeAfterAssessment: "withdraw"},
		{name: "publication write rejected", verdict: "supported", status: "withheld",
			excerpt: releaseTitle + " " + releaseSummary, calls: 2, applyErr: ErrUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, ctx, id := publicationFixture(t, source, candidate)
			store := articles.Store{Pool: s.pool}
			handler := httpapi.NewHandler(s.pool.Ping, store.ListPublished, nil, store.Discover)
			var version int
			var hash []byte
			must(t, s.pool.QueryRow(ctx, "SELECT content_version, content_hash FROM articles WHERE id=$1", id).Scan(&version, &hash))
			must(t, store.SetClassification(ctx, id, version, hash,
				articles.Classification{Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicDevelopment}}))
			assertReleaseFeed(t, handler)
			var work int
			must(t, s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM verification_attempts) +
				(SELECT count(*) FROM provider_attempts)`).Scan(&work))
			if work != 0 {
				t.Fatal("public GET initiated a verification attempt")
			}

			if test.blockBudget {
				_, err := s.pool.Exec(ctx, "INSERT INTO provider_budget_runs(id,used) VALUES($1,$2)", runID, providerbudget.PerRun)
				must(t, err)
			}
			if test.applyErr != nil {
				_, err := s.pool.Exec(ctx, `CREATE FUNCTION reject_release_fixture_event() RETURNS trigger AS $$
					BEGIN RAISE EXCEPTION 'synthetic publication event failure'; END; $$ LANGUAGE plpgsql;
					CREATE TRIGGER reject_release_fixture_event BEFORE INSERT ON publication_events
					FOR EACH ROW EXECUTE FUNCTION reject_release_fixture_event();`)
				must(t, err)
			}
			ledger := providerbudget.Store{Pool: s.pool}
			var now time.Time
			must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now))
			price := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
			providerCalls := 0
			call := func(ctx context.Context, operation string, response func() any) ([]byte, error) {
				providerCalls++
				return syntheticReleaseCall(t, ctx, ledger, price, runID, attemptID+"-"+operation, operation, response)
			}
			rightsChecked := false
			policy := evidenceretrieval.Policy{RunID: runID, Now: now, MaxAge: time.Minute,
				AllowsExcerpt: func(target sources.EvidenceTarget, text string) bool {
					if test.expiresDuringRights {
						rightsChecked = true
						time.Sleep(time.Second)
					}
					return target.URL == releaseURL && text == test.excerpt
				}}
			if test.expiresDuringRights {
				policy.MaxAge = time.Second
			}
			var classified []string
			services := CheckServices{
				AllowsArticle: func(capture verificationhistory.Capture) bool {
					return !test.denyArticle && capture.SourceID == sourceID && capture.OriginalURL == candidate.URL &&
						capture.Input.Title == candidate.Title && capture.Input.Summary == candidate.Summary
				},
				Extract: func(ctx context.Context, input verification.ExtractionInput) (verification.Extraction, error) {
					if test.accountRefused {
						return verification.Extraction{}, fmt.Errorf("synthetic balance refusal: %w", providerbudget.ErrAccount)
					}
					snapshot, err := input.SnapshotID()
					must(t, err)
					body, err := call(ctx, "extract", func() any {
						// The wire format carries quotes; RawMessage passes it through unchanged.
						encoded, err := verification.EncodeExtraction(verification.Extraction{ContractVersion: verification.ExtractionVersion, ContentSnapshot: snapshot,
							Claims: []verification.Claim{
								{ID: "title", Field: "title", End: len(input.Title), Kind: verification.KindSubjectFact, Subject: "Go"},
								{ID: "summary", Field: "summary", End: len(input.Summary), Kind: verification.KindSubjectFact, Subject: "Go"},
							}}, input)
						must(t, err)
						return json.RawMessage(encoded)
					})
					if err != nil {
						return verification.Extraction{}, err
					}
					return verification.DecodeExtraction(bytes.NewReader(body), input)
				},
				Retrieve: func(ctx context.Context, _ verificationhistory.Capture, _ []verification.Claim) ([]CheckEvidence, error) {
					// The observation and registry tier are synthetic fixture facts.
					capturePolicy := policy
					if test.expired {
						capturePolicy.Now = now.Add(-time.Hour)
					}
					if test.expiresDuringRights {
						must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&capturePolicy.Now))
						capturePolicy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return true }
					}
					snapshot, err := evidenceretrieval.Capture(capturePolicy, "go", evidenceretrieval.Observation{
						Origin: evidenceretrieval.DirectOrigin, RequestedURL: releaseURL, FinalURL: releaseURL,
						ObservedAt: capturePolicy.Now,
					}, test.excerpt)
					if err != nil {
						return nil, err
					}
					return []CheckEvidence{{ID: "release", Tier: verification.TierPrimary, Domain: "go.dev", Subject: "Go",
						Excerpt: verificationhistory.ObservedExcerpt{Snapshot: snapshot, Text: test.excerpt}}}, nil
				},
				Assess: func(ctx context.Context, request verification.Request) (verification.Assessment, error) {
					assertReleaseFeed(t, handler)
					if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > policy.MaxAge {
						t.Fatal("assessment context exceeds the evidence lifetime")
					}
					snapshot, err := verification.SnapshotID(request)
					must(t, err)
					body, err := call(ctx, "assess", func() any {
						title := verification.ClaimAssessment{ClaimID: "title", Verdict: "supported", Rationale: "Fixture matches the release.",
							Citations: []verification.Citation{{EvidenceID: "release", Quote: releaseTitle, Relation: "supports"}}}
						summary := verification.ClaimAssessment{ClaimID: "summary", Verdict: test.verdict, Rationale: "Fixture assessment.",
							Citations: []verification.Citation{}}
						switch test.verdict {
						case "supported":
							summary.Citations = []verification.Citation{{EvidenceID: "release", Quote: releaseSummary, Relation: "supports"}}
						case "contradicted":
							summary.Citations = []verification.Citation{{EvidenceID: "release", Quote: conflictingSummary, Relation: "contradicts"}}
						}
						return verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot,
							Claims: []verification.ClaimAssessment{title, summary}}
					})
					if err != nil {
						return verification.Assessment{}, err
					}
					switch test.changeAfterAssessment {
					case "correct":
						corrected := candidate
						corrected.Summary = "The switch was moved to a later synthetic release."
						_, err := store.Save(ctx, source.ID, []articles.Candidate{corrected}, time.Now(), 0, 0)
						must(t, err)
					case "withdraw":
						_, err := s.Withdraw(ctx, "source-withdrew-fixture", id, version, "source_withdrawn")
						must(t, err)
					}
					return verification.DecodeAssessment(bytes.NewReader(body))
				},
				Classify: func(_ context.Context, capture verificationhistory.Capture, c verification.Classification) {
					classified = append(classified, c.Type)
					if capture.Input.ArticleID != id {
						t.Fatal("classification for another article")
					}
				},
			}
			versions := verificationhistory.Versions{
				ExtractionPrompt: "synthetic-extract-v1", AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1",
			}
			result, err := s.RunObservedCheck(ctx, attemptID, id, versions, policy, services)
			want(t, err, test.applyErr)
			// Every check that got a valid extraction passes its classification on.
			if extracted := test.calls >= 1 && !test.blockBudget && !test.denyArticle; extracted != (len(classified) == 1) || (extracted && classified[0] != "news") {
				t.Fatalf("classification calls: %v", classified)
			}
			if test.applyErr != nil {
				assertNoObservedApply(t, s, ctx, id)
				var completion string
				must(t, s.pool.QueryRow(ctx, "SELECT policy_outcome FROM verification_results WHERE attempt_id=$1", attemptID).Scan(&completion))
				if completion != "eligible" {
					t.Fatalf("failed publication lost the recorded assessment: %s", completion)
				}
			} else if result.Status != test.status || result.Reason != test.reason {
				t.Fatalf("unexpected publication decision: %+v", result)
			}
			if test.status == "published" {
				assertReleaseFeed(t, handler, id)
				var display string
				var partial bool
				must(t, s.pool.QueryRow(ctx, "SELECT display_summary, display_summary<>summary FROM articles WHERE id=$1", id).Scan(&display, &partial))
				if (test.name == "insufficient") != partial || (partial && display != "") || (!partial && display != releaseSummary) {
					t.Fatalf("displayed summary %q partial=%v", display, partial)
				}
			} else {
				assertReleaseFeed(t, handler)
			}
			before := providerCalls
			replayed, err := s.RunObservedCheck(ctx, attemptID, id, versions, policy, services)
			if test.applyErr != nil {
				want(t, err, ErrCheckStarted)
			} else {
				must(t, err)
			}
			if replayed.EventID != result.EventID || providerCalls != before {
				t.Fatal("retry repeated a provider call or publication event")
			}
			var charged int
			must(t, s.pool.QueryRow(ctx, "SELECT count(*) FROM provider_attempts").Scan(&charged))
			if charged != test.calls {
				t.Fatalf("provider attempt count = %d, want %d", charged, test.calls)
			}
			if test.denyArticle && providerCalls != 0 {
				t.Fatal("provider called before source rights check")
			}
			if test.expiresDuringRights && !rightsChecked {
				t.Fatal("evidence expired before exercising the rights check")
			}
		})
	}
}

func TestObservedCheckDoesNotRedispatchUnfinishedCapture(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	const attempt = "unfinished-check"
	policy := evidenceretrieval.Policy{RunID: "synthetic-release-run", MaxAge: time.Minute,
		AllowsExcerpt: func(sources.EvidenceTarget, string) bool { return true }}
	versions := verificationhistory.Versions{ExtractionPrompt: "synthetic-extract", AssessmentPrompt: "synthetic-assess", Model: "synthetic-model"}
	started := make(chan struct{})
	var calls atomic.Int32
	services := CheckServices{
		AllowsArticle: func(verificationhistory.Capture) bool { return true },
		Extract: func(ctx context.Context, _ verification.ExtractionInput) (verification.Extraction, error) {
			if calls.Add(1) == 1 {
				close(started)
				<-ctx.Done()
			}
			return verification.Extraction{}, ctx.Err()
		},
		Retrieve: func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
			t.Error("canceled attempt continued to retrieval")
			return nil, ErrInvalid
		},
		Assess: func(context.Context, verification.Request) (verification.Assessment, error) {
			t.Error("canceled attempt continued to assessment")
			return verification.Assessment{}, ErrInvalid
		},
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.RunObservedCheck(runCtx, attempt, id, versions, policy, services)
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("check exited before extraction: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err := s.RunObservedCheck(ctx, attempt, id, versions, policy, services)
	want(t, err, ErrCheckStarted)
	cancel()
	select {
	case err := <-done:
		want(t, err, context.Canceled)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// A new store instance still cannot infer permission to repeat the call.
	second := &Store{pool: s.pool, enabled: true}
	_, err = second.RunObservedCheck(ctx, attempt, id, versions, policy, services)
	want(t, err, ErrCheckStarted)
	var reason string
	must(t, s.pool.QueryRow(ctx, "SELECT reason FROM verification_results WHERE attempt_id=$1", attempt).Scan(&reason))
	if calls.Load() != 1 || reason != "canceled" {
		t.Fatalf("unexpected replay or audit state: %d calls, %q", calls.Load(), reason)
	}
	assertNoObservedApply(t, s, ctx, id)

	// Model a stopped process whose capture committed but whose result did not.
	const abandoned = "abandoned-check"
	history := verificationhistory.Store{Pool: s.pool}
	_, err = history.Begin(ctx, abandoned, id, versions)
	must(t, err)
	_, err = second.RunObservedCheck(ctx, abandoned, id, versions, policy, services)
	want(t, err, ErrCheckStarted)
	if calls.Load() != 1 {
		t.Fatal("abandoned capture caused another extraction")
	}

	// Once the old owner is stopped, a new ID captures the current revision.
	candidate.Title = "Synthetic corrected release."
	_, err = (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	freshServices := services
	freshServices.Extract = func(_ context.Context, input verification.ExtractionInput) (verification.Extraction, error) {
		calls.Add(1)
		if input.ArticleID != id || input.ContentVersion != 2 || input.Title != candidate.Title {
			t.Fatalf("fresh attempt received the wrong capture: %+v", input)
		}
		return verification.Extraction{}, ErrUnavailable
	}
	result, err := second.RunObservedCheck(ctx, "fresh-check", id, versions, policy, freshServices)
	must(t, err)
	if calls.Load() != 2 || result.Status != "withheld" || result.Reason != "provider_failure" || result.ContentVersion != 2 {
		t.Fatalf("unexpected fresh attempt: %d calls, %+v", calls.Load(), result)
	}
	var oldReason string
	var abandonedCompleted bool
	must(t, s.pool.QueryRow(ctx, `SELECT (SELECT reason FROM verification_results WHERE attempt_id=$1),
		EXISTS (SELECT 1 FROM verification_results WHERE attempt_id=$2)`, attempt, abandoned).Scan(&oldReason, &abandonedCompleted))
	if oldReason != "canceled" || abandonedCompleted {
		t.Fatal("the fresh attempt changed the interrupted history")
	}
}

// Simulate the response only after a committed reservation and dispatch. The
// callback is authored test data and performs no I/O.
func syntheticReleaseCall(t *testing.T, ctx context.Context, ledger providerbudget.Store, price providerbudget.PriceBook,
	runID, operationID, operation string, response func() any) ([]byte, error) {
	t.Helper()
	quote, err := price.Quote(operation, "deepseek-flash", 1024, 1024)
	must(t, err)
	reservation, err := ledger.Reserve(ctx, runID, operationID, operation, quote)
	if err != nil {
		return nil, err
	}
	if err := ledger.Dispatch(ctx, reservation.ID, reservation.Owner); err != nil {
		return nil, err
	}
	body, err := json.Marshal(response())
	must(t, err)
	must(t, ledger.Finish(ctx, reservation.ID, reservation.Owner, "succeeded", nil))
	return body, nil
}

func assertReleaseFeed(t *testing.T, handler http.Handler, expected ...int64) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/articles?area=news&topic=development", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("feed returned %d: %s", response.Code, response.Body)
	}
	var page struct{ Items []articles.Article }
	must(t, json.Unmarshal(response.Body.Bytes(), &page))
	ids := make([]int64, 0, len(page.Items))
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	if !slices.Equal(ids, expected) {
		t.Fatalf("feed articles = %v, want %v", ids, expected)
	}
}

// extraction-v5: a story the model says is not mainly about technology is
// withheld for good as out_of_scope, without retrieval or assessment.
func TestObservedCheckWithholdsStoriesOutsideTechnology(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	const attempt = "out-of-scope-check"
	policy := evidenceretrieval.Policy{RunID: "synthetic-scope-run", MaxAge: time.Minute,
		AllowsExcerpt: func(sources.EvidenceTarget, string) bool { return true }}
	versions := verificationhistory.Versions{ExtractionPrompt: "synthetic-extract", AssessmentPrompt: "synthetic-assess", Model: "synthetic-model"}
	services := CheckServices{
		AllowsArticle: func(verificationhistory.Capture) bool { return true },
		Extract: func(_ context.Context, input verification.ExtractionInput) (verification.Extraction, error) {
			snapshot, err := input.SnapshotID()
			must(t, err)
			encoded, err := verification.EncodeExtraction(verification.Extraction{ContractVersion: verification.ExtractionVersion, ContentSnapshot: snapshot,
				Claims: []verification.Claim{{ID: "title", Field: "title", End: len(input.Title), Kind: verification.KindGeneralFact},
					{ID: "summary", Field: "summary", End: len(input.Summary), Kind: verification.KindGeneralFact}},
				Classification: verification.Classification{Type: "news", Topics: []string{}, Technology: false}}, input)
			must(t, err)
			return verification.DecodeExtraction(bytes.NewReader(encoded), input)
		},
		Retrieve: func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
			t.Error("out-of-scope story reached retrieval")
			return nil, ErrInvalid
		},
		Assess: func(context.Context, verification.Request) (verification.Assessment, error) {
			t.Error("out-of-scope story reached assessment")
			return verification.Assessment{}, ErrInvalid
		},
	}
	_, err := s.RunObservedCheck(ctx, attempt, id, versions, policy, services)
	must(t, err)
	var outcome, reason, status string
	must(t, s.pool.QueryRow(ctx, "SELECT policy_outcome,reason FROM verification_results WHERE attempt_id=$1", attempt).Scan(&outcome, &reason))
	must(t, s.pool.QueryRow(ctx, "SELECT publication_status FROM articles WHERE id=$1", id).Scan(&status))
	if outcome != "withheld" || reason != "out_of_scope" || status != "withheld" {
		t.Fatalf("got %s/%s, article %s", outcome, reason, status)
	}
}
