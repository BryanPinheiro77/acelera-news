package verificationhistory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestObservedHistoryBindsEvidenceAndReplay(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	c, err := s.Begin(ctx, "observed", id, versions())
	must(t, err)
	r, a := assessed(c)
	e := &r.Evidence[0]
	e.URL, e.Domain = "https://go.dev/doc/go1.99", "go.dev"
	a.SnapshotID, err = verification.SnapshotID(r)
	must(t, err)

	policy := evidenceretrieval.Policy{RunID: "observed-run", Now: e.RetrievedAt, MaxAge: time.Minute,
		AllowsExcerpt: func(target sources.EvidenceTarget, text string) bool {
			return target.URL == e.URL && text == e.Text
		}}
	observation := evidenceretrieval.Observation{Origin: evidenceretrieval.DirectOrigin,
		RequestedURL: e.URL + "#fixture", FinalURL: e.URL, ObservedAt: e.RetrievedAt, ModifiedAt: e.RetrievedAt.Add(-time.Hour)}
	snapshot, err := evidenceretrieval.Capture(policy, "go", observation, e.Text)
	must(t, err)

	for _, test := range []struct {
		name string
		edit func(*verification.Evidence)
	}{
		{"id", func(e *verification.Evidence) { e.ID = "other-evidence" }},
		{"url", func(e *verification.Evidence) { e.URL = "https://go.dev/doc/go1.98" }},
		{"retrieval time", func(e *verification.Evidence) { e.RetrievedAt = e.RetrievedAt.Add(time.Second) }},
		{"excerpt", func(e *verification.Evidence) { e.Text += " Changed." }},
	} {
		t.Run(test.name, func(t *testing.T) {
			wrong := r
			wrong.Evidence = append([]verification.Evidence(nil), r.Evidence...)
			test.edit(&wrong.Evidence[0])
			assessment := a
			assessment.SnapshotID, err = verification.SnapshotID(wrong)
			must(t, err)
			_, err := s.RecordObservedAssessment(ctx, c.AttemptID, wrong, assessment, map[string]evidenceretrieval.Snapshot{e.ID: snapshot})
			want(t, err, verificationhistory.ErrInvalid)
		})
	}
	_, err = s.RecordObservedAssessment(ctx, c.AttemptID, r, a, nil)
	want(t, err, verificationhistory.ErrInvalid)
	_, err = s.RecordObservedAssessment(ctx, c.AttemptID, r, a, map[string]evidenceretrieval.Snapshot{e.ID: {}})
	want(t, err, verificationhistory.ErrInvalid)

	otherPolicy := policy
	otherPolicy.RunID = "different-run"
	otherSnapshot, err := evidenceretrieval.Capture(otherPolicy, "go", observation, e.Text)
	must(t, err)
	mixed := r
	second := *e
	second.ID = "second"
	mixed.Evidence = []verification.Evidence{*e, second}
	mixedAssessment := a
	mixedAssessment.SnapshotID, err = verification.SnapshotID(mixed)
	must(t, err)
	_, err = s.RecordObservedAssessment(ctx, c.AttemptID, mixed, mixedAssessment,
		map[string]evidenceretrieval.Snapshot{e.ID: snapshot, second.ID: otherSnapshot})
	want(t, err, verificationhistory.ErrInvalid)
	var rows int
	must(t, s.Pool.QueryRow(ctx, "SELECT count(*) FROM verification_results").Scan(&rows))
	if rows != 0 {
		t.Fatal("invalid observations wrote history")
	}

	observations := map[string]evidenceretrieval.Snapshot{e.ID: snapshot}
	first, err := s.RecordObservedAssessment(ctx, c.AttemptID, r, a, observations)
	must(t, err)
	replay, err := s.RecordObservedAssessment(ctx, c.AttemptID, r, a, observations)
	must(t, err)
	if first.PolicyOutcome != "eligible" || !replay.CompletedAt.Equal(first.CompletedAt) {
		t.Fatalf("unexpected observed outcome or retry: %+v, %+v", first, replay)
	}
	policy.MaxAge *= 2
	different, err := evidenceretrieval.Capture(policy, "go", observation, e.Text)
	must(t, err)
	_, err = s.RecordObservedAssessment(ctx, c.AttemptID, r, a, map[string]evidenceretrieval.Snapshot{e.ID: different})
	want(t, err, verificationhistory.ErrConflict)
	_, err = s.RecordAssessment(ctx, c.AttemptID, r, a)
	want(t, err, verificationhistory.ErrConflict)
	assertWithheld(t, s, ctx, id)

	var raw string
	must(t, s.Pool.QueryRow(ctx, "SELECT references_manifest::text FROM verification_results WHERE attempt_id=$1", c.AttemptID).Scan(&raw))
	if strings.Contains(raw, e.Text) || strings.Contains(raw, a.Claims[0].Rationale) || strings.Contains(raw, "published_at") {
		t.Fatal("history retained prose or invented a publication date")
	}
	var recorded struct {
		Version  string `json:"version"`
		Evidence []struct {
			URL         string    `json:"url"`
			TextHash    string    `json:"text_sha256"`
			RetrievedAt time.Time `json:"retrieved_at"`
			Provenance  struct {
				RunID           string    `json:"run_id"`
				PolicyVersion   string    `json:"policy_version"`
				RegistryVersion string    `json:"registry_version"`
				Project         string    `json:"project"`
				DocumentType    string    `json:"document_type"`
				RequestedURL    string    `json:"requested_url"`
				ExpiresAt       time.Time `json:"expires_at"`
				ModifiedAt      time.Time `json:"modified_at"`
			} `json:"provenance"`
		} `json:"evidence"`
	}
	must(t, json.Unmarshal([]byte(raw), &recorded))
	if recorded.Version != "history-references-v3" || len(recorded.Evidence) != 1 {
		t.Fatal("unexpected observed manifest identity")
	}
	entry := recorded.Evidence[0]
	ref := entry.Provenance
	digest := sha256.Sum256([]byte(e.Text))
	if entry.URL != e.URL || entry.TextHash != hex.EncodeToString(digest[:]) || !entry.RetrievedAt.Equal(e.RetrievedAt) ||
		ref.RunID != policy.RunID || ref.PolicyVersion != evidenceretrieval.PolicyVersion ||
		ref.RegistryVersion != sources.EvidenceRegistryVersion || ref.Project != "go" || ref.DocumentType != "release_notes" ||
		ref.RequestedURL != e.URL || !ref.ExpiresAt.Equal(snapshot.Reference().ExpiresAt) || !ref.ModifiedAt.Equal(observation.ModifiedAt) {
		t.Fatalf("unexpected stored provenance: %+v", entry)
	}
}
