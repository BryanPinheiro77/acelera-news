package translationstorage

import (
	"context"
	"errors"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestEnqueueRejectsInvalidIdentityAndUnavailableStore(t *testing.T) {
	store := New(nil)
	if counts, err := store.Enqueue(context.Background(), readinglanguage.Snapshot{}); !errors.Is(err, ErrInvalid) || counts != (EnqueueResult{}) {
		t.Fatal("invalid snapshot accepted", counts, err)
	}
	if counts, err := store.Enqueue(context.Background(), keyFixture().Snapshot); !errors.Is(err, ErrUnavailable) || counts != (EnqueueResult{}) {
		t.Fatal("unavailable storage reported enqueue success", counts, err)
	}
}
