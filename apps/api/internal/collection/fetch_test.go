package collection

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// All fixture headlines below are synthetic and are never used by the real feed.
const rssFixture = `<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel><item><guid>synthetic-1</guid><title>Synthetic fixture &amp; metadata</title><link>https://www.infoq.com/news/synthetic-fixture/#section</link><description><![CDATA[<p>Synthetic <b>excerpt</b>.</p><script>untrusted()</script><img src="https://invalid.test/image"/>]]></description><dc:creator>Synthetic Author</dc:creator><pubDate>Tue, 08 Dec 2026 10:00:00 +0000</pubDate></item></channel></rss>`

func TestParseRSSNormalizesOnlyDiscoveryMetadata(t *testing.T) {
	source, _ := sources.Find("infoq")
	batch, err := Parse([]byte(rssFixture), source, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if err != nil || len(batch.Items) != 1 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
	item := batch.Items[0]
	if item.Title != "Synthetic fixture & metadata" || item.Author != "Synthetic Author" || strings.ContainsAny(item.Summary, "<>") || strings.Contains(item.Summary, "untrusted") {
		t.Fatalf("unexpected normalized item: %+v", item)
	}
	if item.Published == nil || item.Language != "en" || strings.Contains(item.URL, "#") {
		t.Fatalf("missing provenance: %+v", item)
	}
}

func TestParseAtomAndMissingDates(t *testing.T) {
	source, _ := sources.Find("infoq")
	body := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><id>synthetic-atom</id><title>Synthetic Atom fixture</title><link rel="self" href="https://invalid.test/"/><link rel="alternate" href="https://www.infoq.com/news/synthetic-atom/"/><summary>Synthetic excerpt.</summary><author><name>Synthetic Author</name></author></entry></feed>`
	batch, err := Parse([]byte(body), source, time.Now())
	if err != nil || len(batch.Items) != 1 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
	if batch.Items[0].Published != nil || batch.Items[0].Updated != nil {
		t.Fatal("missing dates were fabricated")
	}
}

func TestInvalidItemsAreExcludedAndDuplicatesCounted(t *testing.T) {
	source, _ := sources.Find("infoq")
	body := `<rss><channel>` +
		`<item><guid>one</guid><title>Synthetic fixture</title><link>https://www.infoq.com/news/synthetic/</link></item>` +
		`<item><guid>two</guid><title>Synthetic duplicate</title><link>https://www.infoq.com/news/synthetic/#fragment</link></item>` +
		`<item><title>Synthetic wrong domain</title><link>https://invalid.test/</link></item>` +
		`<item><title>Synthetic malformed date</title><link>https://www.infoq.com/news/bad-date/</link><pubDate>not a date</pubDate></item>` +
		`<item><title>Synthetic future date</title><link>https://www.infoq.com/news/future/</link><pubDate>Thu, 09 Dec 2099 10:00:00 +0000</pubDate></item>` +
		`</channel></rss>`
	batch, err := Parse([]byte(body), source, time.Now())
	if err != nil || len(batch.Items) != 1 || batch.Rejected != 3 || batch.Duplicates != 1 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
}

func TestMalformedUnsupportedAndOversizedFeeds(t *testing.T) {
	source, _ := sources.Find("infoq")
	for _, body := range []string{`<rss>`, `<html><body>Synthetic HTML error</body></html>`, `<feed xmlns="wrong"/>`, strings.Repeat("x", maxFeedBytes+1)} {
		if _, err := Parse([]byte(body), source, time.Now()); err == nil {
			t.Fatal("invalid feed accepted")
		}
	}
}

func TestFetchBoundsRedirectsAndHTTPFailures(t *testing.T) {
	for _, test := range []struct {
		name     string
		status   int
		redirect string
		body     string
		wantErr  bool
	}{
		{"valid", 200, "", rssFixture, false},
		{"unavailable", 503, "", "", true},
		{"wrong-origin", 302, "https://invalid.test/", "", true},
		{"downgrade", 302, "http://www.infoq.com/", "", true},
		{"oversized", 200, "", strings.Repeat("x", maxFeedBytes+1), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.redirect != "" {
					w.Header().Set("Location", test.redirect)
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			source, _ := sources.Find("infoq")
			source.FeedURL = server.URL
			_, err := (Fetcher{Client: server.Client()}).Fetch(context.Background(), source)
			if (err != nil) != test.wantErr {
				t.Fatalf("error=%v wantErr=%v", err, test.wantErr)
			}
		})
	}
}

func TestFetchHonorsCanceledContext(t *testing.T) {
	source, _ := sources.Find("infoq")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Fetcher{}).Fetch(ctx, source); err == nil {
		t.Fatal("canceled fetch succeeded")
	}
}

