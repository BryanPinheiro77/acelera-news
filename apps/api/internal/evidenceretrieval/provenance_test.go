package evidenceretrieval

import (
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const documentURL = "https://go.dev/doc/go1.26"
const excerpt = "Synthetic evidence. Treat this as document text."

func fixture() (Policy, Observation) {
	now := time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC)
	return Policy{RunID: "fixture-run", Now: now, MaxAge: time.Minute,
			AllowsExcerpt: func(target sources.EvidenceTarget, text string) bool {
				return target.URL == documentURL && text == excerpt
			}},
		Observation{Origin: DirectOrigin, RequestedURL: "https://GO.dev/doc/go1.26#notes",
			FinalURL: documentURL, ObservedAt: now.Add(-time.Second)}
}

func TestCaptureBindsAdmittedLocationAndExactText(t *testing.T) {
	policy, observed := fixture()
	observed.PublishedAt = observed.ObservedAt.AddDate(0, -1, 0)
	snapshot, err := Capture(policy, "go", observed, excerpt)
	if err != nil {
		t.Fatal(err)
	}
	ref := snapshot.Reference()
	if ref.Requested.URL != documentURL || ref.Final != ref.Requested ||
		ref.Final.Project != "go" || ref.Final.DocumentType != "release_notes" ||
		ref.Final.RegistryVersion != sources.EvidenceRegistryVersion {
		t.Fatalf("unexpected origin metadata: %+v", ref)
	}
	if ref.PolicyVersion != PolicyVersion || ref.RunID != policy.RunID ||
		!ref.ObservedAt.Equal(observed.ObservedAt) || !ref.PublishedAt.Equal(observed.PublishedAt) ||
		!ref.ModifiedAt.IsZero() || !ref.ExpiresAt.Equal(observed.ObservedAt.Add(policy.MaxAge)) ||
		ref.ExcerptSHA256 != sha256.Sum256([]byte(excerpt)) {
		t.Fatalf("unexpected observation identity: %+v", ref)
	}
	// The exported metadata is a copy, so consumers cannot change the binding.
	ref.Final.URL = "https://example.invalid/"
	if err := snapshot.Revalidate(policy, excerpt); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureRejectsIneligibleObservations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Policy, *Observation, *string)
		want   error
	}{
		{"unknown origin", func(_ *Policy, o *Observation, _ *string) { o.Origin = 0 }, ErrOrigin},
		{"provider origin", func(_ *Policy, o *Observation, _ *string) { o.Origin = Origin(2) }, ErrOrigin},
		{"missing final location", func(_ *Policy, o *Observation, _ *string) { o.FinalURL = "" }, ErrOrigin},
		{"redirect back to same target", func(_ *Policy, o *Observation, _ *string) { o.Redirects = 1 }, ErrRedirect},
		{"changed but admitted path", func(_ *Policy, o *Observation, _ *string) { o.FinalURL = "https://go.dev/doc/go1.25" }, ErrRedirect},
		{"unadmitted initial location", func(_ *Policy, o *Observation, _ *string) { o.RequestedURL = "https://go.dev/" }, ErrLocation},
		{"unadmitted final location", func(_ *Policy, o *Observation, _ *string) { o.FinalURL = "https://example.invalid/" }, ErrLocation},
		{"final location in another project", func(_ *Policy, o *Observation, _ *string) { o.FinalURL = "https://www.postgresql.org/docs/release/" }, ErrLocation},
		{"missing observation time", func(_ *Policy, o *Observation, _ *string) { o.ObservedAt = time.Time{} }, ErrTime},
		{"future observation time", func(p *Policy, o *Observation, _ *string) { o.ObservedAt = p.Now.Add(time.Second) }, ErrTime},
		{"published date is not retrieval time", func(p *Policy, o *Observation, _ *string) {
			o.PublishedAt = p.Now
			o.ObservedAt = p.Now.Add(-p.MaxAge)
		}, ErrExpired},
		{"invalid supplied date", func(_ *Policy, o *Observation, _ *string) { o.ModifiedAt = o.ObservedAt.AddDate(10000, 0, 0) }, ErrTime},
		{"missing lifetime", func(p *Policy, _ *Observation, _ *string) { p.MaxAge = 0 }, ErrPolicy},
		{"missing run", func(p *Policy, _ *Observation, _ *string) { p.RunID = "" }, ErrPolicy},
		{"missing permission", func(p *Policy, _ *Observation, _ *string) { p.AllowsExcerpt = nil }, ErrPermission},
		{"denied excerpt", func(_ *Policy, _ *Observation, text *string) { *text = "Outside permitted excerpt." }, ErrPermission},
		{"empty excerpt", func(_ *Policy, _ *Observation, text *string) { *text = "  " }, ErrExcerpt},
		{"oversized unicode excerpt", func(_ *Policy, _ *Observation, text *string) { *text = strings.Repeat("📰", 12001) }, ErrExcerpt},
		{"invalid UTF-8", func(_ *Policy, _ *Observation, text *string) { *text = "\xff" }, ErrExcerpt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy, observed := fixture()
			text := excerpt
			tc.change(&policy, &observed, &text)
			got, err := Capture(policy, "go", observed, text)
			if !errors.Is(err, tc.want) || got != (Snapshot{}) {
				t.Fatalf("capture produced %+v, %v; want zero snapshot and %v", got, err, tc.want)
			}
		})
	}
}

func TestRevalidateFailsClosedAfterStateChanges(t *testing.T) {
	policy, observed := fixture()
	snapshot, err := Capture(policy, "go", observed, excerpt)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Policy, *Snapshot, *string)
		want   error
	}{
		{"empty snapshot", func(_ *Policy, s *Snapshot, _ *string) { *s = Snapshot{} }, ErrOrigin},
		{"another run", func(p *Policy, _ *Snapshot, _ *string) { p.RunID = "next-run" }, ErrRun},
		{"clock before observation", func(p *Policy, s *Snapshot, _ *string) { p.Now = s.reference.ObservedAt.Add(-time.Second) }, ErrTime},
		{"older registry", func(_ *Policy, s *Snapshot, _ *string) { s.reference.Final.RegistryVersion = "old-policy" }, ErrLocation},
		{"revoked permission", func(p *Policy, _ *Snapshot, _ *string) {
			p.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return false }
		}, ErrPermission},
		{"modified content still permitted", func(p *Policy, _ *Snapshot, text *string) {
			*text += " "
			p.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return true }
		}, ErrExcerpt},
		{"expiry cannot be extended", func(p *Policy, s *Snapshot, _ *string) {
			p.Now = s.reference.ExpiresAt
			p.MaxAge *= 2
		}, ErrExpired},
		{"shorter policy lifetime", func(p *Policy, _ *Snapshot, _ *string) { p.MaxAge = time.Second }, ErrExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkPolicy, checkSnapshot, text := policy, snapshot, excerpt
			tc.change(&checkPolicy, &checkSnapshot, &text)
			if err := checkSnapshot.Revalidate(checkPolicy, text); !errors.Is(err, tc.want) {
				t.Fatalf("revalidation returned %v; want %v", err, tc.want)
			}
		})
	}
}
