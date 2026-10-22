package pipeline

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
)

func TestClaimSkipsExhaustedAttempts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	cfg := DefaultConfig()
	_, err := pool.Exec(ctx, `INSERT INTO news (source_id, url, title, attempts) VALUES
		('demo', 'demo://fresh', 'новая', 0),
		('demo', 'demo://retry', 'повтор', $1 - 1),
		('demo', 'demo://exhausted', 'исчерпана', $1)`, cfg.MaxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg, pool, nil, nil, slog.New(slog.DiscardHandler))

	items, err := p.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range items {
		titles = append(titles, it.Title)
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"новая", "повтор"}) {
		t.Errorf("claimed %v", titles)
	}
}

// Без профилей пачка возвращается в очередь, попытки не сгорают.
func TestRunOnceWithoutProfilesReleasesBatch(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `INSERT INTO news (source_id, url, title) VALUES ('demo', 'demo://1', 'новость')`); err != nil {
		t.Fatal(err)
	}
	p := New(DefaultConfig(), pool, nil, nil, slog.New(slog.DiscardHandler))

	st, err := p.RunOnce(ctx)
	if err == nil || st.Taken != 1 {
		t.Fatalf("RunOnce = %+v, %v; want error", st, err)
	}
	var (
		attempts int
		claimed  bool
		status   string
	)
	err = pool.QueryRow(ctx, `SELECT attempts, claimed_at IS NOT NULL, status FROM news`).Scan(&attempts, &claimed, &status)
	if err != nil || attempts != 0 || claimed || status != "new" {
		t.Errorf("news after release: attempts=%d claimed=%v status=%s err=%v", attempts, claimed, status, err)
	}
}

// Rescore заменяет ленту только сюжетов из окна, остальная лента не трогается.
func TestRescoreKeepsOtherStories(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	vec := "[" + strings.TrimSuffix(strings.Repeat("0.1,", 768), ",") + "]"
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash, embedding)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h', '`+vec+`');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (1, 'свежий'), (2, 'старый');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status) OVERRIDING SYSTEM VALUE VALUES
			(1, 'demo', 'demo://1', 'свежая', now() - interval '1 hour', 1, 'matched'),
			(2, 'demo', 'demo://2', 'старая', now() - interval '30 days', 2, 'matched');
		INSERT INTO news_enrichment (news_id, embedding) VALUES (1, '`+vec+`'), (2, '`+vec+`');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES
			('C1', 'cfo', 1, 1, 999, '{}'), ('C1', 'cfo', 2, 2, 999, '{}');`)
	if err != nil {
		t.Fatal(err)
	}
	p := New(DefaultConfig(), pool, nil, nil, slog.New(slog.DiscardHandler))
	if _, err := p.Rescore(ctx, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	var stale, old int
	err = pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM feed_items WHERE story_id = 1 AND score = 999),
		(SELECT count(*) FROM feed_items WHERE story_id = 2 AND score = 999)`).Scan(&stale, &old)
	if err != nil || stale != 0 || old != 1 {
		t.Errorf("rescored story kept stale row: %d, story outside window rows: %d, err %v", stale, old, err)
	}
}

// Ошибка обработки снимает захват; новость, исчерпавшая попытки, получает статус failed.
func TestFailMarksExhausted(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	cfg := DefaultConfig()
	_, err := pool.Exec(ctx, `INSERT INTO news (id, source_id, url, title, attempts, claimed_at) OVERRIDING SYSTEM VALUE VALUES
		(1, 'demo', 'demo://1', 'ещё есть попытки', 1, now()), (2, 'demo', 'demo://2', 'последняя', $1, now())`, cfg.MaxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg, pool, nil, nil, slog.New(slog.DiscardHandler))
	p.fail(ctx, 1, errors.New("boom"))
	p.fail(ctx, 2, errors.New("boom"))

	rows, err := pool.Query(ctx, `SELECT status || ':' || (claimed_at IS NULL) || ':' || last_error FROM news ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(got, []string{"new:true:boom", "failed:true:boom"}) {
		t.Errorf("news after fail = %v, err %v", got, err)
	}
}
