package sources

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// Source is an explicitly admitted publisher, not an arbitrary user-supplied URL.
type Source struct {
	ID                    string
	PermissionURL         string
	Name                  string
	FeedURL               string
	WebsiteURL            string
	Language              string
	ArticleHosts          []string
	MinCollectionInterval time.Duration
}

// AdmittedIDs lists the sources Find admits, for queries that must stay
// within the registry. Keep it in sync with Find.
func AdmittedIDs() []string { return []string{"infoq"} }

func Find(id string) (Source, error) {
	if id != "infoq" {
		return Source{}, errors.New("source is not admitted")
	}
	return Source{
		ID: "infoq", PermissionURL: "https://www.infoq.com/guidelines/", Name: "InfoQ", FeedURL: "https://feed.infoq.com/",
		WebsiteURL: "https://www.infoq.com/", Language: "en",
		ArticleHosts: []string{"www.infoq.com", "infoq.com"},
	}, nil
}

func (s Source) ArticleURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Hostname() == "" {
		return "", errors.New("article URL is not an admitted HTTPS address")
	}
	for _, host := range s.ArticleHosts {
		if strings.EqualFold(u.Hostname(), host) {
			u.Host = strings.ToLower(u.Host)
			u.Fragment = ""
			return u.String(), nil
		}
	}
	return "", errors.New("article host is not admitted")
}
