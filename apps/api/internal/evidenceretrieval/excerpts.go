package evidenceretrieval

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const (
	maxExcerptRunes      = 600
	maxDocumentRunes     = 1800
	maxDocumentExcerpts  = 3
	maxNormalizedBytes   = 2 << 20
	excerptPolicyVersion = "source-excerpts-v1"
	ccByLicense          = "https://creativecommons.org/licenses/by/4.0/"
	postgresLicense      = "https://www.postgresql.org/about/licence/"
)

var (
	errLinkOnly     = errors.New("evidence location is link-only")
	errSection      = errors.New("evidence section is outside the permitted scope")
	errRightsRecord = errors.New("evidence rights record is incomplete")
	errExcerptLimit = errors.New("evidence excerpt exceeds the selection limit")
)

type sectionKind uint8

const (
	goReleaseEntry sectionKind = iota + 1
	goChange
	postgresOverview
	postgresMigration
	postgresChange
	kubernetesScheduleRow
	kubernetesFeatureRow
	kubernetesDeprecation
)

type releaseDateKind uint8

const (
	plannedRelease releaseDateKind = iota + 1
	actualRelease
)

// extractedSection is produced by a trusted extraction and rights review step.
// Complete means the contiguous text includes any required caveat or context.
// The selector checks the structured record and never infers these facts from
// document prose.
type extractedSection struct {
	kind         sectionKind
	id           string
	version      string
	dateKind     releaseDateKind
	start, end   int
	projectOwned bool
	complete     bool
	rights       excerptRights
}

// For PostgreSQL, canonicalDoc is the licensed chapter that a trusted reviewer
// matched to the archive excerpt. Notice holds the complete applicable notice,
// which a URL alone cannot replace.
type excerptRights struct {
	license      string
	attribution  string
	notice       string
	canonicalDoc string
}

type excerptDocument struct {
	project     string
	observation Observation
	text        string // Normalized document from the trusted extractor.
	sections    []extractedSection
}

// excerptReference is the metadata-only projection for future verification
// history. It contains neither verbatim evidence nor the notice body.
type excerptReference struct {
	Provenance    Reference
	PolicyVersion string
	SectionID     string
	Version       string
	DateKind      releaseDateKind
	License       string
	Attribution   string
	CanonicalDoc  string
}

// preparedExcerpt belongs to the current in-memory run. Only reference is
// intended for the history layer. Snapshot can recheck the exact text at use.
type preparedExcerpt struct {
	snapshot  Snapshot
	reference excerptReference
	text      string
	notice    string
}

var postgresChapter = regexp.MustCompile(`^https://www\.postgresql\.org/docs/[0-9]+(\.[0-9]+)?/release-([0-9]+(-[0-9]+)*)\.html$`)

// prepareExcerpts validates the entire selection for one verification run.
// Ineligible inputs return no prepared batch. The caller can omit a refused
// candidate and build a new complete selection with another evidence source.
func prepareExcerpts(policy Policy, documents []excerptDocument) ([]preparedExcerpt, error) {
	if err := policy.validate(); err != nil {
		return nil, err
	}
	if len(documents) > verification.MaxEvidenceDocuments {
		return nil, errExcerptLimit
	}
	type usage struct{ excerpts, runes int }
	totals := make(map[string]usage)
	var result []preparedExcerpt
	for _, doc := range documents {
		target, err := sources.EvidenceFor(doc.project, doc.observation.FinalURL)
		if err != nil {
			return nil, ErrLocation
		}
		if len(doc.text) > maxNormalizedBytes || !utf8.ValidString(doc.text) {
			return nil, errExcerptLimit
		}
		total := totals[target.URL]
		for _, section := range doc.sections {
			if len(result) >= verification.MaxEvidenceDocuments {
				return nil, errExcerptLimit
			}
			if err := eligibleSection(target, section); err != nil {
				return nil, err
			}
			if section.start < 0 || section.end <= section.start || section.end > len(doc.text) {
				return nil, errSection
			}
			selected := doc.text[section.start:section.end]
			if !boundedExcerptField(selected, maxExcerptRunes) {
				return nil, errExcerptLimit
			}
			total.runes += utf8.RuneCountInString(selected)
			total.excerpts++
			if total.excerpts > maxDocumentExcerpts || total.runes > maxDocumentRunes {
				return nil, errExcerptLimit
			}
			// Clone the excerpt so its lifetime cannot retain the whole document.
			text := strings.Clone(selected)
			snapshot, err := Capture(policy, doc.project, doc.observation, text)
			if err != nil {
				return nil, err
			}
			result = append(result, preparedExcerpt{
				snapshot: snapshot,
				reference: excerptReference{
					Provenance: snapshot.Reference(), PolicyVersion: excerptPolicyVersion,
					SectionID: strings.Clone(section.id), Version: strings.Clone(section.version), DateKind: section.dateKind,
					License: strings.Clone(section.rights.license), Attribution: strings.Clone(section.rights.attribution),
					CanonicalDoc: strings.Clone(section.rights.canonicalDoc),
				},
				text: text, notice: strings.Clone(section.rights.notice),
			})
		}
		totals[target.URL] = total
	}
	return result, nil
}

