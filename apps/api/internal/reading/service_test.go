package reading

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func fixtureService() Service {
	return Service{
		Load: func(context.Context, int64) (articles.PublishedReading, error) {
			return articles.PublishedReading{Article: articles.Article{ID: 1, SourceID: "infoq", SourceName: "Synthetic source", Candidate: articles.Candidate{Title: "Synthetic original", Summary: "Synthetic summary", Language: "en", URL: "https://example.invalid/original"}}, ContentScope: "metadata_and_summary",
				Snapshot: readinglanguage.Snapshot{ArticleID: 1, ContentVersion: 1, ContentHash: [32]byte{1}, OriginalLanguage: "en", Scope: readinglanguage.TitleSummary}}, nil
		},
		Admit: sources.ReadingPermissions,
	}
}

func TestReadCurrentAdmissionAndOriginalChoice(t *testing.T) {
	s := fixtureService()
	// A source whose translation right is withdrawn still reads in the original.
	s.Admit = func(source, stored string, scope readinglanguage.Scope) readinglanguage.Permissions {
		p := sources.ReadingPermissions(source, stored, scope)
		p.Translate = false
		return p
	}
	s.LookupTranslation = func(context.Context, readinglanguage.TranslationKey) (*TranslationRecord, error) {
		t.Fatal("translation lookup without admission")
		return nil, nil
	}
	doc, err := s.Read(context.Background(), 1, "pt-BR", "")
	if err != nil || doc.Status != readinglanguage.Unavailable || doc.Content != nil || !doc.OriginalAvailable || doc.Reason != readinglanguage.TranslationNotAdmitted || doc.OriginalTitle != "Synthetic original" {
		t.Fatalf("%+v %v", doc, err)
	}
	for _, choice := range []string{"original", "en"} {
		doc, err = s.Read(context.Background(), 1, "pt-BR", choice)
		if err != nil || doc.Status != readinglanguage.Original || doc.Content.Title != "Synthetic original" || doc.DisplayLanguage != "en" {
			t.Fatalf("%+v %v", doc, err)
		}
	}
	s.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{}
	}
	doc, err = s.Read(context.Background(), 1, "en", "original")
	if err != nil || doc.Content != nil || doc.OriginalAvailable || doc.OriginalTitle != "" || doc.OriginalURL == "" {
		t.Fatal("revoked content exposed or source link lost")
	}
	for _, scope := range []readinglanguage.Scope{readinglanguage.FullText, readinglanguage.TitleSummary} {
		if p := sources.ReadingPermissions("unknown", "metadata_and_summary", scope); p.ReadOriginal || p.Translate {
			t.Fatal("unknown source admitted")
		}
	}
	if p := sources.ReadingPermissions("infoq", "metadata_and_summary", readinglanguage.FullText); p.ReadOriginal || p.Translate {
		t.Fatal("full text admitted")
	}
	// ADR 0044: admitted title and summary may be translated; title-only may not.
	if p := sources.ReadingPermissions("infoq", "metadata_and_summary", readinglanguage.TitleSummary); !p.ReadOriginal || !p.Translate {
		t.Fatal("admitted summary not translatable")
	}
	if p := sources.ReadingPermissions("infoq", "metadata_and_summary", readinglanguage.TitleOnly); p.Translate {
		t.Fatal("title-only scope translated")
	}
}

