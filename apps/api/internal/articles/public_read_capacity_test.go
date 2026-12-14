//go:build readcapacity

package articles_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// TestLocalReadCapacityProbe characterizes the cap against synthetic SQL and
// loopback HTTP. It logs observations rather than asserting timings.
func TestLocalReadCapacityProbe(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	source, _ := sources.Find("infoq")
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,
 collected_at,last_seen_at,content_hash,publication_status,evidence_status,withheld_reason)
 SELECT 'infoq','probe-'||g,'https://www.infoq.com/news/probe-'||g,'Synthetic capacity test '||g,repeat('Synthetic summary. ',31),'','en',
 now(),now(),decode(repeat('01',32),'hex'),'published','passed','' FROM generate_series(1,2000) g;
 INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
 SELECT id,content_version,content_hash,'news',ARRAY['development'] FROM articles;
 ANALYZE;`); err != nil {
		t.Fatal(err)
	}
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions}
	const base = "/v1/articles?area=news&topic=development&language=pt-BR&limit=20"
	for _, cap := range []int{0, 2, 4, 6} {
		srv := httptest.NewServer(httpapi.NewLocalizedHandler(pool.Ping, store.ListPublished, reader.Read, store.Discover, store.LocalizedFeed, cap))
		client := srv.Client()
		client.Timeout = 5 * time.Second
		client.Transport.(*http.Transport).MaxIdleConnsPerHost = 20
		request := func(target string) (string, time.Duration, int, error) {
			start := time.Now()
			r, err := client.Get(srv.URL + target)
			if err != nil {
				return "", 0, 0, err
			}
			defer r.Body.Close()
			var page struct {
				Next  string `json:"next_cursor"`
				Items []struct{ ID int64 }
			}
			if err := json.NewDecoder(r.Body).Decode(&page); err != nil {
				return "", 0, r.StatusCode, err
			}
			if r.StatusCode == 200 && (len(page.Items) != 20 || page.Next == "") {
				return "", 0, 200, fmt.Errorf("invalid fixture page: %d", len(page.Items))
			}
			return page.Next, time.Since(start), r.StatusCode, nil
		}
		for range 16 {
			if _, _, status, err := request(base); err != nil || status != 200 {
				t.Fatal(status, err)
			}
		}
		for _, scenario := range []struct {
			name    string
			readers int
			chained bool
		}{{"pagination_and_refresh", 4, true}, {"simultaneous_page_burst", 12, false}} {
			var timings []time.Duration
			var accepted, ref, other int
			waits := pool.Stat().EmptyAcquireCount()
			for range 20 {
				var wg sync.WaitGroup
				type sample struct {
					dur  time.Duration
					code int
					err  error
				}
				samples := make(chan sample, scenario.readers*6)
				start := make(chan struct{})
				for range scenario.readers {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-start
						windows, pages := 1, 1
						if scenario.chained {
							windows, pages = 2, 3
						}
						for range windows {
							cursor := ""
							for range pages {
								target := base
								if cursor != "" {
									target += "&cursor=" + url.QueryEscape(cursor)
								}
								next, dur, code, err := request(target)
								samples <- sample{dur, code, err}
								if code != 200 || err != nil {
									break
								}
								cursor = next
							}
						}
					}()
				}
				close(start)
				wg.Wait()
				close(samples)
				for s := range samples {
					if s.err != nil {
						t.Fatal(s.err)
					}
					switch s.code {
					case 200:
						accepted++
						timings = append(timings, s.dur)
					case 503:
						ref++
					default:
						other++
					}
				}
			}
			if len(timings) == 0 || other != 0 {
				t.Fatalf("cap=%d scenario=%s returned no pages or unexpected status codes: 200=%d other=%d", cap, scenario.name, accepted, other)
			}
			sort.Slice(timings, func(i, j int) bool { return timings[i] < timings[j] })
			p95 := timings[(len(timings)*95+99)/100-1]
			t.Logf("pool=%d cap=%d scenario=%s 200=%d 503=%d other=%d accepted_p95=%s pool_waits=%d", pool.Config().MaxConns, cap, scenario.name, accepted, ref, other, p95, pool.Stat().EmptyAcquireCount()-waits)
		}
		srv.Close()
	}
}
