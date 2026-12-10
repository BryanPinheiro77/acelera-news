package sources

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const EvidenceRegistryVersion = "official-release-documents-v1"

// EvidenceTarget admits a document location for retrieval, not its claims as true.
// It grants neither content-republication rights nor primary-evidence verdicts.
type EvidenceTarget struct {
	Project         string
	URL             string
	DocumentType    string
	RegistryVersion string
}

type evidenceRule struct {
	project, host, kind string
	path                *regexp.Regexp
}

var evidenceRules = []evidenceRule{
	{"go", "go.dev", "release_history", regexp.MustCompile(`^/doc/devel/release$`)},
	{"go", "go.dev", "release_notes", regexp.MustCompile(`^/doc/go1\.[0-9]+$`)},
	{"postgresql", "www.postgresql.org", "release_index", regexp.MustCompile(`^/docs/release/$`)},
	{"postgresql", "www.postgresql.org", "release_notes", regexp.MustCompile(`^/docs/release/[0-9]+\.[0-9]+(\.[0-9]+)?/$`)},
	{"kubernetes", "kubernetes.io", "release_index", regexp.MustCompile(`^/releases/(notes/|patch-releases/)?$`)},
	{"kubernetes", "kubernetes.io", "feature_reference", regexp.MustCompile(`^/docs/reference/using-api/(feature-gates|deprecation-guide)/$`)},
	{"kubernetes", "github.com", "release_notes", regexp.MustCompile(`^/kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1\.[0-9]+\.md$`)},
}

// FindEvidence applies exact host/path rules. Search ranking cannot broaden them.
// Index pages help discovery; they are not release-specific proof by themselves.
func FindEvidence(raw string) (EvidenceTarget, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || strings.TrimSpace(raw) != raw || strings.Contains(raw, "%") {
		return EvidenceTarget{}, errors.New("invalid evidence URL")
	}
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.RawPath != "" || u.Path == "" {
		return EvidenceTarget{}, errors.New("invalid evidence URL")
	}
	clean := path.Clean(u.Path)
	if u.Path != clean && u.Path != clean+"/" {
		return EvidenceTarget{}, errors.New("ambiguous evidence path")
	}
	host := strings.ToLower(u.Host)
	for _, rule := range evidenceRules {
		if host == rule.host && rule.path.MatchString(u.Path) {
			u.Host = host
			u.Fragment = ""
			u.RawFragment = ""
			return EvidenceTarget{Project: rule.project, URL: u.String(), DocumentType: rule.kind, RegistryVersion: EvidenceRegistryVersion}, nil
		}
	}
	return EvidenceTarget{}, errors.New("evidence document is not admitted")
}

// EvidenceFor prevents a document from another project being admitted for this
// request. Version, feature and semantic applicability require later assessment.
func EvidenceFor(project, raw string) (EvidenceTarget, error) {
	target, err := FindEvidence(raw)
	if err != nil {
		return EvidenceTarget{}, err
	}
	if target.Project != project {
		return EvidenceTarget{}, errors.New("evidence project mismatch")
	}
	return target, nil
}
