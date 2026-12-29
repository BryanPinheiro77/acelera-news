package storygroups

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated story group tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	quoted := pgx.Identifier{"storygroups_" + rand.Text()}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(c, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = quoted
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('fixture-a','Synthetic outlet A','https://fixture.invalid/a','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary'),
		('fixture-b','Synthetic outlet B','https://fixture.invalid/b','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary'),
		('fixture-c','Synthetic outlet C','https://fixture.invalid/c','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary')`)
	if err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

// All stories are fictional, in Portuguese so no translation is needed.
func seed(t *testing.T, pool *pgxpool.Pool, ctx context.Context, id int64, source string, collected time.Time, title, summary string) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO articles(id,source_id,source_entry_id,original_url,title,summary,display_summary,author,original_language,
		collected_at,last_seen_at,content_hash,publication_status,evidence_status) OVERRIDING SYSTEM VALUE
		VALUES($1::bigint,$2,$1::bigint::text,'https://fixture.invalid/'||$1::bigint::text,$3,$4,$4,'','pt-BR',$5,$5,decode(repeat('01',32),'hex'),'published','passed')`,
		id, source, title, summary, collected)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
		VALUES($1,1,decode(repeat('01',32),'hex'),'news',ARRAY['security'])`, id)
	if err != nil {
		t.Fatal(err)
	}
}

func feedIDs(t *testing.T, ctx context.Context, store articles.Store) map[int64][]articles.AlsoIn {
	t.Helper()
	items, err := store.Discover(ctx, 50, articles.Position{}, articles.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64][]articles.AlsoIn{}
	for _, item := range items {
		out[item.ID] = item.AlsoIn
	}
	return out
}

func TestRunGroupsReportsAndTheFeedShowsOneCard(t *testing.T) {
	pool, ctx := isolated(t)
	now := time.Now().UTC()
	seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Operadora fictícia Trenzal divulga vazamento de dados de clientes",
		"A Trenzal informou que dados de clientes vazaram em um fornecedor.")
	seed(t, pool, ctx, 2, "fixture-b", now.Add(-3*time.Hour), "Trenzal, operadora fictícia, confirma vazamento de dados de clientes",
		"Dados de clientes da Trenzal foram expostos por um fornecedor, disse a empresa.")
	seed(t, pool, ctx, 3, "fixture-a", now.Add(-2*time.Hour), "Trenzal divulga vazamento de dados de clientes em fornecedor",
		"A mesma fonte publicou outra nota sobre o vazamento da Trenzal.")
	seed(t, pool, ctx, 4, "fixture-c", now.Add(-time.Hour), "Linguagem fictícia Quarzo lança versão 3 com novo compilador",
		"A versão 3 da Quarzo traz um compilador reescrito.")
	seed(t, pool, ctx, 5, "fixture-c", now.Add(-4*24*time.Hour), "Trenzal divulga vazamento de dados de clientes",
		"Uma nota antiga sobre a Trenzal.")

	result, err := Run(ctx, pool, now)
	if err != nil {
		t.Fatal(err)
	}
	// 2 joins 1. 3 repeats 1's own source and 2 is grouped already, so 3
	// stays; 4 is another event; 5 is too old to join.
	if result.Compared != 5 || result.Grouped != 1 {
		t.Fatalf("%+v", result)
	}
	store := articles.Store{Pool: pool}
	feed := feedIDs(t, ctx, store)
	if _, hidden := feed[2]; hidden || len(feed) != 4 || len(feed[1]) != 1 || feed[1][0].ID != 2 ||
		feed[1][0].SourceName != "Synthetic outlet B" || feed[3] != nil {
		t.Fatalf("%+v", feed)
	}
	// A second pass adds nothing and keeps the group.
	if again, err := Run(ctx, pool, now); err != nil || again.Grouped != 0 {
		t.Fatalf("%+v %v", again, err)
	}
	// The grouped report stays readable by link and points to its group.
	reading, err := store.ReadPublished(ctx, 2)
	if err != nil || len(reading.AlsoIn) != 1 || reading.AlsoIn[0].ID != 1 {
		t.Fatalf("%+v %v", reading.AlsoIn, err)
	}
	primary, err := store.ReadPublished(ctx, 1)
	if err != nil || len(primary.AlsoIn) != 1 || primary.AlsoIn[0].ID != 2 {
		t.Fatalf("%+v %v", primary.AlsoIn, err)
	}
	// Withdrawing the primary brings the grouped report back to the feed.
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	feed = feedIDs(t, ctx, store)
	if _, shown := feed[2]; !shown || feed[2] != nil {
		t.Fatalf("%+v", feed)
	}
	if reading, err := store.ReadPublished(ctx, 2); err != nil || reading.AlsoIn != nil {
		t.Fatalf("%+v %v", reading.AlsoIn, err)
	}
}

// A link counts only while both stories keep the content they were compared
// with; a changed story returns to the feed on its own.
func TestChangedContentEndsTheGroup(t *testing.T) {
	for name, changed := range map[string]int64{"duplicate": 2, "primary": 1} {
		t.Run(name, func(t *testing.T) {
			pool, ctx := isolated(t)
			now := time.Now().UTC()
			seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Operadora fictícia Trenzal divulga vazamento de dados de clientes",
				"A Trenzal informou que dados de clientes vazaram em um fornecedor.")
			seed(t, pool, ctx, 2, "fixture-b", now.Add(-3*time.Hour), "Trenzal, operadora fictícia, confirma vazamento de dados de clientes",
				"Dados de clientes da Trenzal foram expostos por um fornecedor, disse a empresa.")
			if result, err := Run(ctx, pool, now); err != nil || result.Grouped != 1 {
				t.Fatalf("%+v %v", result, err)
			}
			// The source rewrites the story into another event; verification
			// publishes the new version again.
			if _, err := pool.Exec(ctx, `UPDATE articles SET title='Trenzal anuncia nova rota fictícia', content_hash=decode(repeat('02',32),'hex') WHERE id=$1`, changed); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published', evidence_status='passed', withheld_reason='', display_summary=summary WHERE id=$1`, changed); err != nil {
				t.Fatal(err)
			}
			store := articles.Store{Pool: pool}
			feed := feedIDs(t, ctx, store)
			if len(feed) != 2 || feed[1] != nil || feed[2] != nil {
				t.Fatalf("both stories stand alone: %+v", feed)
			}
			for _, id := range []int64{1, 2} {
				if reading, err := store.ReadPublished(ctx, id); err != nil || reading.AlsoIn != nil {
					t.Fatalf("%d: %+v %v", id, reading.AlsoIn, err)
				}
			}
			// The stale link is kept, so the story never joins another group.
			if again, err := Run(ctx, pool, now); err != nil || again.Grouped != 0 {
				t.Fatalf("%+v %v", again, err)
			}
		})
	}
}

