package translationstorage

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

func abstractFixture(t *testing.T) (fixture, *Store, readinglanguage.TranslationKey, *atomic.Bool) {
	t.Helper()
	f, s, key, allow := repositoryFixture(t)
	_, err := f.pool.Exec(f.ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
 VALUES('arxiv','Synthetic research only','https://preview.invalid/arxiv','https://preview.invalid','https://preview.invalid/terms','metadata_and_summary');
 UPDATE articles SET source_id='arxiv'; UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`)
	if err != nil {
		t.Fatal(err)
	}
	metadata := articles.ResearchMetadata{ID: "2612.00001", Version: 1, Abstract: strings.Repeat("Synthetic complete abstract. ", 60) + "We do not claim causality. [7] n=128; E=mc^2.", Categories: []string{"cs.AI"}, Authors: []string{"Synthetic Author"}, AnnounceType: "new", FeedGeneratedAt: time.Now().UTC()}
	data, _ := json.Marshal(metadata)
	_, err = f.pool.Exec(f.ctx, `INSERT INTO paper_metadata(article_id,arxiv_id,arxiv_version,content_version,content_hash,metadata) VALUES($1,$2,1,2,$3,$4)`, f.articleID, metadata.ID, f.hash[:], data)
	if err != nil {
		t.Fatal(err)
	}
	s.admit = func(source, stored string, scope readinglanguage.Scope) readinglanguage.Permissions {
		accepted := source == "arxiv" && stored == "metadata_and_summary"
		return readinglanguage.Permissions{ReadOriginal: accepted, ReadAbstract: accepted, Translate: true, TranslateAbstract: accepted && allow.Load()}
	}
	key.Scope = readinglanguage.ResearchAbstract
	key.ContentVersion = 2
	return f, s, key, allow
}

func abstractReady() Completion {
	return Completion{Outcome: "ready", Reason: "translation_completed", Kind: readinglanguage.Machine, Text: &reading.Text{Abstract: "Não afirmamos causalidade. [7] n=128; E=mc^2."}, Provenance: Provenance{"synthetic", "synthetic", "abstract-v1"}}
}

func TestAbstractSharedLifecycleAndReadOnlyReader(t *testing.T) {
	f, s, key, _ := abstractFixture(t)
	enqueued, err := s.Enqueue(f.ctx, key.Snapshot)
	if err != nil || enqueued.Created != 2 {
		t.Fatal(enqueued, err)
	}
	response, doc := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
	if response.Code != 200 || doc.Scope != key.Scope || doc.Status != readinglanguage.Queued || doc.Content != nil || doc.Research != nil {
		t.Fatal(doc, response.Body.String())
	}
	lease, err := s.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	generator := &localGenerator{}
	result, err := s.ExecuteClaimed(f.ctx, lease, generator, "synthetic-abstract-job", key)
	if err != nil || result.Saved.Status != "ready" || generator.calls != 1 {
		t.Fatal(result, err)
	}
	counts := tableCounts(t, f)
	response, doc = readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
	if response.Code != 200 || doc.Status != readinglanguage.Translated || doc.Research == nil || doc.Research.Abstract != "Resumo científico sintético completo. [7] n=128; E=mc^2." || doc.Content.Title != "Synthetic original" || doc.Content.Summary != "" || doc.TranslationKind != readinglanguage.Machine {
		t.Fatal(doc, response.Body.String())
	}
	response, doc = readHTTP(t, f, integratedReader(f, s), "?language=pt-BR&choice=original")
	if response.Code != 200 || doc.Status != readinglanguage.Original || !strings.Contains(doc.Research.Abstract, "We do not claim causality") {
		t.Fatal("original missing", doc)
	}
	if tableCounts(t, f) != counts {
		t.Fatal("GET created domain or provider work")
	}
	result, err = s.ExecuteClaimed(f.ctx, lease, generator, "synthetic-abstract-job", key)
	if err != nil || result.Skipped == "" || generator.calls != 1 {
		t.Fatal("replay generated again", result, err)
	}
	summaryKey := key
	summaryKey.Scope = readinglanguage.TitleSummary
	if record, err := s.Lookup(f.ctx, summaryKey); err != nil || record != nil {
		t.Fatal("abstract reused as card translation", err)
	}
}

func TestAbstractRightsVersionsAndMetadataFailClosed(t *testing.T) {
	for _, scenario := range []string{"revoked", "beyond_excerpt", "missing_metadata", "wrong_metadata_version", "unknown_language", "withdrawn"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, allow := abstractFixture(t)
			if _, err := s.Begin(f.ctx, "abstract-before-change", key); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "revoked":
				allow.Store(false)
			case "beyond_excerpt":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=3,content_hash=decode(repeat('42',32),'hex');
   UPDATE paper_metadata SET content_version=3,content_hash=decode(repeat('42',32),'hex'),metadata=jsonb_set(metadata,'{abstract}',to_jsonb((metadata->>'abstract')||' Changed after the excerpt.'))`)
				if err != nil {
					t.Fatal(err)
				}
			case "missing_metadata":
				if _, err := f.pool.Exec(f.ctx, `DELETE FROM paper_metadata`); err != nil {
					t.Fatal(err)
				}
			case "wrong_metadata_version":
				if _, err := f.pool.Exec(f.ctx, `UPDATE paper_metadata SET content_version=3`); err != nil {
					t.Fatal(err)
				}
			case "unknown_language":
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET original_language='und'`); err != nil {
					t.Fatal(err)
				}
			case "withdrawn":
				if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic'`); err != nil {
					t.Fatal(err)
				}
			}
			result, err := s.Complete(f.ctx, "abstract-before-change", abstractReady())
			if err != nil || result.Outcome == "ready" {
				t.Fatal("invalid ready body accepted", result, err)
			}
			if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
				t.Fatal("ineligible translation served", record, err)
			}
			var bodies int
			if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results WHERE abstract IS NOT NULL`).Scan(&bodies); err != nil || bodies != 0 {
				t.Fatal("ineligible body retained", err)
			}
		})
	}
}

func TestAbstractReadyRevocationAndScopeIsolation(t *testing.T) {
	f, s, key, allow := abstractFixture(t)
	if _, err := s.Begin(f.ctx, "abstract-ready", key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(f.ctx, "abstract-ready", readyFixture()); err != ErrInvalid {
		t.Fatal("summary satisfied abstract attempt", err)
	}
	if _, err := s.Complete(f.ctx, "abstract-ready", abstractReady()); err != nil {
		t.Fatal(err)
	}
	allow.Store(false)
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("revoked ready translation served", err)
	}
	_, doc := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
	if doc.Status != readinglanguage.Unavailable || !doc.OriginalAvailable || doc.Content != nil {
		t.Fatal(doc)
	}
	_, doc = readHTTP(t, f, integratedReader(f, s), "?choice=original")
	if doc.Status != readinglanguage.Original || doc.Research == nil {
		t.Fatal("original lost after translation revocation")
	}
	var retained int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results WHERE abstract IS NOT NULL`).Scan(&retained); err != nil || retained != 1 {
		t.Fatal("immutable history erased", err)
	}
}

