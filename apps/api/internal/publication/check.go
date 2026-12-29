package publication

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/pipelinelog"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"github.com/jackc/pgx/v5"
)

// ErrCheckStarted means this attempt has a capture but no committed
// publication event. An automatic retry must not dispatch it again.
var ErrCheckStarted = errors.New("verification check already started without a publication event")

// CheckEvidence carries the registry assessment of one document (ADR 0036).
// Tier, Domain and Subject come from the trusted registry, never from a model.
type CheckEvidence struct {
	ID      string
	Tier    string
	Domain  string
	Subject string
	Excerpt verificationhistory.ObservedExcerpt
}

// CheckServices are trusted Go collaborators. AllowsArticle checks current
// candidate rights through local rules without I/O. Managed calls must use the
// budget ledger and respect the supplied context through dispatch. Retrieve
// assigns registry tiers independently of the model.
type CheckServices struct {
	AllowsArticle func(verificationhistory.Capture) bool
	Extract       func(context.Context, verification.ExtractionInput) (verification.Extraction, error)
	Retrieve      func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error)
	Assess        func(context.Context, verification.Request) (verification.Assessment, error)
	// Classify stores the extraction's story type and topics for discovery.
	// Optional; a failure never affects verification or publication.
	Classify func(context.Context, verificationhistory.Capture, verification.Classification)
}

