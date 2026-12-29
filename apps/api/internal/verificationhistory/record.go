package verificationhistory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5"
)

type completion struct {
	input           *verification.Request
	snapshot        *string
	fingerprint     [32]byte
	outcome, reason string
	references      []byte
	verifiedSummary *string
}

// RecordAssessment evaluates the supplied response in Go and stores references
// only. Even a current eligible result never changes an article's visibility.
func (s Store) RecordAssessment(ctx context.Context, id string, r verification.Request, a verification.Assessment) (Result, error) {
	return s.recordAssessment(ctx, id, r, a, nil)
}

// RecordObservedAssessment binds one trusted retrieval snapshot to each
// evidence ID. It records provenance as observed, without rechecking expiry or
// permission for a future publication decision.
func (s Store) RecordObservedAssessment(ctx context.Context, id string, r verification.Request, a verification.Assessment,
	observations map[string]evidenceretrieval.Snapshot) (Result, error) {
	if len(observations) == 0 {
		return Result{}, ErrInvalid
	}
	return s.recordAssessment(ctx, id, r, a, observations)
}

func (s Store) recordAssessment(ctx context.Context, id string, r verification.Request, a verification.Assessment,
	observations map[string]evidenceretrieval.Snapshot) (Result, error) {
	if !token(id, false) {
		return Result{}, ErrInvalid
	}
	for _, e := range r.Evidence {
		if len(e.URL) > 4096 {
			return Result{}, ErrInvalid
		}
	}
	body, err := assessmentBody(a)
	if err != nil {
		return Result{}, err
	}
	snapshot, err := verification.SnapshotID(r)
	if err != nil {
		return Result{}, ErrInvalid
	}
	decision := verification.Evaluate(r, a)
	references, err := manifest(r, a, decision, observations)
	if err != nil {
		return Result{}, err
	}
	payload := struct {
		Version, Snapshot, AssessmentHash string
		ReferencesHash                    string `json:",omitempty"`
	}{Version: "history-completion-v1", Snapshot: snapshot, AssessmentHash: hashText(string(body))}
	if observations != nil {
		payload.Version = "history-completion-v2"
		payload.ReferencesHash = hashText(string(references))
	}
	fingerprint, err := json.Marshal(payload)
	if err != nil {
		return Result{}, ErrInvalid
	}
	// ADR 0042: Go reduces the summary to fully supported sentences; nil
	// means no partial publication is possible.
	var verified *string
	if decision.Outcome == "withheld" && decision.Reason == "insufficient_evidence" {
		if text, ok := verification.VerifiedSummary(r, a); ok {
			verified = &text
		}
	}
	return s.record(ctx, id, completion{input: &r, snapshot: &snapshot, fingerprint: sha256.Sum256(fingerprint), outcome: decision.Outcome, reason: decision.Reason, references: references, verifiedSummary: verified})
}

// RecordFailure accepts a closed reason vocabulary; never pass provider error
// strings or response bodies. Failures before extraction need no invented claims.
func (s Store) RecordFailure(ctx context.Context, id, reason string) (Result, error) {
	if !token(id, false) {
		return Result{}, ErrInvalid
	}
	switch reason {
	case "provider_failure", "invalid_extraction_output", "invalid_assessment_output", "budget_exhausted", "canceled", "retrieval_failure":
	default:
		return Result{}, ErrInvalid
	}
	return s.record(ctx, id, completion{fingerprint: sha256.Sum256([]byte("history-failure-v1:" + reason)), outcome: "failed", reason: reason, references: []byte(`{"version":"history-references-v1","claims":[],"evidence":[],"assessments":[]}`)})
}

// RecordOutOfScope withholds a story the extraction classified as not mainly
// about technology (extraction-v5). It is terminal for this content version,
// like any withheld result, so the story is never retrieved or assessed.
func (s Store) RecordOutOfScope(ctx context.Context, id string, r verification.Request) (Result, error) {
	if !token(id, false) {
		return Result{}, ErrInvalid
	}
	snapshot, err := verification.SnapshotID(r)
	if err != nil {
		return Result{}, ErrInvalid
	}
	return s.record(ctx, id, completion{input: &r, snapshot: &snapshot, fingerprint: sha256.Sum256([]byte("history-out-of-scope-v1:" + snapshot)),
		outcome: "withheld", reason: "out_of_scope", references: []byte(`{"version":"history-references-v1","claims":[],"evidence":[],"assessments":[]}`)})
}

func (s Store) record(ctx context.Context, id string, c completion) (Result, error) {
	result := Result{AttemptID: id, RequestSnapshot: c.snapshot, PolicyOutcome: c.outcome, Reason: c.reason}
	err := s.transaction(ctx, id, func(ctx context.Context, tx pgx.Tx) error {
		capture, err := captured(ctx, tx, id)
		if err != nil {
			return err
		}
		if capture.ExtractionContract != verification.ExtractionVersion || capture.AssessmentContract != verification.ContractVersion || capture.PolicyVersion != verification.PolicyVersion {
			return ErrConflict
		}
		if c.input != nil {
			r := c.input
			if r.ArticleID != capture.Input.ArticleID || r.ContentVersion != capture.Input.ContentVersion || r.Title != capture.Input.Title || r.Summary != capture.Input.Summary {
				return ErrConflict
			}
		}
		var hash []byte
		err = tx.QueryRow(ctx, `SELECT completion_hash,request_snapshot,policy_outcome,reason,applicability,observed_content_version,completed_at
            FROM verification_results WHERE attempt_id=$1`, id).Scan(&hash, &result.RequestSnapshot, &result.PolicyOutcome, &result.Reason, &result.Applicability, &result.ObservedVersion, &result.CompletedAt)
		if err == nil {
			if !bytes.Equal(hash, c.fingerprint[:]) {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return ErrUnavailable
		}
		var currentHash []byte
		var title, summary string
		err = tx.QueryRow(ctx, `SELECT content_version,content_hash,title,summary FROM articles WHERE id=$1 FOR UPDATE`, capture.Input.ArticleID).
			Scan(&result.ObservedVersion, &currentHash, &title, &summary)
		if err != nil {
			return ErrUnavailable
		}
		result.Applicability = "stale"
		if result.ObservedVersion == capture.Input.ContentVersion && bytes.Equal(currentHash, capture.ContentHash) && title == capture.Input.Title && summary == capture.Input.Summary {
			result.Applicability = "current"
		}
		err = tx.QueryRow(ctx, `INSERT INTO verification_results(attempt_id,request_snapshot,completion_hash,policy_outcome,reason,applicability,
            observed_content_version,observed_content_hash,references_manifest,verified_summary)
            VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10) RETURNING completed_at`, id, c.snapshot, c.fingerprint[:], c.outcome, c.reason,
			result.Applicability, result.ObservedVersion, currentHash, string(c.references), c.verifiedSummary).Scan(&result.CompletedAt)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}
