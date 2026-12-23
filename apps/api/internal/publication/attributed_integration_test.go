package publication

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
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
	// Repeating the step is idempotent.
	again, err := s.publishAttributed(ctx, "unconfirmed-infoq", id, 1, reading.Snapshot.ContentHash[:])
	if err != nil || again.EventID != result.EventID {
		t.Fatalf("repeat %+v %v", again, err)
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