func TestReadTranslationStatesAndExactBodies(t *testing.T) {
	for _, status := range []readinglanguage.TranslationStatus{"ready", "pending", "failed", "unavailable", "missing", "stale", "no_body", "invalid_body"} {
		t.Run(string(status), func(t *testing.T) {
			s := fixtureService()
			load := s.Load
			s.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
				item, err := load(ctx, id)
				item.SourceID = "arxiv"
				item.Research = &articles.ResearchMetadata{ID: "2612.00001", Version: 1, Abstract: "Synthetic original abstract", Categories: []string{"cs.AI"}, AnnounceType: "new", FeedGeneratedAt: time.Now().UTC()}
				return item, err
			}
			s.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
				return readinglanguage.Permissions{ReadOriginal: true, Translate: true}
			}
			s.LookupTranslation = func(ctx context.Context, key readinglanguage.TranslationKey) (*TranslationRecord, error) {
				if key.Target != readinglanguage.Portuguese || key.Scope != readinglanguage.TitleSummary {
					t.Fatal("incorrect translation key")
				}
				if status == "missing" {
					return nil, nil
				}
				record := &TranslationRecord{Descriptor: readinglanguage.Translation{Key: key, Status: status, Kind: readinglanguage.Machine}, Text: &Text{Title: "Tradução sintética", Summary: "Resumo sintético"}}
				switch status {
				case "stale":
					record.Descriptor.Status = readinglanguage.TranslationReady
					record.Descriptor.Key.ContentVersion++
				case "no_body":
					record.Descriptor.Status = readinglanguage.TranslationReady
					record.Text = nil
				case "invalid_body":
					record.Descriptor.Status = readinglanguage.TranslationReady
					record.Text.Title = " "
				}
				return record, nil
			}
			doc, err := s.Read(context.Background(), 1, "pt-BR", "")
			if err != nil {
				t.Fatal(err)
			}
			expected := readinglanguage.Unavailable
			switch status {
			case "ready":
				expected = readinglanguage.Translated
			case "pending":
				expected = readinglanguage.Pending
			case "failed":
				expected = readinglanguage.Failed
			}
			if doc.Status != expected || !doc.OriginalAvailable || doc.OriginalTitle != "Synthetic original" {
				t.Fatalf("%+v", doc)
			}
			if doc.Research != nil {
				t.Fatal("original abstract included in non-original reading")
			}
			if expected == readinglanguage.Translated {
				if doc.Content == nil || doc.Content.Title != "Tradução sintética" || doc.TranslationKind != readinglanguage.Machine || doc.DisplayLanguage != "pt-BR" {
					t.Fatal("ready body/provenance missing")
				}
			} else if doc.Content != nil || doc.DisplayLanguage != "" {
				t.Fatal("non-ready state leaked text as translation")
			}
		})
	}
}

func TestReadFailureBoundaries(t *testing.T) {
	s := fixtureService()
	for _, args := range [][2]string{{"fr", ""}, {"en", "fr"}} {
		if _, err := s.Read(context.Background(), 1, args[0], args[1]); !errors.Is(err, ErrPreference) {
			t.Fatal("unsupported preference accepted")
		}
	}
	s.Load = func(context.Context, int64) (articles.PublishedReading, error) {
		return articles.PublishedReading{}, articles.ErrNotFound
	}
	if _, err := s.Read(context.Background(), 1, "en", ""); !errors.Is(err, articles.ErrNotFound) {
		t.Fatal("not-found lost")
	}
}

// A KEV record is served in full with the summary's read permission and not at
// all when the source is revoked.
func TestReadAdvisoryFollowsTheReadPermission(t *testing.T) {
	s := fixtureService()
	load := s.Load
	description := "Synthetic description that is longer than the card excerpt. "
	s.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
		item, err := load(ctx, id)
		item.SourceID = "cisa-kev"
		item.Advisory = &articles.KEVRecord{CVEID: "CVE-2026-0001", Vendor: "Vendor", Product: "Product", Name: "Name", DateAdded: "2026-12-01",
			Description: description, RequiredAction: "Apply updates.", DueDate: "2026-12-22", ForensicTriage: "Synthetic triage"}
		return item, err
	}
	doc, err := s.Read(context.Background(), 1, "en", "original")
	if err != nil || doc.Advisory == nil || doc.Advisory.Description != description || doc.Advisory.ForensicTriage != "Synthetic triage" ||
		doc.Advisory.NVDURL != "https://nvd.nist.gov/vuln/detail/CVE-2026-0001" || doc.Advisory.CWEs == nil {
		t.Fatalf("%+v %v", doc.Advisory, err)
	}
	s.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{}
	}
	if doc, err = s.Read(context.Background(), 1, "en", "original"); err != nil || doc.Advisory != nil {
		t.Fatalf("revoked source exposed its advisory: %+v %v", doc.Advisory, err)
	}
}

