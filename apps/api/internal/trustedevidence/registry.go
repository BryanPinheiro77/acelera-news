// Package trustedevidence is the reviewed registry that decides which web
// documents can count as evidence and at which tier (ADR 0036). A model never
// assigns tiers; it only proposes URLs that Go classifies here.
package trustedevidence

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const RegistryVersion = "trusted-evidence-v5"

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
	if forgeUserContent(host, path) {
		return Classification{}, false
	}
	var best *Entry
	bestLength := -1
	// Company sites serve the same publication under locale prefixes such as
	// /cn/blogs/ or /ja-jp/whats-new/; shared hosts never get this, because a
	// short first segment there can be a user or organization namespace.
	candidates := []string{path}
	if stripped, ok := withoutLocale(path); ok && !SharedHosts[host] {
		candidates = append(candidates, stripped)
	}
	for _, candidate := range candidates {
		for i := range entries {
			e := &entries[i]
			if e.Host != host || hasPrefix(candidate, e.Exclude) {
				continue
			}
			length := matchLength(candidate, e.Paths)
			if length > bestLength {
				best, bestLength = e, length
			}
		}
	}
	if best == nil {
		return Classification{}, false
	}
	return Classification{Tier: best.Tier, Domain: domain, Subject: best.Subject, Aliases: best.Aliases}, true
}

// forgeSegments are pages on code forges where anyone can write (issues,
// pull requests, discussions, comments) or that collaborators edit freely
// (wikis). An owner's namespace never makes them speak for the owner.
var forgeSegments = map[string]bool{"issues": true, "pull": true, "pulls": true, "discussions": true,
	"wiki": true, "-": true, "merge_requests": true, "compare": true}

func forgeUserContent(host, path string) bool {
	if host != "github.com" && host != "gitlab.com" {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if forgeSegments[strings.ToLower(segment)] {
			return true
		}
	}
	return false
}

// SharedHosts let outsiders publish under their own namespaces; entries on them
// must name owner-controlled paths that end at a full segment.
var SharedHosts = map[string]bool{"github.com": true, "gitlab.com": true, "huggingface.co": true, "linkedin.com": true,
	"medium.com": true, "youtube.com": true, "x.com": true, "reddit.com": true, "substack.com": true,
	"boards.greenhouse.io": true, "jobs.lever.co": true, "jobs.ashbyhq.com": true,
	// gov.br hosts many agencies; two-letter agency paths must not read as locales.
	"gov.br": true}

var localeSegment = regexp.MustCompile(`^[A-Za-z]{2}(-[A-Za-z]{2})?$`)

// withoutLocale drops a leading /xx/ or /xx-yy/ segment.
func withoutLocale(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, "/")
	if !ok {
		return "", false
	}
	segment, remainder, found := strings.Cut(rest, "/")
	if !found || !localeSegment.MatchString(segment) {
		return "", false
	}
	return "/" + remainder, true
}

// SiteFor returns a host that publishes as the named subject (or one of its
// aliases), for directing a search at the subject's own channel. Shared hosts
// are skipped because a site: search there is not owner-scoped.
func SiteFor(subject string) (string, bool) {
	for _, e := range entries {
		if e.Tier != verification.TierPrimary || SharedHosts[e.Host] || careersEntry(e) {
			continue
		}
		if verification.SameSubject(e.Subject, subject) {
			return e.Host, true
		}
		for _, alias := range e.Aliases {
			if verification.SameSubject(alias, subject) {
				return e.Host, true
			}
		}
	}
	return "", false
}

// careersEntry marks job sites, which confirm openings but not news.
func careersEntry(e Entry) bool {
	text := strings.ToLower(e.Host + " " + strings.Join(e.Paths, " "))
	for _, marker := range []string{"career", "carreira", "job", "vagas"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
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
