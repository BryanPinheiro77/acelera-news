package translationstorage

import (
	"context"
	"errors"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"strings"
	"testing"
)

func TestRepositoryInputAndUnavailablePool(t *testing.T) {
	s := New(nil)
	if _, err := s.Begin(context.Background(), "valid-request", keyFixture()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for _, request := range []string{"", strings.Repeat("x", 129), "bad.id", "../bad", "contains space"} {
		if _, err := s.Begin(context.Background(), request, keyFixture()); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid request accepted", err)
		}
	}
	for _, change := range []func(*readinglanguage.TranslationKey){
		func(k *readinglanguage.TranslationKey) { k.Scope = readinglanguage.FullText }, func(k *readinglanguage.TranslationKey) { k.ContentHash = [32]byte{} },
		func(k *readinglanguage.TranslationKey) { k.Target = "fr" }, func(k *readinglanguage.TranslationKey) { k.OriginalLanguage = "bad_tag_!" }, func(k *readinglanguage.TranslationKey) { k.ArticleID = 0 },
	} {
		key := keyFixture()
		change(&key)
		if _, err := s.Lookup(context.Background(), key); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid key accepted", err)
		}
	}
}