// RunObservedCheck joins the offline stores for one explicit attempt. A
// committed capture is required before any collaborator runs. Existing attempts
// only expose a committed transition event and never repeat model work.
func (s *Store) RunObservedCheck(ctx context.Context, attempt string, articleID int64, versions verificationhistory.Versions,
	policy evidenceretrieval.Policy, services CheckServices) (result Result, resultErr error) {
	started := time.Now()
	label := ""
	defer func() {
		if resultErr == nil && label != "" {
			pipelinelog.Record(ctx, "verification", label, started)
			return
		}
		pipelinelog.Record(ctx, "verification", publicationOutcome(result, resultErr), started)
	}()
	if err := s.gate(); err != nil {
		return Result{}, err
	}
	if !identifier(policy.RunID) || len(policy.RunID) > 64 || policy.MaxAge <= 0 || policy.AllowsExcerpt == nil ||
		services.AllowsArticle == nil || services.Extract == nil || services.Retrieve == nil || services.Assess == nil {
		return Result{}, ErrInvalid
	}
	history := verificationhistory.Store{Pool: s.pool}
	capture, created, err := history.Start(ctx, attempt, articleID, versions)
	if err != nil {
		return Result{}, err
	}
	if !created {
		label = "reused"
		// An attribution interrupted after the result was applied completes
		// here, without repeating any provider call.
		if services.AllowsArticle(capture) {
			if _, err := s.recoverAttributions(ctx, attempt); err != nil {
				return Result{}, err
			}
		}
		var event Result
		err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			// A publication credited to the outlet follows the apply event.
			event, err = recorded(ctx, tx, "attributed:"+attempt)
			if errors.Is(err, ErrNotFound) {
				event, err = recorded(ctx, tx, "apply:"+attempt)
			}
			return err
		})
		if errors.Is(err, ErrNotFound) {
			return Result{}, ErrCheckStarted
		}
		return event, err
	}

	// technology is set once the extraction kept the story in scope, and
	// noEvidence once retrieval found nothing to assess. Only then may a
	// retrieval_failure become a story credited to its outlet: an operational
	// failure says nothing about the story and is retried instead.
	technology, noEvidence := false, false
	attribute := func(applied Result, reason string) (Result, error) {
		if reason == "retrieval_failure" && !noEvidence {
			return applied, nil
		}
		if !technology || !attributable(reason) || ctx.Err() != nil || !services.AllowsArticle(capture) {
			return applied, nil
		}
		published, err := s.publishAttributed(ctx, attempt, articleID, capture.Input.ContentVersion, capture.ContentHash)
		if errors.Is(err, ErrConflict) {
			return applied, nil
		}
		if err != nil {
			return applied, err
		}
		label = SourceAttributed
		return published, nil
	}
	// fail records reason. stage and cause only reach the worker log, so the
	// operational cause of a failed check can be told apart (issue #194).
	fail := func(reason, stage string, cause error) (Result, error) {
		logCheckFailure(articleID, attempt, reason, stage, cause)
		label = "failed"
		if reason == "budget_exhausted" {
			label = "budget_denied"
		}
		if ctx.Err() != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			_, err := history.RecordFailure(cleanup, attempt, "canceled")
			return Result{}, errors.Join(ctx.Err(), err)
		}
		if _, err := history.RecordFailure(ctx, attempt, reason); err != nil {
			return Result{}, err
		}
		applied, err := s.Apply(ctx, attempt)
		if err != nil {
			return applied, err
		}
		return attribute(applied, reason)
	}
	if ctx.Err() != nil || !services.AllowsArticle(capture) {
		return fail("retrieval_failure", "rights_before_extract", ctx.Err())
	}
	extracted, err := services.Extract(ctx, capture.Input)
	if err != nil {
		return fail(checkCallFailure(err), "extract", err)
	}
	request := verification.Request{ArticleID: articleID, ContentVersion: capture.Input.ContentVersion,
		Title: capture.Input.Title, Summary: capture.Input.Summary, Claims: extracted.Claims}
	if extracted.ContractVersion != verification.ExtractionVersion || extracted.ContentSnapshot != capture.InputSnapshot || request.Validate() != nil {
		return fail("invalid_extraction_output", "extract_output", nil)
	}
	if services.Classify != nil {
		services.Classify(ctx, capture, extracted.Classification)
	}
	// Only technology stories are published; anything else is withheld for
	// good before paid retrieval and assessment.
	if !extracted.Classification.Technology {
		label = "out_of_scope"
		if _, err := history.RecordOutOfScope(ctx, attempt, request); err != nil {
			return Result{}, err
		}
		return s.Apply(ctx, attempt)
	}
	technology = true
	if ctx.Err() != nil || !services.AllowsArticle(capture) {
		return fail("retrieval_failure", "rights_before_retrieve", ctx.Err())
	}
	evidence, err := services.Retrieve(ctx, capture, request.Claims)
	if err != nil && checkCallFailure(err) == "budget_exhausted" {
		return fail("budget_exhausted", "retrieve", err)
	}
	noEvidence = errors.Is(err, evidenceretrieval.ErrNoEvidence) || (err == nil && len(evidence) == 0)
	if err != nil || len(evidence) == 0 || len(evidence) > verification.MaxEvidenceDocuments {
		return fail("retrieval_failure", retrievalStage(err, noEvidence), err)
	}
	clock, cancel := context.WithTimeout(ctx, 2*time.Second)
	err = s.pool.QueryRow(clock, "SELECT clock_timestamp()").Scan(&policy.Now)
	if err != nil {
		err = database.WithContextCause(clock, ErrUnavailable)
	}
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return fail("canceled", "clock", ctx.Err())
		}
		return Result{}, err
	}
	observations := make(map[string]evidenceretrieval.Snapshot, len(evidence))
	excerpts := make(map[string]verificationhistory.ObservedExcerpt, len(evidence))
	var deadline time.Time
	for _, item := range evidence {
		excerpt := item.Excerpt
		if err := excerpt.Snapshot.Revalidate(policy, excerpt.Text); err != nil {
			return fail("retrieval_failure", "revalidate", err)
		}
		ref := excerpt.Snapshot.Reference()
		if expires := ref.Deadline(policy.MaxAge); deadline.IsZero() || expires.Before(deadline) {
			deadline = expires
		}
		request.Evidence = append(request.Evidence, verification.Evidence{ID: item.ID, URL: ref.Final.URL,
			Text: excerpt.Text, RetrievedAt: ref.ObservedAt, Admitted: item.Tier != "", Primary: item.Tier == verification.TierPrimary,
			Tier: item.Tier, Domain: item.Domain, Subject: item.Subject})
		observations[item.ID] = excerpt.Snapshot
		excerpts[item.ID] = excerpt
	}
	if request.Validate() != nil {
		return fail("retrieval_failure", "evidence_request", request.Validate())
	}
	if ctx.Err() != nil || !services.AllowsArticle(capture) {
		return fail("retrieval_failure", "rights_before_assess", ctx.Err())
	}
	// Sample after the rights callbacks, then limit the model context to the
	// remaining evidence lifetime. The monotonic start bounds the query delay.
	start := time.Now()
	clock, cancel = context.WithTimeout(ctx, 2*time.Second)
	err = s.pool.QueryRow(clock, "SELECT clock_timestamp()").Scan(&policy.Now)
	if err != nil {
		err = database.WithContextCause(clock, ErrUnavailable)
	}
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return fail("canceled", "clock", ctx.Err())
		}
		return Result{}, err
	}
	assessmentCtx, finishAssessment := context.WithDeadline(ctx, start.Add(deadline.Sub(policy.Now)))
	defer finishAssessment()
	if assessmentCtx.Err() != nil {
		return fail("retrieval_failure", "evidence_expired", nil)
	}
	assessment, err := services.Assess(assessmentCtx, request)
	assessmentErr := assessmentCtx.Err()
	finishAssessment()
	if assessmentErr != nil {
		return fail("retrieval_failure", "assess_deadline", assessmentErr)
	}
	if err != nil {
		return fail(checkCallFailure(err), "assess", err)
	}
	if ctx.Err() != nil || !services.AllowsArticle(capture) {
		return fail("retrieval_failure", "rights_after_assess", ctx.Err())
	}
	checked, err := history.RecordObservedAssessment(ctx, attempt, request, assessment, observations)
	if err != nil {
		return Result{}, err
	}
	if checked.PolicyOutcome == "eligible" {
		label = "completed"
	} else {
		label = checked.PolicyOutcome
	}
	allowsExcerpt := policy.AllowsExcerpt
	policy.AllowsExcerpt = func(target sources.EvidenceTarget, excerpt string) bool {
		return services.AllowsArticle(capture) && allowsExcerpt(target, excerpt)
	}
	applied, err := s.ApplyObserved(ctx, attempt, policy, excerpts)
	if err != nil || checked.PolicyOutcome != "withheld" {
		return applied, err
	}
	return attribute(applied, checked.Reason)
}

