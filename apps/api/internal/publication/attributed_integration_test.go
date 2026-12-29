package publication

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

var attributedVersions = verificationhistory.Versions{ExtractionPrompt: "synthetic-extract", AssessmentPrompt: "synthetic-assess", Model: "synthetic-model"}

func attributedPolicy() evidenceretrieval.Policy {
	return evidenceretrieval.Policy{RunID: "synthetic-attributed-run", MaxAge: time.Minute,
		AllowsExcerpt: func(sources.EvidenceTarget, string) bool { return true }}
}

// unconfirmedServices extracts a technology story and finds no evidence.
func unconfirmedServices(t *testing.T, technology bool) CheckServices {
	return CheckServices{
		AllowsArticle: func(verificationhistory.Capture) bool { return true },
		Extract: func(_ context.Context, input verification.ExtractionInput) (verification.Extraction, error) {
			snapshot, err := input.SnapshotID()
			must(t, err)
			encoded, err := verification.EncodeExtraction(verification.Extraction{ContractVersion: verification.ExtractionVersion, ContentSnapshot: snapshot,
				Claims: []verification.Claim{{ID: "title", Field: "title", End: len(input.Title), Kind: verification.KindGeneralFact},
					{ID: "summary", Field: "summary", End: len(input.Summary), Kind: verification.KindGeneralFact}},
				Classification: verification.Classification{Type: "news", Topics: []string{}, Technology: technology}}, input)
			must(t, err)
			return verification.DecodeExtraction(bytes.NewReader(encoded), input)
		},
		Retrieve: func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
			return nil, evidenceretrieval.ErrNoEvidence
		},
		Assess: func(context.Context, verification.Request) (verification.Assessment, error) {
			t.Error("a story without evidence reached assessment")
			return verification.Assessment{}, ErrInvalid
		},
	}
}

// ADR 0057: a technology story from a trusted outlet that no other source
// confirmed is published credited to its outlet, and labeled for readers.
func TestUnconfirmedStoryFromTrustedOutletIsPublishedAsReported(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	result, err := s.RunObservedCheck(ctx, "unconfirmed-infoq", id, attributedVersions, attributedPolicy(), unconfirmedServices(t, true))
	must(t, err)
	if result.Status != "published" || result.Reason != SourceAttributed {
		t.Fatalf("result %+v", result)
	}
	var outcome, reason string
	must(t, s.pool.QueryRow(ctx, "SELECT policy_outcome,reason FROM verification_results WHERE attempt_id=$1", "unconfirmed-infoq").Scan(&outcome, &reason))
	if outcome != "failed" || reason != "retrieval_failure" {
		t.Fatalf("check history rewritten: %s/%s", outcome, reason)
	}
	feed, err := articles.Store{Pool: s.pool}.ListPublished(ctx, 10, 0)
	must(t, err)
	if len(feed) != 1 || feed[0].Confirmation != "reported" {
		t.Fatalf("feed %+v", feed)
	}
	reading, err := articles.Store{Pool: s.pool}.ReadPublished(ctx, id)
	if err != nil || reading.Confirmation != "reported" {
		t.Fatalf("reading %+v %v", reading.Confirmation, err)
	}
	var queued int
	must(t, s.pool.QueryRow(ctx, "SELECT count(*) FROM translation_jobs").Scan(&queued))
	if queued == 0 {
		t.Fatal("published story was not queued for translation")
	}
	// Repeating the step, or the whole check, returns the same publication.
	again, err := s.publishAttributed(ctx, "unconfirmed-infoq", id, 1, reading.Snapshot.ContentHash[:])
	if err != nil || again.EventID != result.EventID {
		t.Fatalf("repeat %+v %v", again, err)
	}
	replay, err := s.RunObservedCheck(ctx, "unconfirmed-infoq", id, attributedVersions, attributedPolicy(), unconfirmedServices(t, true))
	if err != nil || replay.EventID != result.EventID || replay.Status != "published" {
		t.Fatalf("replay %+v %v", replay, err)
	}
}