// Content that changes between reading and storing is never linked.
func TestRunSkipsStoriesThatChangedSinceRead(t *testing.T) {
	pool, ctx := isolated(t)
	now := time.Now().UTC()
	seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Operadora fictícia Trenzal divulga vazamento de dados de clientes",
		"A Trenzal informou que dados de clientes vazaram em um fornecedor.")
	seed(t, pool, ctx, 2, "fixture-b", now.Add(-3*time.Hour), "Trenzal, operadora fictícia, confirma vazamento de dados de clientes",
		"Dados de clientes da Trenzal foram expostos por um fornecedor, disse a empresa.")
	stories, snapshots, err := load(ctx, pool, now)
	if err != nil {
		t.Fatal(err)
	}
	links, _, err := Group(ctx, stories)
	if err != nil || len(links) != 1 {
		t.Fatalf("%+v %v", links, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET content_hash=decode(repeat('02',32),'hex') WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if grouped, err := insert(ctx, pool, links, snapshots); err != nil || grouped != 0 {
		t.Fatalf("%d %v", grouped, err)
	}
}

// Every grouped report adds a bounded entry to its card, whatever its URL or
// source name.
func TestAlsoInEntriesStayBounded(t *testing.T) {
	pool, ctx := isolated(t)
	now := time.Now().UTC()
	long := strings.Repeat("Fonte com nome muito longo ", 40)
	if _, err := pool.Exec(ctx, `UPDATE sources SET name=$1 WHERE id='fixture-b'`, long); err != nil {
		t.Fatal(err)
	}
	seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Operadora fictícia Trenzal divulga vazamento de dados de clientes",
		"A Trenzal informou que dados de clientes vazaram em um fornecedor.")
	seed(t, pool, ctx, 2, "fixture-b", now.Add(-3*time.Hour), "Trenzal, operadora fictícia, confirma vazamento de dados de clientes",
		"Dados de clientes da Trenzal foram expostos por um fornecedor, disse a empresa.")
	if _, err := pool.Exec(ctx, `UPDATE articles SET original_url='https://fixture.invalid/'||repeat('x',4000) WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published', evidence_status='passed', withheld_reason='', display_summary=summary WHERE id=2;
		UPDATE article_discovery SET content_version=2 WHERE article_id=2`); err != nil {
		t.Fatal(err)
	}
	if result, err := Run(ctx, pool, now); err != nil || result.Grouped != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	entry := feedIDs(t, ctx, articles.Store{Pool: pool})[1]
	encoded, err := json.Marshal(entry)
	if err != nil || len(entry) != 1 || len([]rune(entry[0].SourceName)) != 80 || len(encoded) > 200 {
		t.Fatalf("%d bytes: %s %v", len(encoded), encoded, err)
	}
}

