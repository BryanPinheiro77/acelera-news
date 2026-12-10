package providerbudget_test

import (
	"context"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

func TestInvalidInputsAndMissingPoolCannotAuthorizeDispatch(t *testing.T) {
	s := providerbudget.Store{}
	ctx := context.Background()
	for _, tc := range []struct{ run, id, operation string }{
		{"", "id", "search"}, {"run", "", "search"}, {"run", "id", "publish"}, {"run", "bad/id", "search"},
	} {
		_, err := s.Reserve(ctx, tc.run, tc.id, tc.operation, fixtureQuote(t, tc.operation))
		want(t, err, providerbudget.ErrInvalid)
	}
	_, err := s.Reserve(ctx, "run", "id", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrUnavailable)
	want(t, s.Dispatch(ctx, "id", "owner"), providerbudget.ErrUnavailable)
	want(t, s.Finish(ctx, "id", "owner", "succeeded", &providerbudget.Usage{Prompt: 10, Completion: 1, Total: 2}), providerbudget.ErrInvalid)
	want(t, s.Finish(ctx, "id", "owner", "reserved", nil), providerbudget.ErrInvalid)
}
