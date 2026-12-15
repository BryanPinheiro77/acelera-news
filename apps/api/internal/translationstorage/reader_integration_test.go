package translationstorage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// Same-package fixtures grant admission only to isolated synthetic records. The
// production constructor and cmd/api keep the real source registry unchanged.
func integratedReader(f fixture, s *Store) reading.Service {
	return reading.Service{Load: articles.Store{Pool: f.pool}.ReadPublished, Admit: s.admit, LookupTranslation: s.Lookup}
}

func readHTTP(t *testing.T, f fixture, service reading.Service, query string) (*httptest.ResponseRecorder, reading.Document) {
	t.Helper()
	store := articles.Store{Pool: f.pool}
	handler := httpapi.NewHandler(f.pool.Ping, store.ListPublished, service.Read)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/v1/articles/%d/reading%s", f.articleID, query), nil).WithContext(f.ctx)
	handler.ServeHTTP(response, request)
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("reading response became cacheable")
	}
	var doc reading.Document
	if response.Code == http.StatusOK {
		if err := json.Unmarshal(response.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
	}
	return response, doc
}

func tableCounts(t *testing.T, f fixture) [4]int64 {
	t.Helper()
	var n [4]int64
	err := f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM translations),(SELECT count(*) FROM translation_attempts),(SELECT count(*) FROM translation_results),(SELECT count(*) FROM provider_attempts)`).Scan(&n[0], &n[1], &n[2], &n[3])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReaderHTTPStoredTranslationStates(t *testing.T) {
	for _, scenario := range []string{"missing", "pending", "failed", "canceled", "ready_machine", "ready_human", "original", "same_language", "other_target"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, _ := repositoryFixture(t)
			if scenario != "missing" {
				if _, err := s.Begin(f.ctx, "synthetic-reader-state", key); err != nil {
					t.Fatal(err)
				}
				switch scenario {
				case "failed":
					if _, err := s.Complete(f.ctx, "synthetic-reader-state", Completion{Outcome: "failed", Reason: "provider_failure"}); err != nil {
						t.Fatal(err)
					}
				case "canceled":
					if _, err := s.Complete(f.ctx, "synthetic-reader-state", Completion{Outcome: "canceled", Reason: "canceled"}); err != nil {
						t.Fatal(err)
					}
				case "ready_machine", "original", "same_language", "other_target":
					if _, err := s.Complete(f.ctx, "synthetic-reader-state", readyFixture()); err != nil {
						t.Fatal(err)
					}
				case "ready_human":
					input := readyFixture()
					input.Kind = readinglanguage.Human
					input.Provenance = Provenance{}
					if _, err := s.Complete(f.ctx, "synthetic-reader-state", input); err != nil {
						t.Fatal(err)
					}
				}
			}
			reader := integratedReader(f, s)
			calls := 0
			reader.LookupTranslation = func(ctx context.Context, key readinglanguage.TranslationKey) (*reading.TranslationRecord, error) {
				calls++
				return s.Lookup(ctx, key)
			}
			query := "?language=pt-BR"
			if scenario == "original" {
				query += "&choice=original"
			}
			if scenario == "same_language" {
				query = "?language=en"
			}
			if scenario == "other_target" {
				query += "&choice=es"
			}
			before := tableCounts(t, f)
			response, doc := readHTTP(t, f, reader, query)
			if response.Code != http.StatusOK || doc.ID != f.articleID || doc.Scope != readinglanguage.TitleSummary || !doc.OriginalAvailable {
				t.Fatalf("%d %s", response.Code, response.Body.String())
			}
			want := readinglanguage.Unavailable
			switch scenario {
			case "pending":
				want = readinglanguage.Pending
			case "failed":
				want = readinglanguage.Failed
			case "ready_machine", "ready_human":
				want = readinglanguage.Translated
			case "original", "same_language":
				want = readinglanguage.Original
			}
			if doc.Status != want {
				t.Fatalf("status=%q want=%q body=%s", doc.Status, want, response.Body.String())
			}
			target := "pt-BR"
			if scenario == "other_target" {
				target = "es"
			} else if scenario == "original" || scenario == "same_language" {
				target = "en"
			}
			if doc.TargetLanguage != target {
				t.Fatal("platform/override target changed", doc.TargetLanguage)
			}
			if want == readinglanguage.Translated {
				if doc.Content == nil || doc.Content.Title != readyFixture().Text.Title || doc.DisplayLanguage != "pt-BR" || doc.ContentVersion != 1 {
					t.Fatal("stored translation was not served with exact language/version")
				}
				kind := readinglanguage.Machine
				if scenario == "ready_human" {
					kind = readinglanguage.Human
				}
				if doc.TranslationKind != kind {
					t.Fatal("translation attribution changed")
				}
			} else if want == readinglanguage.Original {
				if doc.Content == nil || doc.Content.Title != "Synthetic original" || doc.DisplayLanguage != "en" || doc.TranslationKind != "" || calls != 0 {
					t.Fatal("original choice queried or displayed a translation")
				}
			} else if doc.Content != nil || doc.DisplayLanguage != "" || doc.TranslationKind != "" {
				t.Fatal("non-ready state exposed translation text")
			}
			if doc.SourceName != "Synthetic fixture only" || doc.OriginalURL != "https://preview.invalid/original" || doc.OriginalLanguage != "en" || doc.Published != nil {
				t.Fatal("source provenance or unknown date changed")
			}
			if tableCounts(t, f) != before {
				t.Fatal("reading created attempts/results or provider calls")
			}
			for _, private := range []string{"submission_hash", "content_hash", "synthetic-provider", "synthetic-model", "request_id"} {
				if strings.Contains(response.Body.String(), private) {
					t.Fatal("private repository metadata leaked", private)
				}
			}
		})
	}
}

func TestReaderHTTPProductionAdmissionServesStoredReady(t *testing.T) {
	f, _, key, _ := repositoryFixture(t)
	// Admit the real InfoQ definition for original summaries only, with a synthetic
	// published article. No publisher fetch, source expansion or paid call occurs.
	store := articles.Store{Pool: f.pool}
	source, err := sources.Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AdmitSource(f.ctx, source); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET source_id='infoq' WHERE id=$1`, f.articleID); err != nil {
		t.Fatal(err)
	}
	// The real correction trigger withholds changed source metadata. Restore
	// visibility only for this isolated synthetic fixture, never real candidates.
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason='' WHERE id=$1`, f.articleID); err != nil {
		t.Fatal(err)
	}
	item, err := store.ReadPublished(f.ctx, f.articleID)
	if err != nil {
		t.Fatal(err)
	}
	key.Snapshot = item.Snapshot
	var id int64
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
        VALUES($1,$2,$3,$4,'title_summary','pt-BR') RETURNING id`, key.ArticleID, key.ContentVersion, key.ContentHash[:], key.OriginalLanguage).Scan(&id); err != nil {
		t.Fatal(err)
	}
	attempt := f.attempt(t, id, "synthetic-unadmitted-cache")
	f.current(t, id, attempt)
	if _, err := f.pool.Exec(f.ctx, readySQL, attempt); err != nil {
		t.Fatal(err)
	}
	production := New(f.pool)
	reader := integratedReader(f, production)
	before := tableCounts(t, f)
	response, doc := readHTTP(t, f, reader, "?language=pt-BR")
	// ADR 0044: production admission now allows the admitted source's
	// translated title and summary, so the exact stored result is served.
	if response.Code != 200 || doc.Status != readinglanguage.Translated || doc.Content == nil || !doc.OriginalAvailable {
		t.Fatalf("admitted ready translation not served: %s", response.Body.String())
	}
	if record, err := production.Lookup(f.ctx, key); err != nil || record == nil {
		t.Fatal("repository refused an admitted translation", err)
	}
	response, doc = readHTTP(t, f, reader, "?language=pt-BR&choice=original")
	if response.Code != 200 || doc.Status != readinglanguage.Original || doc.Content.Title != "Synthetic original" {
		t.Fatal("permitted original unavailable")
	}
	if tableCounts(t, f) != before {
		t.Fatal("production read changed history")
	}
}