// An official announcement leads its group (issue #222), whether it arrives
// after the outlets or was grouped under one before this rule existed.
func TestOfficialAnnouncementLeadsTheGroup(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existing], func(t *testing.T) {
			pool, ctx := isolated(t)
			if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
				('openai','OpenAI','https://fixture.invalid/openai','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary')`); err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Modelo fictício Zentro 7 da OpenAI corrige software sem código-fonte",
				"A OpenAI apresentou o Zentro 7 para segurança de software.")
			seed(t, pool, ctx, 2, "openai", now.Add(-3*time.Hour), "Apresentando o Zentro 7 para segurança de software",
				"A OpenAI apresenta o Zentro 7, que corrige software sem o código-fonte.")
			seed(t, pool, ctx, 3, "fixture-b", now.Add(-2*time.Hour), "OpenAI lança Zentro 7 para corrigir software sem código-fonte",
				"O Zentro 7 da OpenAI corrige falhas de software.")
			if existing {
				// Grouped by the earlier rule: the first collected story leads.
				if _, err := pool.Exec(ctx, `INSERT INTO story_duplicates(article_id,primary_id,similarity,article_version,article_hash,primary_version,primary_hash)
					SELECT d.id,1,0.5,d.content_version,d.content_hash,p.content_version,p.content_hash FROM articles d, articles p WHERE d.id IN (2,3) AND p.id=1`); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Run(ctx, pool, now)
			// New: both reports join the official story directly. Existing:
			// the official story takes over the outlet's group.
			if err != nil || result.Promoted != map[bool]int{false: 0, true: 1}[existing] || result.Grouped != map[bool]int{false: 2, true: 0}[existing] {
				t.Fatalf("%+v %v", result, err)
			}
			store := articles.Store{Pool: pool}
			feed := feedIDs(t, ctx, store)
			if _, shown := feed[2]; !shown || len(feed) != 1 || len(feed[2]) != 2 || feed[2][0].ID != 1 || feed[2][1].ID != 3 {
				t.Fatalf("the official card leads: %+v", feed)
			}
			if reading, err := store.ReadPublished(ctx, 1); err != nil || len(reading.AlsoIn) != 2 || reading.AlsoIn[0].ID != 2 {
				t.Fatalf("%+v %v", reading.AlsoIn, err)
			}
			if again, err := Run(ctx, pool, now); err != nil || again.Promoted != 0 || again.Grouped != 0 {
				t.Fatalf("stable: %+v %v", again, err)
			}
		})
	}
}

// A promotion whose official story changed since it was read changes nothing.
func TestPromotionSkipsChangedStories(t *testing.T) {
	pool, ctx := isolated(t)
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('openai','OpenAI','https://fixture.invalid/openai','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	seed(t, pool, ctx, 1, "fixture-a", now.Add(-5*time.Hour), "Modelo fictício Zentro 7 da OpenAI corrige software sem código-fonte",
		"A OpenAI apresentou o Zentro 7 para segurança de software.")
	seed(t, pool, ctx, 2, "openai", now.Add(-3*time.Hour), "Apresentando o Zentro 7 para segurança de software",
		"A OpenAI apresenta o Zentro 7, que corrige software sem o código-fonte.")
	seed(t, pool, ctx, 3, "fixture-b", now.Add(-4*time.Hour), "OpenAI lança Zentro 7 para corrigir software sem código-fonte",
		"O Zentro 7 da OpenAI corrige falhas de software.")
	if _, err := pool.Exec(ctx, `INSERT INTO story_duplicates(article_id,primary_id,similarity,article_version,article_hash,primary_version,primary_hash)
		SELECT 3,1,0.5,d.content_version,d.content_hash,p.content_version,p.content_hash FROM articles d, articles p WHERE d.id=3 AND p.id=1`); err != nil {
		t.Fatal(err)
	}
	stories, snapshots, err := load(ctx, pool, now)
	if err != nil {
		t.Fatal(err)
	}
	_, promotions, err := Group(ctx, stories)
	if err != nil || len(promotions) != 1 {
		t.Fatalf("%+v %v", promotions, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET content_hash=decode(repeat('02',32),'hex') WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	var rows int
	if done, err := promote(ctx, pool, promotions[0], snapshots); err != nil || done {
		t.Fatalf("%v %v", done, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM story_duplicates WHERE primary_id=1`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("%d %v", rows, err)
	}
}