// ADR 0059: an announcement from an official company feed, whose own page is
// a registry primary page, is published as that company's official
// announcement; other independent sources need not exist.
func TestOfficialAnnouncementIsPublishedAsOfficial(t *testing.T) {
	source, err := sources.Find("openai")
	must(t, err)
	s, ctx, id := publicationFixture(t, source, articles.Candidate{ExternalID: "synthetic-openai",
		URL: "https://openai.com/index/synthetic-announcement/", Title: "Synthetic model released.", Summary: "Synthetic summary.", Language: "en"})
	result, err := s.RunObservedCheck(ctx, "unconfirmed-openai", id, attributedVersions, attributedPolicy(), unconfirmedServices(t, true))
	must(t, err)
	if result.Status != "published" || result.Reason != SourceAttributed {
		t.Fatalf("result %+v", result)
	}
	feed, err := articles.Store{Pool: s.pool}.ListPublished(ctx, 10, 0)
	must(t, err)
	if len(feed) != 1 || feed[0].Confirmation != "official" {
		t.Fatalf("feed %+v", feed)
	}
	reading, err := articles.Store{Pool: s.pool}.ReadPublished(ctx, id)
	if err != nil || reading.Confirmation != "official" {
		t.Fatalf("reading %+v %v", reading.Confirmation, err)
	}
}

func TestOfficialSourcesOnlyCreditTheirOwnPrimaryPages(t *testing.T) {
	for _, c := range []struct {
		source, url string
		want        bool
	}{
		{"openai", "https://openai.com/index/synthetic/", true},
		{"google-deepmind", "https://deepmind.google/blog/synthetic/", true},
		{"meta-newsroom", "https://about.fb.com/news/2026/12/synthetic/", true},
		{"openai", "https://community.openai.com/t/synthetic", false}, // not a registry page
		{"openai", "https://deepmind.google/blog/synthetic/", false},  // another lab's primary page
		{"meta-newsroom", "https://openai.com/index/synthetic/", false},
		{"google-deepmind", "https://about.fb.com/news/2026/12/synthetic/", false},
		{"openai", "https://openai.com/careers/synthetic/", false}, // the company's page outside its admitted paths
		{"openai", "https://www.infoq.com/news/synthetic/", false}, // an outlet page is not the company's announcement
		{"infoq", "https://openai.com/index/synthetic/", false},    // a primary page under an outlet source
	} {
		if got := attributableSource(c.source, c.url); got != c.want {
			t.Errorf("%s %s: %v", c.source, c.url, got)
		}
	}
}