func retrievalStage(err error, noEvidence bool) string {
	switch {
	case noEvidence:
		return "no_evidence"
	case err != nil:
		return "retrieve"
	}
	return "evidence_count"
}

// logCheckFailure reports why a check failed. A story with no usable evidence
// is ordinary; anything else is an operational cause worth a warning. The
// error text is bounded: it can quote provider or page details.
func logCheckFailure(articleID int64, attempt, reason, stage string, cause error) {
	level := slog.LevelWarn
	if stage == "no_evidence" {
		level = slog.LevelInfo
	}
	detail := ""
	if cause != nil {
		detail = cause.Error()
		if runes := []rune(detail); len(runes) > 300 {
			detail = string(runes[:300])
		}
	}
	slog.Log(context.Background(), level, "verification failed", "article_id", articleID, "attempt", attempt,
		"reason", reason, "stage", stage, "error", detail)
}

func checkCallFailure(err error) string {
	// Any refusal by the budget ledger stops the round: spent limits, an
	// expired price review, an accounting halt, an unresolved attempt or
	// unavailable ledger storage, or the provider refusing the account itself
	// (exhausted balance, rejected key). None of them says anything about the article.
	for _, refusal := range []error{providerbudget.ErrRunLimit, providerbudget.ErrDayLimit, providerbudget.ErrDollars,
		providerbudget.ErrPricing, providerbudget.ErrHalted, providerbudget.ErrBusy, providerbudget.ErrUnavailable,
		providerbudget.ErrAccount} {
		if errors.Is(err, refusal) {
			return "budget_exhausted"
		}
	}
	return "provider_failure"
}