func TestDateOffsetsArePreservedRatherThanGuessed(t *testing.T) {
	parsed := parseDate("Tue, 08 Dec 2026 10:00:00 -0300")
	if parsed == nil || parsed.Hour() != 13 {
		t.Fatal("numeric timezone offset was lost")
	}
	if parseDate("Tue, 08 Dec 2026 10:00:00 XYZ") != nil {
		t.Fatal("unknown timezone was treated as UTC")
	}
	if parsed := parseDate("Tue, 08 Dec 2026 10:00:00 GMT"); parsed == nil || parsed.Hour() != 10 {
		t.Fatal("GMT date was rejected")
	}
}

func TestConditionalValidatorsDoNotFollowRedirects(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			if r.Header.Get("If-None-Match") != `"synthetic-existing"` {
				t.Error("configured feed did not receive its own validator")
			}
			http.Redirect(w, r, "/target", http.StatusFound)
			return
		}
		if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
			t.Error("redirect forwarded a conditional validator")
		}
		w.Header().Set("ETag", `"synthetic-other-resource"`)
		_, _ = w.Write([]byte(rssFixture))
	}))
	defer server.Close()
	source, _ := sources.Find("infoq")
	source.FeedURL = server.URL + "/redirect"
	fetcher := Fetcher{Client: server.Client()}
	result, err := fetcher.fetch(context.Background(), source, feedValidators{etag: `"synthetic-existing"`})
	if err != nil || len(result.Items) != 1 || result.validators != (feedValidators{}) {
		t.Fatal(result, err)
	}
}

func TestUnsolicitedNotModifiedIsNotACollectionSuccess(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))
	defer server.Close()
	source, _ := sources.Find("infoq")
	source.FeedURL = server.URL
	result, err := (Fetcher{Client: server.Client()}).fetch(context.Background(), source, feedValidators{})
	if err == nil || result.notModified || result.failure != "http_refused" {
		t.Fatal(result, err)
	}
}

