package publication

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
		blockBudget                            bool
	}{
		{name: "supported", verdict: "supported", status: "published", reason: "offline_policy_satisfied", excerpt: releaseTitle + " " + releaseSummary},
		{name: "insufficient", verdict: "insufficient", status: "withheld", reason: "insufficient_evidence", excerpt: releaseTitle},
		{name: "contradicted", verdict: "contradicted", status: "withheld", reason: "contradictory_evidence", excerpt: releaseTitle + " " + conflictingSummary},
		{name: "budget denied", blockBudget: true, status: "withheld", reason: "budget_exhausted"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, ctx, id := publicationFixture(t, source, candidate)
			store := articles.Store{Pool: s.pool}
			handler := httpapi.NewHandler(s.pool.Ping, store.ListPublished, nil, store.Discover)
			history := verificationhistory.Store{Pool: s.pool}
			capture, err := history.Begin(ctx, attemptID, id, verificationhistory.Versions{
				ExtractionPrompt: "synthetic-extract-v1", AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1",
			})
			must(t, err)
			must(t, store.SetClassification(ctx, id, capture.Input.ContentVersion, capture.ContentHash,
				articles.Classification{Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicDevelopment}}))
			assertReleaseFeed(t, handler)
			// Only the authored synthetic material is approved as model input.
			if capture.SourceID != sourceID || capture.OriginalURL != candidate.URL ||
				capture.Input.Title != candidate.Title || capture.Input.Summary != candidate.Summary {
				t.Fatal("unexpected candidate sent to synthetic provider")
			}

			if test.blockBudget {
				_, err := s.pool.Exec(ctx, "INSERT INTO provider_budget_runs(id,used) VALUES($1,$2)", runID, providerbudget.PerRun)
				must(t, err)
			}
			ledger := providerbudget.Store{Pool: s.pool}
			var now time.Time
			must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now))
			price := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
			call := func(operation string, response func() any) ([]byte, error) {
				return syntheticReleaseCall(t, ctx, ledger, price, runID, attemptID+"-"+operation, operation, response)
			}
			extract, err := call("extract", func() any {
				return verification.Extraction{ContractVersion: verification.ExtractionVersion, ContentSnapshot: capture.InputSnapshot,
					Claims: []verification.Claim{
						{ID: "title", Field: "title", End: len(candidate.Title)},
						{ID: "summary", Field: "summary", End: len(candidate.Summary)},
					}}
			})
			apply := func() (Result, error) { return s.Apply(ctx, attemptID) }
			if test.blockBudget {
				want(t, err, providerbudget.ErrRunLimit)
				if extract != nil {
					t.Fatal("budget denial returned a provider response")
				}
				_, err := history.RecordFailure(ctx, attemptID, "budget_exhausted")
				must(t, err)
			} else {
				must(t, err)
				claims, err := verification.DecodeExtraction(bytes.NewReader(extract), capture.Input)
				must(t, err)
				policy := evidenceretrieval.Policy{RunID: runID, Now: now, MaxAge: time.Minute,
					AllowsExcerpt: func(target sources.EvidenceTarget, text string) bool {
						return target.URL == releaseURL && text == test.excerpt
					}}
				// The origin, text and primary applicability here are authored
				// fixture facts. The test never retrieves a live document.
				observed := evidenceretrieval.Observation{Origin: evidenceretrieval.DirectOrigin,
					RequestedURL: releaseURL, FinalURL: releaseURL, ObservedAt: now}
				evidence, err := evidenceretrieval.Capture(policy, "go", observed, test.excerpt)
				must(t, err)
				must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&policy.Now))
				must(t, evidence.Revalidate(policy, test.excerpt))
				ref := evidence.Reference()
				request := verification.Request{ArticleID: id, ContentVersion: capture.Input.ContentVersion,
					Title: capture.Input.Title, Summary: capture.Input.Summary, Claims: claims.Claims,
					Evidence: []verification.Evidence{{ID: "release", URL: ref.Final.URL, Text: test.excerpt,
						RetrievedAt: ref.ObservedAt, Admitted: true, Primary: true}}}
				snapshot, err := verification.SnapshotID(request)
				must(t, err)
				assess, err := call("assess", func() any {
					title := verification.ClaimAssessment{ClaimID: "title", Verdict: "supported", Rationale: "Fixture matches the release.",
						Citations: []verification.Citation{{EvidenceID: "release", Quote: candidate.Title, Relation: "supports"}}}
					summary := verification.ClaimAssessment{ClaimID: "summary", Verdict: test.verdict, Rationale: "Fixture assessment.",
						Citations: []verification.Citation{}}
					switch test.verdict {
					case "supported":
						summary.Citations = []verification.Citation{{EvidenceID: "release", Quote: candidate.Summary, Relation: "supports"}}
					case "contradicted":
						summary.Citations = []verification.Citation{{EvidenceID: "release", Quote: conflictingSummary, Relation: "contradicts"}}
					}
					return verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot,
						Claims: []verification.ClaimAssessment{title, summary}}
				})
				must(t, err)
				assessment, err := verification.DecodeAssessment(bytes.NewReader(assess))
				must(t, err)
				_, err = history.RecordObservedAssessment(ctx, attemptID, request, assessment,
					map[string]evidenceretrieval.Snapshot{"release": evidence})
				must(t, err)
				excerpts := map[string]verificationhistory.ObservedExcerpt{"release": {Snapshot: evidence, Text: test.excerpt}}
				apply = func() (Result, error) { return s.ApplyObserved(ctx, attemptID, policy, excerpts) }
			}
			assertReleaseFeed(t, handler)
			result, err := apply()
			must(t, err)
			if result.Status != test.status || result.Reason != test.reason {
				t.Fatalf("unexpected publication decision: %+v", result)
			}
			if test.status == "published" {
				assertReleaseFeed(t, handler, id)
			} else {
				assertReleaseFeed(t, handler)
			}
			replayed, err := apply()
			must(t, err)
			if replayed.EventID != result.EventID {
				t.Fatal("retry appended a second publication event")
			}
			var charged int
			must(t, s.pool.QueryRow(ctx, "SELECT count(*) FROM provider_attempts").Scan(&charged))
			expected := 2
			if test.blockBudget {
				expected = 0
			}
			if charged != expected {
				t.Fatalf("provider attempt count = %d, want %d", charged, expected)
			}
		})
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
