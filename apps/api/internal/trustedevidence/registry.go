// Package trustedevidence is the reviewed registry that decides which web
// documents can count as evidence and at which tier (ADR 0036). A model never
// assigns tiers; it only proposes URLs that Go classifies here.
package trustedevidence

import (
	"net/url"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const RegistryVersion = "trusted-evidence-v3"

// Entry admits one exact host ("www." is ignored) and, when Paths is set, only
// those path prefixes. Subdomains never inherit an entry: forums, trackers and
// package indexes on a subject's domain are not its official voice. Exclude
// removes paths such as paid press-release sections from an outlet.
type Entry struct {
	Host    string
	Paths   []string
	Exclude []string
	Tier    string
	Subject string   // Required for primary entries: who the source speaks for.
	Aliases []string // Other unambiguous names for Subject that claims may use.
}

// Classification is the registry decision for one URL.
type Classification struct {
	Tier    string
	Domain  string // Registrable domain (eTLD+1) used for independence counting.
	Subject string
	Aliases []string
}

// Lookup classifies an HTTPS URL. ok is false for anything outside the registry.
func Lookup(raw string) (Classification, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return Classification{}, false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	domain := verification.RegistrableDomain(raw)
	if host == "" || strings.HasSuffix(host, ".") || domain == "" {
		return Classification{}, false
	}
	path := u.EscapedPath()
	var best *Entry
	bestLength := -1
	for i := range entries {
		e := &entries[i]
		if e.Host != host || hasPrefix(path, e.Exclude) {
			continue
		}
		length := matchLength(path, e.Paths)
		if length > bestLength {
			best, bestLength = e, length
		}
	}
	if best == nil {
		return Classification{}, false
	}
	return Classification{Tier: best.Tier, Domain: domain, Subject: best.Subject, Aliases: best.Aliases}, true
}

// SubjectFor returns the registry subject name a claim uses, so "Golang" in a
// claim matches Go's primary source. It returns the canonical subject otherwise.
func (c Classification) SubjectFor(claimSubject string) string {
	for _, alias := range c.Aliases {
		if verification.SameSubject(alias, claimSubject) {
			return alias
		}
	}
	return c.Subject
}

// matchLength returns the longest matching prefix, 0 for an entry without
// paths, or -1 when the entry's paths do not admit this path.
func matchLength(path string, prefixes []string) int {
	if len(prefixes) == 0 {
		return 0
	}
	best := -1
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) && len(prefix) > best {
			best = len(prefix)
		}
	}
	return best
}

func hasPrefix(path string, prefixes []string) bool {
	return matchLength(path, prefixes) > 0
}