func TestAbstractUsesExistingDispatchBudgetAndCancellation(t *testing.T) {
	f, s, key, allow := abstractFixture(t)
	if _, err := s.Enqueue(f.ctx, key.Snapshot); err != nil {
		t.Fatal(err)
	}
	lease, err := s.ClaimUnstarted(f.ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	work, err := s.begin(f.ctx, "abstract-budget", key, lease.OwnerToken)
	if err != nil {
		t.Fatal(err)
	}
	reservation := reserveTranslation(t, f, "abstract-budget")
	request := translation.Request{RequestID: "abstract-budget", Key: key, Original: work.Original}
	allow.Store(false)
	requireError(t, s.dispatchClaimed(f.ctx, lease, request, reservation), ErrNotAdmitted)
	checkReservationState(t, f, reservation.ID, "reserved")
	allow.Store(true)
	if err := s.dispatchClaimed(f.ctx, lease, request, reservation); err != nil {
		t.Fatal(err)
	}
	checkReservationState(t, f, reservation.ID, "dispatched")
	if err := s.dispatchClaimed(f.ctx, lease, request, reservation); err == nil {
		t.Fatal("budget dispatch replay accepted")
	}
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	if _, err := translation.Execute(ctx, s, &localGenerator{}, "canceled-abstract", key); err == nil {
		t.Fatal("canceled work started")
	}
}

func TestAbstractReadySnapshotChangesAndSQLScopeEnforcement(t *testing.T) {
	f, s, key, _ := abstractFixture(t)
	begin, err := s.Begin(f.ctx, "abstract-sql-scope", key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary) VALUES($1,'ready','translation_completed','human','Wrong scope','Card summary')`, begin.Attempt.ID)
	sqlState(t, err, "23514")
	if _, err := s.Complete(f.ctx, "abstract-sql-scope", abstractReady()); err != nil {
		t.Fatal(err)
	}
	// Re-publish the corrected fictional version: stale-ready rejection must not
	// depend only on the automatic withholding trigger.
	_, err = f.pool.Exec(f.ctx, `UPDATE articles SET content_hash=decode(repeat('43',32),'hex');
 UPDATE paper_metadata SET content_version=3,content_hash=decode(repeat('43',32),'hex'),arxiv_version=2,
 metadata=jsonb_set(jsonb_set(metadata,'{abstract}',to_jsonb((metadata->>'abstract')||' A changed final conclusion.')),'{version}','2');
 UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`)
	if err != nil {
		t.Fatal(err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("stale ready reused", record, err)
	}
	_, doc := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
	if doc.Status == readinglanguage.Translated || doc.Content != nil {
		t.Fatal("old ready result served", doc)
	}
	_, doc = readHTTP(t, f, integratedReader(f, s), "?choice=original")
	if doc.Research == nil || !strings.HasSuffix(doc.Research.Abstract, "A changed final conclusion.") {
		t.Fatal("corrected original unavailable", doc)
	}
}

func TestAbstractFailureBudgetSizeAndUnknownAdmission(t *testing.T) {
	for _, reason := range []string{"budget_denied", "uncertain_execution", "provider_failure"} {
		t.Run(reason, func(t *testing.T) {
			f, s, key, _ := abstractFixture(t)
			generator := &localGenerator{failure: &translation.Failure{Reason: reason}}
			result, err := translation.Execute(f.ctx, s, generator, "abstract-failed", key)
			if err == nil || result.Saved.Status != "failed" || result.Saved.Reason != reason {
				t.Fatal(result, err)
			}
			_, doc := readHTTP(t, f, integratedReader(f, s), "?language=pt-BR")
			if doc.Status != readinglanguage.Failed || doc.Content != nil || doc.Research != nil || !doc.OriginalAvailable {
				t.Fatal(doc)
			}
		})
	}
	for _, scenario := range []string{"unknown", "oversized", "summary_permission"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, _ := abstractFixture(t)
			switch scenario {
			case "unknown":
				_, err := f.pool.Exec(f.ctx, `UPDATE articles SET original_language='und'; UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''; UPDATE paper_metadata SET content_version=3`)
				if err != nil {
					t.Fatal(err)
				}
				key.ContentVersion = 3
				key.OriginalLanguage = "und"
			case "oversized":
				_, err := f.pool.Exec(f.ctx, `UPDATE paper_metadata SET metadata=jsonb_set(metadata,'{abstract}',to_jsonb(repeat('é',17000)))`)
				if err != nil {
					t.Fatal(err)
				}
			case "summary_permission":
				s.admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
					return readinglanguage.Permissions{ReadOriginal: true, ReadAbstract: true, Translate: true}
				}
			}
			before := tableCounts(t, f)
			if _, err := s.Enqueue(f.ctx, key.Snapshot); err == nil {
				t.Fatal("ineligible abstract queued")
			}
			if before != tableCounts(t, f) {
				t.Fatal("rejected input created work")
			}
		})
	}
}

func TestAbstractTerminalHistoryDoesNotDependOnCurrentMetadata(t *testing.T) {
	f, s, key, _ := abstractFixture(t)
	if _, err := s.Begin(f.ctx, "abstract-metadata-failure", key); err != nil {
		t.Fatal(err)
	}
	// Metadata remains SQL-valid but fails the domain contract. A failed execution
	// still needs an immutable completion and must retain its uncertainty barrier.
	if _, err := f.pool.Exec(f.ctx, `UPDATE paper_metadata SET metadata=jsonb_set(metadata,'{categories}','[]')`); err != nil {
		t.Fatal(err)
	}
	completion := Completion{Outcome: "failed", Reason: "uncertain_execution"}
	result, err := s.Complete(f.ctx, "abstract-metadata-failure", completion)
	if err != nil || result.Reason != "uncertain_execution" {
		t.Fatal(result, err)
	}
	result, err = s.Complete(f.ctx, "abstract-metadata-failure", completion)
	if err != nil || !result.Replay {
		t.Fatal("terminal replay depended on current metadata", result, err)
	}
	if record, err := s.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("invalid metadata admitted", record, err)
	}
}
