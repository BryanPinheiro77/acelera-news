// Package reading composes publication visibility, source admission and language
// plans. Reads never fetch publishers, enqueue jobs or call a model.
package reading

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

var ErrPreference = errors.New("invalid reading preference")

type Text struct {
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Abstract string `json:"abstract,omitempty"`
}

// TranslationRecord binds a body to the same exact key as its descriptor.
// The repository can load stored results; no provider/generation is enabled.
type TranslationRecord struct {
	Descriptor readinglanguage.Translation
	Text       *Text
}

type Service struct {
	Load              func(context.Context, int64) (articles.PublishedReading, error)
	Admit             func(string, string, readinglanguage.Scope) readinglanguage.Permissions
	LookupTranslation func(context.Context, readinglanguage.TranslationKey) (*TranslationRecord, error)
	// LoadBody reads a stored AI-written body (ADR 0058) for an exact story
	// version and language. Optional: without it, or on failure, the page
	// shows the summary.
	LoadBody func(ctx context.Context, articleID int64, version int, language string) (*articlebody.Body, error)
	// BodyPending reports whether a body in language is still expected
	// (articlebody.Store.Pending); nil means never.
	BodyPending func(ctx context.Context, articleID int64, language string) (bool, error)
}

// Body is the AI-written retelling of a news story, in DisplayLanguage's
// locale. Sources are the pages it was written from, the story first.
// Body is an AI-written text: a news retelling (ADR 0058) or, for papers and
// advisories, an explanation whose paragraphs carry their part (ADR 0064).
type Body struct {
	Kind       string       `json:"kind"`
	Language   string       `json:"language"`
	Paragraphs []string     `json:"paragraphs"`
	Sections   []int        `json:"sections,omitempty"`
	Sources    []BodySource `json:"sources"`
}