// ADR 0058: a stored body appears in the displayed language, credited to the
// pages it was written from; any failure leaves the summary alone.
func TestReadAddsTheBodyInTheDisplayedLanguage(t *testing.T) {
	s := fixtureService()
	var asked []string
	s.LoadBody = func(_ context.Context, id int64, version int, language string) (*articlebody.Body, error) {
		asked = append(asked, language)
		if id != 1 || version != 1 {
			t.Fatalf("wrong key %d %d", id, version)
		}
		return &articlebody.Body{Kind: articlebody.KindNews, Paragraphs: []string{language + " one.", "two.", "three."}, Sources: []articlebody.Source{
			{URL: "https://example.invalid/original", Role: articlebody.RoleOriginal},
			{URL: "https://www.registry.invalid/report", Role: articlebody.RoleCorroborating}}}, nil
	}
	doc, err := s.Read(context.Background(), 1, "pt-BR", "original")
	if err != nil || doc.Body == nil || doc.Body.Language != "en" || doc.Body.Paragraphs[0] != "en one." {
		t.Fatalf("%+v %v", doc.Body, err)
	}
	want := []BodySource{{URL: "https://example.invalid/original", Name: "Synthetic source", Role: "original"},
		{URL: "https://www.registry.invalid/report", Name: "registry.invalid", Role: "corroborating"}}
	if len(doc.Body.Sources) != 2 || doc.Body.Sources[0] != want[0] || doc.Body.Sources[1] != want[1] || doc.Content.Summary != "Synthetic summary" {
		t.Fatalf("%+v", doc.Body.Sources)
	}

	for name, load := range map[string]func(context.Context, int64, int, string) (*articlebody.Body, error){
		"missing": func(context.Context, int64, int, string) (*articlebody.Body, error) { return nil, nil },
		"failure": func(context.Context, int64, int, string) (*articlebody.Body, error) {
			return nil, errors.New("synthetic")
		},
		// A news story never shows an explanation, nor one whose parts are missing.
		"other kind": func(context.Context, int64, int, string) (*articlebody.Body, error) {
			return &articlebody.Body{Kind: articlebody.KindPaper, Paragraphs: []string{"a", "b", "c", "d"}, Sections: []int{1, 2, 3, 4},
				Sources: []articlebody.Source{{URL: "https://example.invalid/original", Role: articlebody.RoleRecord}}}, nil
		},
		"unsafe source": func(context.Context, int64, int, string) (*articlebody.Body, error) {
			return &articlebody.Body{Kind: articlebody.KindNews, Paragraphs: []string{"a", "b", "c"}, Sources: []articlebody.Source{{URL: "javascript:alert(1)", Role: "original"}}}, nil
		},
	} {
		s.LoadBody = load
		doc, err := s.Read(context.Background(), 1, "pt-BR", "original")
		if err != nil || doc.Body != nil || doc.Content == nil {
			t.Fatalf("%s: %+v %v", name, doc.Body, err)
		}
	}

	// Without read permission there is no content, so no body either.
	s.LoadBody = func(context.Context, int64, int, string) (*articlebody.Body, error) {
		t.Fatal("body loaded without permission")
		return nil, nil
	}
	s.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{}
	}
	if doc, err := s.Read(context.Background(), 1, "en", "original"); err != nil || doc.Body != nil {
		t.Fatal("revoked source exposed a body")
	}
	if len(asked) != 1 {
		t.Fatalf("asked %v", asked)
	}
}

func TestBodyLanguageMapsDisplayLanguages(t *testing.T) {
	for display, want := range map[string]string{"pt-BR": "pt-BR", "pt": "pt-BR", "en": "en", "en-US": "en", "es": "es", "fr": "", "": ""} {
		if got := bodyLanguage(display); got != want {
			t.Errorf("%q: got %q", display, got)
		}
	}
}

// A body is written in the target language, so it reads while the title and
// summary translation is still queued; the title stays in the original.
func TestReadShowsTheBodyBeforeTheTranslationIsReady(t *testing.T) {
	s := fixtureService()
	s.LookupTranslation = func(context.Context, readinglanguage.TranslationKey) (*TranslationRecord, error) { return nil, nil }
	var asked string
	s.LoadBody = func(_ context.Context, _ int64, _ int, language string) (*articlebody.Body, error) {
		asked = language
		return &articlebody.Body{Kind: articlebody.KindNews, Paragraphs: []string{"um.", "dois.", "três."}, Sources: []articlebody.Source{{URL: "https://example.invalid/original", Role: articlebody.RoleOriginal}}}, nil
	}
	doc, err := s.Read(context.Background(), 1, "pt-BR", "")
	if err != nil || doc.Content != nil || doc.Status == readinglanguage.Translated || doc.OriginalTitle != "Synthetic original" {
		t.Fatalf("%+v %v", doc, err)
	}
	if asked != "pt-BR" || doc.Body == nil || doc.Body.Language != "pt-BR" || doc.Body.Paragraphs[0] != "um." {
		t.Fatalf("asked %q, body %+v", asked, doc.Body)
	}
}