func eligibleSection(target sources.EvidenceTarget, section extractedSection) error {
	license := ccByLicense
	allowed := false
	switch target.Project {
	case "go":
		allowed = (target.DocumentType == "release_history" && section.kind == goReleaseEntry) ||
			(target.DocumentType == "release_notes" && section.kind == goChange)
	case "postgresql":
		if target.DocumentType != "release_notes" {
			return errLinkOnly
		}
		license = postgresLicense
		allowed = section.kind == postgresOverview || section.kind == postgresMigration || section.kind == postgresChange
	case "kubernetes":
		switch target.URL {
		case "https://kubernetes.io/releases/", "https://kubernetes.io/releases/notes/":
			return errLinkOnly
		case "https://kubernetes.io/releases/patch-releases/":
			allowed = section.kind == kubernetesScheduleRow
		case "https://kubernetes.io/docs/reference/using-api/feature-gates/":
			allowed = section.kind == kubernetesFeatureRow
		case "https://kubernetes.io/docs/reference/using-api/deprecation-guide/":
			allowed = section.kind == kubernetesDeprecation
		default:
			// The upstream changelog has a mutable registry URL. A later
			// revision verifier must bind the exact upstream commit first.
			return errLinkOnly
		}
	}
	if !allowed || !section.projectOwned || !section.complete ||
		!metadataLabel(section.id, 128) || !metadataLabel(section.version, 64) {
		return errSection
	}
	switch section.kind {
	case goReleaseEntry, kubernetesScheduleRow:
		if section.dateKind != plannedRelease && section.dateKind != actualRelease {
			return errSection
		}
	default:
		if section.dateKind != 0 {
			return errSection
		}
	}
	rights := section.rights
	if rights.license != license || !metadataLabel(rights.attribution, 500) ||
		(rights.notice != "" && !boundedExcerptField(rights.notice, 8000)) {
		return errRightsRecord
	}
	if license == postgresLicense {
		if rights.notice == "" || !matchesPostgresChapter(target.URL, section.version, rights.canonicalDoc) {
			return errRightsRecord
		}
	} else if rights.canonicalDoc != "" {
		return errRightsRecord
	}
	return nil
}

func matchesPostgresChapter(archiveURL, version, chapterURL string) bool {
	if len(chapterURL) > 256 {
		return false
	}
	archiveVersion := strings.TrimSuffix(strings.TrimPrefix(archiveURL, "https://www.postgresql.org/docs/release/"), "/")
	if version != archiveVersion {
		return false
	}
	chapter := postgresChapter.FindStringSubmatch(chapterURL)
	if chapter == nil {
		return false
	}
	chapterVersion := strings.ReplaceAll(chapter[2], "-", ".")
	// Modern major releases use a short chapter name, such as release-18.html
	// for the archive's 18.0. Patch and older three-part versions keep all parts.
	return chapterVersion == version ||
		(!strings.Contains(chapterVersion, ".") && chapterVersion+".0" == version)
}

func boundedExcerptField(text string, max int) bool {
	return len(text) <= max*utf8.UTFMax && utf8.ValidString(text) &&
		utf8.RuneCountInString(text) <= max && strings.TrimSpace(text) != ""
}

func metadataLabel(value string, max int) bool {
	return boundedExcerptField(value, max) && strings.IndexFunc(value, unicode.IsControl) == -1
}
