package publication

import (
	"bytes"
	"context"
	"errors"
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