// ADR 0064: a KEV advisory shows its explanation with its parts and the
// catalog credited to the source; a news retelling stored for it does not.
func TestReadShowsAnAdvisoryExplanation(t *testing.T) {
	s := fixtureService()
	load := s.Load
	s.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
		item, err := load(ctx, id)
		item.SourceID, item.SourceName = sources.KEVSourceID, "CISA KEV"
		item.Advisory = &articles.KEVRecord{CVEID: "CVE-2026-0001", Vendor: "Vendor", Product: "Product", Name: "Name", DateAdded: "2026-12-01",
			Description: "Synthetic flaw.", RequiredAction: "Apply updates.", DueDate: "2026-12-22"}
		return item, err
	}
	kind := articlebody.KindAdvisory
	s.LoadBody = func(_ context.Context, _ int64, _ int, language string) (*articlebody.Body, error) {
		return &articlebody.Body{Kind: kind, Paragraphs: []string{language + " what.", "details.", "impact.", "closing."}, Sections: []int{1, 2, 3, 4},
			Sources: []articlebody.Source{{URL: "https://www.cisa.gov/known-exploited-vulnerabilities-catalog", Role: articlebody.RoleRecord}}}, nil
	}
	doc, err := s.Read(context.Background(), 1, "en", "original")
	if err != nil || doc.Body == nil || doc.Body.Kind != articlebody.KindAdvisory || fmt.Sprint(doc.Body.Sections) != "[1 2 3 4]" ||
		doc.Body.Sources[0].Name != "CISA KEV" || doc.Advisory == nil {
		t.Fatalf("%+v %v", doc.Body, err)
	}
	kind = articlebody.KindNews
	if doc, err = s.Read(context.Background(), 1, "en", "original"); err != nil || doc.Body != nil {
		t.Fatalf("news body on an advisory: %+v %v", doc.Body, err)
	}
}

// An SBC paper's record and PDF come from the same page, credited once.
func TestReadCreditsAPageOnce(t *testing.T) {
	s := fixtureService()
	load := s.Load
	s.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
		item, err := load(ctx, id)
		item.SourceID, item.SourceName = "sbc-sbseg", "SBSeg"
		return item, err
	}
	page := "https://sol.sbc.org.br/index.php/sbseg/article/view/44300"
	s.LoadBody = func(_ context.Context, _ int64, _ int, language string) (*articlebody.Body, error) {
		return &articlebody.Body{Kind: articlebody.KindPaper, Paragraphs: []string{language + " what.", "details.", "impact.", "closing."},
			Sections: []int{1, 2, 3, 4}, Sources: []articlebody.Source{{URL: page, Role: articlebody.RoleRecord}, {URL: page, Role: articlebody.RolePaper}}}, nil
	}
	doc, err := s.Read(context.Background(), 1, "en", "original")
	if err != nil || doc.Body == nil || len(doc.Body.Sources) != 1 || doc.Body.Sources[0].Role != articlebody.RoleRecord {
		t.Fatalf("%+v %v", doc.Body, err)
	}
}

// Issue #200: without a body, the document says whether one is still
// expected in the language the body would be written in; a stored body or a
// failed lookup leaves no notice.
func TestReadSaysWhenABodyIsStillExpected(t *testing.T) {
	s := fixtureService()
	s.LoadBody = func(context.Context, int64, int, string) (*articlebody.Body, error) { return nil, nil }
	var asked []string
	s.BodyPending = func(_ context.Context, id int64, language string) (bool, error) {
		asked = append(asked, language)
		return id == 1, nil
	}
	doc, err := s.Read(context.Background(), 1, "pt-BR", "original")
	if err != nil || doc.Body != nil || doc.BodyPending != articlebody.KindNews || len(asked) != 1 || asked[0] != "en" {
		t.Fatalf("%+v %v %v", doc.BodyPending, asked, err)
	}
	// A paper read in the default scope still names its kind, so the reader
	// says an explanation is coming rather than a story.
	load := s.Load
	s.Load = func(ctx context.Context, id int64) (articles.PublishedReading, error) {
		item, err := load(ctx, id)
		item.SourceID = "sbc-sbes"
		return item, err
	}
	if doc, err := s.Read(context.Background(), 1, "pt-BR", "original"); err != nil || doc.Research != nil || doc.BodyPending != articlebody.KindPaper {
		t.Fatalf("paper: %+v %v", doc.BodyPending, err)
	}
	s.Load = load
	s.BodyPending = func(context.Context, int64, string) (bool, error) { return true, errors.New("synthetic") }
	if doc, err := s.Read(context.Background(), 1, "pt-BR", "original"); err != nil || doc.BodyPending != "" {
		t.Fatal("a failed lookup showed the notice")
	}
	s.BodyPending = func(context.Context, int64, string) (bool, error) {
		t.Fatal("asked about a story that has its body")
		return true, nil
	}
	s.LoadBody = func(context.Context, int64, int, string) (*articlebody.Body, error) {
		return &articlebody.Body{Kind: articlebody.KindNews, Paragraphs: []string{"a.", "b.", "c."},
			Sources: []articlebody.Source{{URL: "https://example.invalid/original", Role: articlebody.RoleOriginal}}}, nil
	}
	if doc, err := s.Read(context.Background(), 1, "pt-BR", "original"); err != nil || doc.Body == nil || doc.BodyPending != "" {
		t.Fatalf("%+v %v", doc, err)
	}
}