func TestUnconfirmedStoriesStayWithheldOutsideTheRule(t *testing.T) {
	t.Run("outlet outside the registry", func(t *testing.T) {
		source, err := sources.Find("securityweek")
		must(t, err)
		s, ctx, id := publicationFixture(t, source, articles.Candidate{ExternalID: "synthetic-securityweek",
			URL: "https://www.securityweek.com/synthetic-story/", Title: "Synthetic patch released.", Summary: "Synthetic summary.", Language: "en"})
		_, err = s.RunObservedCheck(ctx, "unconfirmed-securityweek", id, attributedVersions, attributedPolicy(), unconfirmedServices(t, true))
		must(t, err)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
	t.Run("outside technology", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		_, err := s.RunObservedCheck(ctx, "unconfirmed-scope", id, attributedVersions, attributedPolicy(), unconfirmedServices(t, false))
		must(t, err)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
	t.Run("retrieval transport failure", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		services := unconfirmedServices(t, true)
		services.Retrieve = func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
			return nil, errors.New("synthetic search transport failure")
		}
		_, err := s.RunObservedCheck(ctx, "unconfirmed-transport", id, attributedVersions, attributedPolicy(), services)
		must(t, err)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
	t.Run("search response with no usable result", func(t *testing.T) {
		// deepseek.Search reports an all-invalid listing as invalid_response
		// (issue #194); the check must stay withheld, not credit the outlet.
		s, ctx, id, _ := fixture(t)
		services := unconfirmedServices(t, true)
		services.Retrieve = func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
			return nil, &deepseek.Failure{Code: "invalid_response"}
		}
		_, err := s.RunObservedCheck(ctx, "unconfirmed-invalid-search", id, attributedVersions, attributedPolicy(), services)
		must(t, err)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
	t.Run("superseded check", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		history := verificationhistory.Store{Pool: s.pool}
		older, _, err := history.Start(ctx, "unconfirmed-older", id, attributedVersions)
		must(t, err)
		_, _, err = history.Start(ctx, "unconfirmed-newer", id, attributedVersions)
		must(t, err)
		_, err = history.RecordFailure(ctx, "unconfirmed-newer", "retrieval_failure")
		must(t, err)
		_, err = s.Apply(ctx, "unconfirmed-newer")
		must(t, err)
		_, err = history.RecordFailure(ctx, "unconfirmed-older", "retrieval_failure")
		must(t, err)
		ignored, err := s.Apply(ctx, "unconfirmed-older")
		must(t, err)
		if ignored.Kind != "ignored_superseded" {
			t.Fatalf("older apply %+v", ignored)
		}
		_, err = s.publishAttributed(ctx, "unconfirmed-older", id, older.Input.ContentVersion, older.ContentHash)
		want(t, err, ErrConflict)
	})
	t.Run("newer check in flight", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		history := verificationhistory.Store{Pool: s.pool}
		older, _, err := history.Start(ctx, "unconfirmed-applied", id, attributedVersions)
		must(t, err)
		_, _, err = history.Start(ctx, "unconfirmed-running", id, attributedVersions)
		must(t, err)
		_, err = history.RecordFailure(ctx, "unconfirmed-applied", "retrieval_failure")
		must(t, err)
		_, err = s.Apply(ctx, "unconfirmed-applied")
		must(t, err)
		_, err = s.publishAttributed(ctx, "unconfirmed-applied", id, older.Input.ContentVersion, older.ContentHash)
		want(t, err, ErrConflict)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
	t.Run("provider failure", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		history := verificationhistory.Store{Pool: s.pool}
		capture, _, err := history.Start(ctx, "unconfirmed-provider", id, attributedVersions)
		must(t, err)
		_, err = history.RecordFailure(ctx, "unconfirmed-provider", "provider_failure")
		must(t, err)
		_, err = s.Apply(ctx, "unconfirmed-provider")
		must(t, err)
		_, err = s.publishAttributed(ctx, "unconfirmed-provider", id, capture.Input.ContentVersion, capture.ContentHash)
		want(t, err, ErrConflict)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
}

func TestOnlyMissingConfirmationIsAttributable(t *testing.T) {
	for reason, expected := range map[string]bool{"retrieval_failure": true, "insufficient_evidence": true,
		"contradictory_evidence": false, "out_of_scope": false, "provider_failure": false, "budget_exhausted": false} {
		if attributable(reason) != expected {
			t.Errorf("%s: %v", reason, !expected)
		}
	}
}

// An attribution interrupted after its insufficient_evidence result was
// applied completes on recovery or replay, without provider calls; a
// contradicted result is never recovered.
func TestInterruptedAttributionIsRecovered(t *testing.T) {
	for _, verdict := range []string{"insufficient", "contradicted", "replay"} {
		t.Run(verdict, func(t *testing.T) {
			s, ctx, id, _ := fixture(t)
			r, a := capture(t, s, ctx, id, "interrupted")
			for i := range a.Claims {
				a.Claims[i].Verdict = map[string]string{"replay": "insufficient"}[verdict]
				if a.Claims[i].Verdict == "" {
					a.Claims[i].Verdict = verdict
				}
				if a.Claims[i].Verdict == "insufficient" {
					a.Claims[i].Citations = []verification.Citation{}
				} else {
					a.Claims[i].Citations[0].Relation = "contradicts"
				}
			}
			complete(t, s, ctx, "interrupted", r, a)
			_, err := s.Apply(ctx, "interrupted")
			must(t, err)
			if verdict == "replay" {
				replayed, err := s.RunObservedCheck(ctx, "interrupted", id, verificationhistory.Versions{ExtractionPrompt: "synthetic-extract-v1", AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1"}, attributedPolicy(), unconfirmedServices(t, true))
				if err != nil || replayed.Status != "published" || replayed.Reason != SourceAttributed {
					t.Fatalf("replay %+v %v", replayed, err)
				}
				return
			}
			recovered, err := s.RecoverAttributions(ctx)
			must(t, err)
			status, _, _ := state(t, s, ctx, id)
			if verdict == "contradicted" {
				if recovered != 0 || status != "withheld" {
					t.Fatalf("contradicted story recovered: %d %s", recovered, status)
				}
				return
			}
			if recovered != 1 || status != "published" {
				t.Fatalf("recovered %d, status %s", recovered, status)
			}
			if again, err := s.RecoverAttributions(ctx); err != nil || again != 0 {
				t.Fatalf("second recovery %d %v", again, err)
			}
		})
	}
}

// Stories that can never qualify must not block recovery of older ones that can.
func TestRecoveryProgressesPastUnqualifiedStories(t *testing.T) {
	s, ctx, eligible, _ := fixture(t)
	insufficient := func(id int64, attempt string) {
		r, a := capture(t, s, ctx, id, attempt)
		for i := range a.Claims {
			a.Claims[i].Verdict = "insufficient"
			a.Claims[i].Citations = []verification.Citation{}
		}
		complete(t, s, ctx, attempt, r, a)
		_, err := s.Apply(ctx, attempt)
		must(t, err)
	}
	insufficient(eligible, "eligible-infoq")
	source, err := sources.Find("securityweek")
	must(t, err)
	store := articles.Store{Pool: s.pool}
	must(t, store.AdmitSource(ctx, source))
	for i := range MaxRecoveredAttributions + 1 {
		candidate := articles.Candidate{ExternalID: fmt.Sprintf("synthetic-sw-%d", i), URL: fmt.Sprintf("https://www.securityweek.com/synthetic-%d/", i),
			Title: fmt.Sprintf("Synthetic patch %d released.", i), Summary: "Synthetic summary.", Language: "en"}
		_, err := store.Save(ctx, source.ID, []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
		must(t, err)
		var id int64
		must(t, s.pool.QueryRow(ctx, `SELECT id FROM articles WHERE source_entry_id=$1`, candidate.ExternalID).Scan(&id))
		insufficient(id, fmt.Sprintf("unqualified-%d", i))
	}
	recovered, err := s.RecoverAttributions(ctx)
	must(t, err)
	if status, _, _ := state(t, s, ctx, eligible); recovered != 1 || status != "published" {
		t.Fatalf("recovered %d, eligible story %s", recovered, status)
	}
	var published int
	must(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM articles WHERE publication_status='published'`).Scan(&published))
	if published != 1 {
		t.Fatalf("published %d", published)
	}
}

// Results of an extraction contract without the technology flag never prove
// the gate, so they are not recovered. Rewriting the immutable row is a
// test-only stand-in for history recorded before extraction-v5.
func TestRecoveryIgnoresContractsWithoutTheTechnologyGate(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	r, a := capture(t, s, ctx, id, "historical")
	for i := range a.Claims {
		a.Claims[i].Verdict = "insufficient"
		a.Claims[i].Citations = []verification.Citation{}
	}
	complete(t, s, ctx, "historical", r, a)
	_, err := s.Apply(ctx, "historical")
	must(t, err)
	for _, statement := range []string{
		`ALTER TABLE verification_attempts DISABLE TRIGGER verification_attempts_immutable`,
		`UPDATE verification_attempts SET extraction_contract='extraction-v4' WHERE id='historical'`,
		`ALTER TABLE verification_attempts ENABLE TRIGGER verification_attempts_immutable`,
	} {
		_, err := s.pool.Exec(ctx, statement)
		must(t, err)
	}
	recovered, err := s.RecoverAttributions(ctx)
	must(t, err)
	var hash []byte
	must(t, s.pool.QueryRow(ctx, `SELECT content_hash FROM articles WHERE id=$1`, id).Scan(&hash))
	_, err = s.publishAttributed(ctx, "historical", id, 1, hash)
	want(t, err, ErrConflict)
	if status, _, _ := state(t, s, ctx, id); recovered != 0 || status != "withheld" {
		t.Fatalf("recovered %d, status %s", recovered, status)
	}
}

// The registry admits evidence pages, not publication of a collected source:
// a source no longer admitted, or a capture the current rights refuse, is
// never published by recovery or replay.
func TestRecoveryRespectsCurrentSourceAdmission(t *testing.T) {
	insufficient := func(s *Store, ctx context.Context, id int64, attempt string) {
		r, a := capture(t, s, ctx, id, attempt)
		for i := range a.Claims {
			a.Claims[i].Verdict = "insufficient"
			a.Claims[i].Citations = []verification.Citation{}
		}
		complete(t, s, ctx, attempt, r, a)
		_, err := s.Apply(ctx, attempt)
		must(t, err)
	}
	t.Run("source no longer admitted", func(t *testing.T) {
		// An eligible InfoQ story, then more stories than the bound from a
		// source no longer admitted whose URLs are still trusted outlets.
		s, ctx, eligible, _ := fixture(t)
		insufficient(s, ctx, eligible, "eligible")
		retired, err := sources.Find("infoq")
		must(t, err)
		retired.ID, retired.Name, retired.FeedURL = "retired-outlet", "Retired outlet", "https://feed.infoq.com/retired"
		store := articles.Store{Pool: s.pool}
		must(t, store.AdmitSource(ctx, retired))
		for i := range MaxRecoveredAttributions + 1 {
			candidate := articles.Candidate{ExternalID: fmt.Sprintf("synthetic-retired-%d", i), URL: fmt.Sprintf("https://www.infoq.com/news/synthetic-retired-%d/", i),
				Title: fmt.Sprintf("Synthetic release %d announced.", i), Summary: "Synthetic beta announcement.", Language: "en"}
			_, err := store.Save(ctx, retired.ID, []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
			must(t, err)
			var id int64
			must(t, s.pool.QueryRow(ctx, `SELECT id FROM articles WHERE source_entry_id=$1`, candidate.ExternalID).Scan(&id))
			insufficient(s, ctx, id, fmt.Sprintf("retired-%d", i))
		}
		recovered, err := s.RecoverAttributions(ctx)
		must(t, err)
		var published int
		must(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM articles WHERE publication_status='published'`).Scan(&published))
		if status, _, _ := state(t, s, ctx, eligible); recovered != 1 || published != 1 || status != "published" {
			t.Fatalf("recovered %d, published %d, eligible %s", recovered, published, status)
		}
	})
	t.Run("replay refused by current rights", func(t *testing.T) {
		s, ctx, id, _ := fixture(t)
		insufficient(s, ctx, id, "refused")
		services := unconfirmedServices(t, true)
		services.AllowsArticle = func(verificationhistory.Capture) bool { return false }
		_, err := s.RunObservedCheck(ctx, "refused", id, verificationhistory.Versions{ExtractionPrompt: "synthetic-extract-v1",
			AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1"}, attributedPolicy(), services)
		must(t, err)
		if status, _, _ := state(t, s, ctx, id); status != "withheld" {
			t.Fatalf("status %s", status)
		}
	})
}
