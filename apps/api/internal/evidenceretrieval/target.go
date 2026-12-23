package evidenceretrieval

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/trustedevidence"
)

// WebProject marks documents admitted by the trusted evidence registry (ADR
// 0036) instead of the release-document rules. Their DocumentType is the tier.
const WebProject = "web"

// StoryProject marks the candidate article itself, fetched only to read the
// links it cites. It is never evidence: Capture refuses it.
const StoryProject = "story"

// targetFor resolves a location under the rules of its project. Capture,
// Revalidate and the direct fetcher all use it, so a web target is rechecked
// against the current registry exactly like a release document.
func targetFor(project, raw string) (sources.EvidenceTarget, error) {
	if project == StoryProject {
		canonical, err := canonicalWebURL(raw)
		if err != nil {
			return sources.EvidenceTarget{}, err
		}
		return sources.EvidenceTarget{Project: StoryProject, URL: canonical, DocumentType: "story"}, nil
	}
	if project != WebProject {
		return sources.EvidenceFor(project, raw)
	}
	canonical, err := canonicalWebURL(raw)
	if err != nil {
		return sources.EvidenceTarget{}, err
	}
	class, ok := trustedevidence.Lookup(canonical)
	if !ok {
		return sources.EvidenceTarget{}, errors.New("evidence document is not admitted")
	}
	return sources.EvidenceTarget{Project: WebProject, URL: canonical, DocumentType: class.Tier,
		RegistryVersion: trustedevidence.RegistryVersion}, nil
}

// trackingParams are query parameters that only record how a reader arrived;
// they never select a different document.
var trackingParams = map[string]bool{"ref": true, "source": true, "src": true, "fbclid": true, "gclid": true,
	"mc_cid": true, "mc_eid": true, "topicpagesponsorship": true, "nav": true, "cmpid": true, "sc_channel": true,
	// Seen on registry pages returned by search (2026-12-22): share and
	// campaign markers, and Cloudflare challenge tokens.
	"status": true, "link_source": true, "taid": true, "ref_src": true, "smid": true, "ocid": true, "guccounter": true,
	"__cf_chl_tk": true, "__cf_chl_rt_tk": true, "__cf_chl_f_tk": true}

// canonicalWebURL applies the same strict shape as release documents: HTTPS,
// no credentials, port or percent-encoded path, and an unambiguous path.
// Tracking parameters are dropped; any other query string is refused.
func canonicalWebURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || strings.TrimSpace(raw) != raw || strings.Contains(u.EscapedPath(), "%") {
		return "", errors.New("invalid evidence URL")
	}
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" || u.ForceQuery || u.RawPath != "" {
		return "", errors.New("invalid evidence URL")
	}
	if u.RawQuery != "" {
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return "", errors.New("invalid evidence URL")
		}
		for key := range query {
			lower := strings.ToLower(key)
			if !strings.HasPrefix(lower, "utm_") && !trackingParams[lower] {
				return "", errors.New("evidence URL query selects content")
			}
		}
		u.RawQuery = ""
	}
	if u.Path == "" {
		u.Path = "/"
	}
	clean := path.Clean(u.Path)
	if u.Path != clean && u.Path != clean+"/" {
		return "", errors.New("ambiguous evidence path")
	}
	if strings.HasSuffix(u.Hostname(), ".") {
		return "", errors.New("invalid evidence URL")
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment = "", ""
	return u.String(), nil
}

// maxStoryRedirects bounds the redirects one story read may follow.
const maxStoryRedirects = 2

// fetchStory reads a story page (ADR 0058). It follows at most two redirects,
// only to the story's own host and the hosts its source declares, each
// fetched under the same rules; Location is never followed anywhere else.
// After a redirect the page must carry the story's title, so a redirect to
// another article or an index page is refused.
func fetchStory(ctx context.Context, f directFetcher, rawURL, title string) (directDocument, error) {
	current, err := canonicalWebURL(rawURL)
	if err != nil {
		return directDocument{}, ErrLocation
	}
	start, err := url.Parse(current)
	if err != nil {
		return directDocument{}, ErrLocation
	}
	allowed := sources.StoryHosts(start.Hostname())
	for hop := 0; ; hop++ {
		doc, err := f.fetch(ctx, StoryProject, current)
		var redirect redirectError
		if !errors.As(err, &redirect) {
			if err == nil && hop > 0 && !carriesTitle(doc, title) {
				return directDocument{}, errResponse
			}
			return doc, err
		}
		next, ok := storyRedirect(current, redirect.location, allowed)
		if !ok || hop == maxStoryRedirects {
			return directDocument{}, err
		}
		current = next
	}
}

// storyRedirect resolves location against current and accepts it only on an
// allowed host, in canonical form.
func storyRedirect(current, location string, allowed []string) (string, bool) {
	base, err := url.Parse(current)
	if err != nil || location == "" {
		return "", false
	}
	next, err := base.Parse(location)
	if err != nil {
		return "", false
	}
	resolved, err := canonicalWebURL(next.String())
	if err != nil {
		return "", false
	}
	u, err := url.Parse(resolved)
	if err != nil || resolved == current {
		return "", false
	}
	for _, host := range allowed {
		if u.Hostname() == host {
			return resolved, true
		}
	}
	return "", false
}