type BodySource struct {
	URL  string `json:"url"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Document struct {
	// Research carries the admitted complete abstract for the selected scope.
	// Its language/state is described by the document, never by a card translation.
	Research          *Research                       `json:"research,omitempty"`
	ID                int64                           `json:"id"`
	SourceName        string                          `json:"source_name"`
	OriginalURL       string                          `json:"original_url"`
	OriginalTitle     string                          `json:"original_title"`
	OriginalLanguage  string                          `json:"original_language"`
	Author            string                          `json:"author"`
	Published         *time.Time                      `json:"published_at"`
	Updated           *time.Time                      `json:"source_updated_at"`
	ContentVersion    int64                           `json:"content_version"`
	Scope             readinglanguage.Scope           `json:"scope"`
	Status            readinglanguage.ReadingStatus   `json:"status"`
	Reason            readinglanguage.Reason          `json:"reason"`
	TargetLanguage    string                          `json:"target_language"`
	DisplayLanguage   string                          `json:"display_language"`
	OriginalAvailable bool                            `json:"original_available"`
	TranslationKind   readinglanguage.TranslationKind `json:"translation_kind"`
	Content           *Text                           `json:"content"`
	// PartialSummary: the summary holds only verified sentences (ADR 0042).
	PartialSummary bool `json:"partial_summary,omitempty"`
	// PeerReviewed: the paper's source publishes only peer-reviewed papers.
	PeerReviewed bool `json:"peer_reviewed,omitempty"`
	// Confirmation: "confirmed", "reported" or "official" for news (ADR 0057, 0059).
	Confirmation string `json:"confirmation,omitempty"`
	// Advisory is CISA's public catalog record for a KEV entry, in English.
	Advisory *Advisory `json:"advisory,omitempty"`
	// Body is present for news with a stored body in the displayed language.
	Body *Body `json:"body,omitempty"`
	// BodyPending names the kind of body ("news", "paper" or "advisory")
	// still expected in that language when none exists yet.
	BodyPending string `json:"body_pending,omitempty"`
	// AlsoIn lists other sources' reports of the same story (ADR 0067).
	AlsoIn []articles.AlsoIn `json:"also_in,omitempty"`
	// ContentType and Topics are the current classification, which the
	// reader uses to list related publications (issue #215).
	ContentType articles.ContentType `json:"content_type,omitempty"`
	Topics      []articles.Topic     `json:"topics,omitempty"`
}

// Advisory shows a KEV record in full; NVDURL links the CVE's own page.
type Advisory struct {
	CVEID          string   `json:"cve_id"`
	Vendor         string   `json:"vendor"`
	Product        string   `json:"product"`
	Name           string   `json:"name"`
	DateAdded      string   `json:"date_added"`
	Description    string   `json:"description"`
	ForensicTriage string   `json:"forensic_triage"`
	RequiredAction string   `json:"required_action"`
	DueDate        string   `json:"due_date"`
	RansomwareUse  string   `json:"ransomware_use"`
	Notes          string   `json:"notes"`
	CWEs           []string `json:"cwes"`
	NVDURL         string   `json:"nvd_url"`
}

type Research struct {
	articles.ResearchMetadata
	ReviewStatus string `json:"review_status"`
}

func (s Service) Read(ctx context.Context, id int64, platform, choice string) (Document, error) {
	preferences, err := readinglanguage.NewPreferences("").WithPlatform(platform)
	if err != nil {
		return Document{}, ErrPreference
	}
	preferences, err = preferences.WithArticle(id, choice)
	if err != nil {
		return Document{}, ErrPreference
	}
	if s.Load == nil || s.Admit == nil {
		return Document{}, errors.New("reading unavailable")
	}
	item, err := s.Load(ctx, id)
	if err != nil {
		return Document{}, err
	}
	if item.ID != id || item.Snapshot.ArticleID != id || item.Snapshot.OriginalLanguage != item.Language || item.Snapshot.Scope != readinglanguage.TitleSummary {
		return Document{}, errors.New("invalid reading snapshot")
	}
	permissions := s.Admit(item.SourceID, item.ContentScope, item.Snapshot.Scope)
	if item.SourceID == "arxiv" && item.Research != nil {
		abstractPermissions := s.Admit(item.SourceID, item.ContentScope, readinglanguage.ResearchAbstract)
		if abstractPermissions.ReadAbstract {
			item.Snapshot.Scope = readinglanguage.ResearchAbstract
			permissions = abstractPermissions
			if articles.ValidateResearch(*item.Research) != nil {
				return Document{}, errors.New("research unavailable")
			}
		}
	}
	plan, err := readinglanguage.Resolve(item.Snapshot, preferences, permissions, nil)
	if err != nil {
		return Document{}, err
	}
	var record *TranslationRecord
	if plan.Reason == readinglanguage.TranslationMissing && s.LookupTranslation != nil {
		key, err := readinglanguage.NewTranslationKey(item.Snapshot, readinglanguage.Locale(plan.TargetLanguage))
		if err != nil {
			return Document{}, err
		}
		record, err = s.LookupTranslation(ctx, key)
		if err != nil {
			return Document{}, errors.New("reading unavailable")
		}
		if record != nil {
			descriptor := record.Descriptor
			// A ready descriptor without a usable body is not a ready translation.
			if descriptor.Status == readinglanguage.TranslationReady && !validTranslationText(record.Text, item.Snapshot.Scope) {
				descriptor.Status = readinglanguage.TranslationUnavailable
			}
			plan, err = readinglanguage.Resolve(item.Snapshot, preferences, permissions, &descriptor)
			if err != nil {
				return Document{}, err
			}
		}
	}
	document := Document{ID: item.ID, SourceName: item.SourceName, OriginalURL: item.URL, PeerReviewed: sources.PeerReviewed(item.SourceID), Confirmation: item.Confirmation, AlsoIn: item.AlsoIn,
		ContentType: item.ContentType, Topics: item.Topics,
		OriginalLanguage: item.Language, Author: item.Author, Published: item.Published, Updated: item.Updated,
		ContentVersion: item.Snapshot.ContentVersion, Scope: item.Snapshot.Scope, Status: plan.Status, Reason: plan.Reason,
		TargetLanguage: plan.TargetLanguage, DisplayLanguage: plan.DisplayLanguage, OriginalAvailable: plan.OriginalAvailable, PartialSummary: item.PartialSummary,
		TranslationKind: plan.TranslationKind}
	// The catalog record follows the same read permission as the summary: a
	// revoked source exposes none of it.
	if a := item.Advisory; a != nil && permissions.ReadOriginal {
		cwes := a.CWEs
		if cwes == nil {
			cwes = []string{}
		}
		document.Advisory = &Advisory{CVEID: a.CVEID, Vendor: a.Vendor, Product: a.Product, Name: a.Name, DateAdded: a.DateAdded,
			Description: a.Description, ForensicTriage: a.ForensicTriage, RequiredAction: a.RequiredAction, DueDate: a.DueDate, RansomwareUse: a.RansomwareUse, Notes: a.Notes, CWEs: cwes,
			NVDURL: "https://nvd.nist.gov/vuln/detail/" + a.CVEID}
	}
	if plan.OriginalAvailable {
		document.OriginalTitle = item.Title
	}
	if item.Snapshot.Scope == readinglanguage.ResearchAbstract {
		if plan.Status == readinglanguage.Original || plan.Status == readinglanguage.Translated {
			metadata := *item.Research
			metadata.Authors = append([]string{}, metadata.Authors...)
			metadata.Categories = append([]string(nil), metadata.Categories...)
			if plan.Status == readinglanguage.Translated {
				metadata.Abstract = record.Text.Abstract
			}
			document.Research = &Research{ResearchMetadata: metadata, ReviewStatus: "unknown"}
			document.Content = &Text{Title: item.Title}
		}
	} else if plan.Status == readinglanguage.Original {
		document.Content = &Text{Title: item.Title, Summary: item.Summary}
	} else if plan.Status == readinglanguage.Translated {
		copy := *record.Text
		document.Content = &copy
	}
	if permissions.ReadOriginal && s.LoadBody != nil && sources.AllowsArticleBody(item.SourceID) {
		language := ""
		switch {
		case document.Content != nil:
			language = bodyLanguage(plan.DisplayLanguage)
		case plan.OriginalAvailable && plan.TargetLanguage != "":
			// The body is written in the target language, not translated, so
			// it reads before the title/summary translation is ready; the
			// title stays in the original language.
			language = bodyLanguage(plan.TargetLanguage)
		}
		document.Body = s.body(ctx, item, language)
		if document.Body == nil && language != "" && s.BodyPending != nil {
			// A failed lookup only omits the notice.
			if pending, err := s.BodyPending(ctx, item.ID, language); err == nil && pending {
				document.BodyPending = bodyKind(item)
			}
		}
	}

	return document, nil
}

// bodyLanguage maps a display language to the locale bodies are written in.
func bodyLanguage(display string) string {
	switch lower := strings.ToLower(display); {
	case strings.HasPrefix(lower, "pt"):
		return "pt-BR"
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return "en"
	case lower == "es" || strings.HasPrefix(lower, "es-"):
		return "es"
	}
	return ""
}

// body degrades to none on any failure: the summary still reads correctly.
func (s Service) body(ctx context.Context, item articles.PublishedReading, language string) *Body {
	if language == "" {
		return nil
	}
	stored, err := s.LoadBody(ctx, item.ID, int(item.Snapshot.ContentVersion), language)
	if err != nil || stored == nil || len(stored.Paragraphs) == 0 || len(stored.Sources) == 0 || stored.Kind != bodyKind(item) ||
		(stored.Kind != articlebody.KindNews && len(stored.Sections) != len(stored.Paragraphs)) {
		return nil
	}
	body := &Body{Kind: stored.Kind, Language: language, Paragraphs: append([]string(nil), stored.Paragraphs...),
		Sections: append([]int(nil), stored.Sections...)}
	credited := map[string]bool{}
	for _, source := range stored.Sources {
		u, err := url.Parse(source.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return nil
		}
		// An SBC paper is read from its record page's PDF, so the record and
		// the paper share a URL: credit it once, under its first role.
		if credited[source.URL] {
			continue
		}
		credited[source.URL] = true
		name := strings.TrimPrefix(u.Hostname(), "www.")
		if source.Role == articlebody.RoleOriginal || source.Role == articlebody.RoleRecord || source.Role == articlebody.RolePaper {
			name = item.SourceName
		}
		body.Sources = append(body.Sources, BodySource{URL: source.URL, Name: name, Role: source.Role})
	}
	return body
}

// bodyKind is the text an item gets: an explanation for papers and KEV
// advisories, a retelling for news.
func bodyKind(item articles.PublishedReading) string {
	switch {
	case item.Advisory != nil:
		return articlebody.KindAdvisory
	case item.Research != nil || sources.IsSBC(item.SourceID):
		return articlebody.KindPaper
	}
	return articlebody.KindNews
}

func validText(text *Text) bool {
	return text != nil && text.Abstract == "" && utf8.ValidString(text.Title) && utf8.ValidString(text.Summary) &&
		strings.TrimSpace(text.Title) != "" && utf8.RuneCountInString(text.Title) <= 500 && utf8.RuneCountInString(text.Summary) <= 1300 // translation.MaxTranslatedSummaryRunes
}

func validTranslationText(value *Text, scope readinglanguage.Scope) bool {
	if scope != readinglanguage.ResearchAbstract {
		return validText(value)
	}
	return value != nil && value.Title == "" && value.Summary == "" && utf8.ValidString(value.Abstract) &&
		!strings.ContainsRune(value.Abstract, 0) && strings.TrimSpace(value.Abstract) != "" && utf8.RuneCountInString(value.Abstract) <= articles.MaxAbstractCharacters && len(value.Abstract) <= 32<<10
}
