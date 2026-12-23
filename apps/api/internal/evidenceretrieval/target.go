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

// fetchStory reads a story page. Feed URLs can omit the trailing slash the
// site redirects to (OpenAI does). When the refused redirect points exactly
// at that slashed form of the same URL, it is read once under the same rules;
// no other redirect is followed.
func fetchStory(ctx context.Context, f directFetcher, rawURL string) (directDocument, error) {
	doc, err := f.fetch(ctx, StoryProject, rawURL)
	var redirect redirectError
	if !errors.As(err, &redirect) {
		return doc, err
	}
	slashed, ok := slashRedirect(rawURL, redirect.location)
	if !ok {
		return doc, err
	}
	return f.fetch(ctx, StoryProject, slashed)
}

// slashRedirect returns the canonical slashed URL when location, resolved
// against the canonical request, is exactly the request with "/" appended.
func slashRedirect(raw, location string) (string, bool) {
	requested, err := canonicalWebURL(raw)
	if err != nil || location == "" {
		return "", false
	}
	base, err := url.Parse(requested)
	if err != nil || strings.HasSuffix(base.Path, "/") {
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
	want := *base
	want.Path += "/"
	if resolved != want.String() {
		return "", false
	}
	return resolved, true
}