func TestReaderHTTPInvalidationRevocationAndPublication(t *testing.T) {
	for _, scenario := range []string{"changed", "permission_revoked", "withdrawn", "withheld", "unknown"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, allow := repositoryFixture(t)
			if _, err := s.Begin(f.ctx, "synthetic-reader-invalidate", key); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Complete(f.ctx, "synthetic-reader-invalidate", readyFixture()); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "changed":
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1,content_hash=decode(repeat('03',32),'hex')`); err != nil {
					t.Fatal(err)
				}
			case "permission_revoked":
				allow.Store(false)
			case "withdrawn":
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic'`); err != nil {
					t.Fatal(err)
				}
			case "withheld":
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='withheld',withheld_reason='synthetic'`); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				f.articleID++
			}
			before := tableCounts(t, f)
			response, doc := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
			want := 200
			if scenario == "changed" || scenario == "withdrawn" || scenario == "withheld" || scenario == "unknown" {
				want = 404
			}
			if response.Code != want || doc.Content != nil || strings.Contains(response.Body.String(), readyFixture().Text.Title) {
				t.Fatalf("stale/hidden translation exposed: %d %s", response.Code, response.Body.String())
			}
			if want == 200 && doc.Status != readinglanguage.Unavailable {
				t.Fatal("invalidation did not withhold translation")
			}
			if tableCounts(t, f) != before {
				t.Fatal("invalidation read changed stored history")
			}
		})
	}
}

func TestReaderHTTPLookupFailureAndCanceledContext(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-reader-failure", key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-reader-failure", readyFixture()); err != nil {
		t.Fatal(err)
	}
	reader := integratedReader(f, s)
	// Force a real PostgreSQL lookup failure only in this random test schema.
	if _, err := f.pool.Exec(f.ctx, `DROP VIEW translation_reading_current`); err != nil {
		t.Fatal(err)
	}
	response, _ := readHTTP(t, f, reader, "?language=pt-BR")
	if response.Code != 503 || strings.Contains(response.Body.String(), "translation_reading_current") {
		t.Fatal("lookup error leaked details or looked like success")
	}
	response, doc := readHTTP(t, f, reader, "?language=pt-BR&choice=original")
	if response.Code != 200 || doc.Content == nil || doc.Status != readinglanguage.Original {
		t.Fatal("original unnecessarily depended on translation storage")
	}
	response, _ = readHTTP(t, f, reader, "?language=fr")
	if response.Code != 400 {
		t.Fatal("invalid reading preference accepted")
	}
	canceled, cancel := context.WithCancel(f.ctx)
	cancel()
	f.ctx = canceled
	response, _ = readHTTP(t, f, reader, "?language=pt-BR")
	if response.Code != 503 {
		t.Fatal("canceled request returned a reading body")
	}
}

func TestReaderLookupRejectsCorrectionBetweenLoadAndTranslation(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-reader-interleave", key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "synthetic-reader-interleave", readyFixture()); err != nil {
		t.Fatal(err)
	}
	reader := integratedReader(f, s)
	load := reader.Load
	reader.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
		item, err := load(ctx, id)
		if err != nil {
			return item, err
		}
		_, err = f.pool.Exec(ctx, `UPDATE articles SET content_version=content_version+1,content_hash=decode(repeat('04',32),'hex') WHERE id=$1`, id)
		return item, err
	}
	response, doc := readHTTP(t, f, reader, "?language=pt-BR")
	if response.Code != 200 || doc.Status != readinglanguage.Unavailable || doc.Content != nil {
		t.Fatal("interleaved correction exposed stale text")
	}
}

func TestReaderHTTPDeadlineBoundsRepositoryLock(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := s.Begin(f.ctx, "synthetic-reader-lock", key); err != nil {
		t.Fatal(err)
	}
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(f.ctx, `SELECT id FROM articles WHERE id=$1 FOR UPDATE`, f.articleID); err != nil {
		t.Fatal(err)
	}
	short, stop := context.WithTimeout(f.ctx, 100*time.Millisecond)
	defer stop()
	f.ctx = short
	start := time.Now()
	response, _ := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
	if response.Code != 503 || time.Since(start) > time.Second {
		t.Fatal("reader failed to propagate shorter request deadline")
	}
}
