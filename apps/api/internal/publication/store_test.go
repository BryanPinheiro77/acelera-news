package publication

import (
	"context"
	"errors"
	"testing"
)

func TestPublicConstructorsNeverEnablePublication(t *testing.T) {
	for _, s := range []*Store{nil, {}, New(nil)} {
		if _, err := s.Apply(context.Background(), "attempt"); !errors.Is(err, ErrDisabled) {
			t.Fatal("constructor enabled publication")
		}
		if _, err := s.Withdraw(context.Background(), "operation", 1, 1, "source_withdrawn"); !errors.Is(err, ErrDisabled) {
			t.Fatal("constructor enabled withdrawals")
		}
	}
}

func TestInvalidActionsCannotReachDatabase(t *testing.T) {
	s := &Store{enabled: true}
	ctx := context.Background()
	for _, id := range []string{"", "bad/id"} {
		if _, err := s.Apply(ctx, id); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := s.Withdraw(ctx, "withdraw", 1, 1, "untrusted reason body"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, "attempt"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
