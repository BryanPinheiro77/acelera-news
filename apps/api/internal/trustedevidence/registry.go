// Package trustedevidence is the reviewed registry that decides which web
// documents can count as evidence and at which tier (ADR 0036). A model never
// assigns tiers; it only proposes URLs that Go classifies here.
package trustedevidence

import (
	"net/url"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const RegistryVersion = "trusted-evidence-v1"

// Entry matches a host, its subdomains and an optional path prefix. The most
// specific entry wins, so github.com/golang can be Go's primary source while
// the rest of github.com is not admitted.
type Entry struct {
	Host       string
	PathPrefix string
	Tier       string
	Subject    string   // Required for primary entries: who the source speaks for.
	Aliases    []string // Other names for Subject that claims may use.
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
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	domain := verification.RegistrableDomain(raw)
	if host == "" || domain == "" {
		return Classification{}, false
	}
	var best *Entry
	for i := range entries {
		e := &entries[i]
		if !hostMatches(host, e.Host) || !strings.HasPrefix(u.EscapedPath(), e.PathPrefix) {
			continue
		}
		if best == nil || specificity(e) > specificity(best) {
			best = e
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

func hostMatches(host, entry string) bool {
	return host == entry || strings.HasSuffix(host, "."+entry)
}

func specificity(e *Entry) int {
	return len(e.Host)*1000 + len(e.PathPrefix)
}
