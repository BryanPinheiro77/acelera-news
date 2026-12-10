package verificationhistory_test

import (
	"context"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestInvalidHistoryInputsNeverRequireDatabase(t *testing.T) {
	s := verificationhistory.Store{}
	ctx := context.Background()
	_, err := s.Begin(ctx, "bad/id", 1, versions())
	want(t, err, verificationhistory.ErrInvalid)
	v := versions()
	v.Model = "untrusted provider response with spaces"
	_, err = s.Begin(ctx, "attempt", 1, v)
	want(t, err, verificationhistory.ErrInvalid)
	_, err = s.Begin(ctx, "attempt", 1, versions())
	want(t, err, verificationhistory.ErrUnavailable)
	_, err = s.RecordAssessment(ctx, "attempt", verification.Request{}, verification.Assessment{})
	want(t, err, verificationhistory.ErrInvalid)
	_, err = s.RecordFailure(ctx, "attempt", "provider failure: secret body")
	want(t, err, verificationhistory.ErrInvalid)
	_, err = s.RecordFailure(ctx, "attempt", "canceled")
	want(t, err, verificationhistory.ErrUnavailable)
}

func TestHistoryReferenceBoundsBeforeDatabase(t *testing.T) {
	s := verificationhistory.Store{}
	c := verificationhistory.Capture{Input: verification.ExtractionInput{ArticleID: 1, ContentVersion: 1, Title: "Synthetic title.", Summary: "Synthetic summary."}}
	r, a := assessed(c)
	r.Evidence[0].URL = "https://synthetic.invalid/" + strings.Repeat("x", 4097)
	_, err := s.RecordAssessment(context.Background(), "bounded", r, a)
	want(t, err, verificationhistory.ErrInvalid)
	r, a = assessed(c)
	a.Claims[0].Rationale = strings.Repeat("x", verification.MaxResponseBytes+1)
	_, err = s.RecordAssessment(context.Background(), "bounded", r, a)
	want(t, err, verificationhistory.ErrInvalid)
	r, a = assessed(c)
	a.Claims[0].Rationale = string([]byte{0xff})
	_, err = s.RecordAssessment(context.Background(), "bounded", r, a)
	want(t, err, verificationhistory.ErrInvalid)
}
