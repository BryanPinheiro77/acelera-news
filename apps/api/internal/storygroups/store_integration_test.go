package storygroups

import (
	"context"
	"crypto/rand"
	"os"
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
		feed[1][0].SourceName != "Synthetic outlet B" || feed[1][0].URL != "https://fixture.invalid/2" || feed[3] != nil {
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