// An official announcement published late, though collected before the
// outlet that leads the group, still takes the group over; a report left
// out by an interrupted pass joins it on the next one (issue #222).
func TestOfficialPrimaryConvergesWhateverTheOrder(t *testing.T) {
	pool, ctx := isolated(t)
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('openai','OpenAI','https://fixture.invalid/openai','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	title, summary := "Modelo fictício Zentro 7 da OpenAI corrige software sem código-fonte", "A OpenAI apresentou o Zentro 7 para segurança de software."
	seed(t, pool, ctx, 1, "fixture-a", now.Add(-4*time.Hour), title, summary)
	seed(t, pool, ctx, 2, "fixture-b", now.Add(-3*time.Hour), title, summary)
	seed(t, pool, ctx, 3, "openai", now.Add(-5*time.Hour), title, summary)
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withheld', withheld_reason='synthetic' WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	if result, err := Run(ctx, pool, now); err != nil || result.Grouped != 1 {
		t.Fatalf("outlets first: %+v %v", result, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published', withheld_reason='' WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	if result, err := Run(ctx, pool, now); err != nil || result.Promoted != 1 {
		t.Fatalf("late official: %+v %v", result, err)
	}
	store := articles.Store{Pool: pool}
	if feed := feedIDs(t, ctx, store); len(feed) != 1 || len(feed[3]) != 2 {
		t.Fatalf("%+v", feed)
	}
	// Simulate a pass interrupted after the promotion: one report's link is
	// missing; the next pass restores it under the official story.
	if _, err := pool.Exec(ctx, `DELETE FROM story_duplicates WHERE article_id=2`); err != nil {
		t.Fatal(err)
	}
	if result, err := Run(ctx, pool, now); err != nil || result.Grouped != 1 || result.Promoted != 0 {
		t.Fatalf("recovery: %+v %v", result, err)
	}
	if feed := feedIDs(t, ctx, store); len(feed) != 1 || len(feed[3]) != 2 {
		t.Fatalf("%+v", feed)
	}
}