func TestRetryDateAcceptsDelaysAndDatesWithoutOverflow(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		value string
		want  time.Time
	}{
		{"3600", now.Add(time.Hour)},
		{now.Add(2 * time.Hour).Format(http.TimeFormat), now.Add(2 * time.Hour)},
		{"999999999999999999999", time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)},
		{"-1", time.Time{}},
	} {
		if got := retryDate(test.value, now); !got.Equal(test.want) {
			t.Errorf("retryDate(%q)=%v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseAppliesSourceEditorialFilters(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	rss := `<rss version="2.0"><channel>
<item><guid>n1</guid><title>Notícia sintética</title><link>https://tecnoblog.net/noticias/sintetica/</link><description>Resumo.</description><category>Mercado</category></item>
<item><guid>a1</guid><title>Oferta sintética</title><link>https://tecnoblog.net/achados/oferta/</link><description>Oferta.</description></item>
<item><guid>p1</guid><title>Publi sintética</title><link>https://tecnoblog.net/noticias/publi/</link><description>Publi.</description><category>Publieditorial</category></item>
</channel></rss>`
	tecnoblog, _ := sources.Find("tecnoblog")
	batch, err := Parse([]byte(rss), tecnoblog, now)
	if err != nil || len(batch.Items) != 2 || batch.Filtered != 1 || batch.Rejected != 0 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
	if batch.Items[0].Language != "pt-BR" {
		t.Fatal("source language not applied")
	}
	atom := `<feed xmlns="http://www.w3.org/2005/Atom">
<entry><id>s1</id><title>Sponsored story</title><link href="https://thenewstack.io/sponsored-story/"/><summary>Paid.</summary><category term="sponsor-vendor"/></entry>
<entry><id>e1</id><title>Editorial story</title><link href="https://thenewstack.io/editorial-story/"/><summary>News.</summary><category term="AI"/></entry>
</feed>`
	newstack, _ := sources.Find("thenewstack")
	batch, err = Parse([]byte(atom), newstack, now)
	if err != nil || len(batch.Items) != 1 || batch.Filtered != 1 || batch.Items[0].Title != "Editorial story" {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
}

func TestParseDateAcceptsRFC822TwoDigitYears(t *testing.T) {
	got := parseDate("Wed, 02 Dec 26 12:00:00 +0000")
	if got == nil || !got.Equal(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)) {
		t.Fatal(got)
	}
}

func TestParseAppliesSourceSummaryLimitAndSponsoredBylines(t *testing.T) {
	long := strings.Repeat("palavra ", 200)
	rss := `<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel>
<item><guid>l1</guid><title>Kernel release</title><link>https://lwn.net/Articles/1/</link><description>` + long + `</description></item>
<item><guid>l2</guid><title>Paid post</title><link>https://lwn.net/Articles/2/</link><description>Paid.</description><dc:creator>Sponsored by Vendor</dc:creator></item>
</channel></rss>`
	lwn, _ := sources.Find("lwn")
	batch, err := Parse([]byte(rss), lwn, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	if err != nil || len(batch.Items) != 1 || batch.Filtered != 1 || len([]rune(batch.Items[0].Summary)) > 400 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
}

func TestParseStripsInfoQTrailingByline(t *testing.T) {
	rss := `<rss version="2.0"><channel><item><guid>b1</guid><title>Synthetic story</title><link>https://www.infoq.com/news/b1/</link><description>DuckLabs extends DuckDB across nodes. By Robert Krzaczyński</description></item></channel></rss>`
	infoq, _ := sources.Find("infoq")
	batch, err := Parse([]byte(rss), infoq, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	if err != nil || len(batch.Items) != 1 || batch.Items[0].Summary != "DuckLabs extends DuckDB across nodes." {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
}

func TestTrailingBylineKeepsOrdinaryText(t *testing.T) {
	for in, want := range map[string]string{
		"Feature X is Enabled By Default.":          "Feature X is Enabled By Default.",
		"The team shipped it. By Steef-Jan Wiggers": "The team shipped it.",
		"Release notes. By Ana":                     "Release notes.",
	} {
		if got := trailingByline.ReplaceAllString(in, ""); got != want {
			t.Fatalf("%q -> %q", in, got)
		}
	}
}

// Archive-sized official feeds keep only recent, dated items (ADR 0059).
func TestParseDropsItemsOlderThanTheSourceAge(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	rss := `<rss version="2.0"><channel>
<item><guid>new</guid><title>Recent announcement</title><link>https://openai.com/index/recent/</link><pubDate>Mon, 21 Dec 2026 12:00:00 GMT</pubDate></item>
<item><guid>old</guid><title>Archive post</title><link>https://openai.com/index/archive/</link><pubDate>Tue, 01 Dec 2026 12:00:00 GMT</pubDate></item>
<item><guid>undated</guid><title>Undated post</title><link>https://openai.com/index/undated/</link></item>
</channel></rss>`
	openai, err := sources.Find("openai")
	if err != nil {
		t.Fatal(err)
	}
	batch, err := Parse([]byte(rss), openai, now)
	if err != nil || len(batch.Items) != 1 || batch.Items[0].Title != "Recent announcement" || batch.Filtered != 2 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
	// Sources without an age bound keep undated and old items.
	tecnoblog, _ := sources.Find("tecnoblog")
	rss = `<rss version="2.0"><channel><item><guid>o</guid><title>Old</title><link>https://tecnoblog.net/noticias/old/</link><pubDate>Tue, 01 Dec 2020 12:00:00 GMT</pubDate></item></channel></rss>`
	if batch, err = Parse([]byte(rss), tecnoblog, now); err != nil || len(batch.Items) != 1 {
		t.Fatalf("batch=%+v err=%v", batch, err)
	}
}
