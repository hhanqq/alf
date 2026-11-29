package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

func TestSaveMatchesKeepsPriorityWithItsRepresentative(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO stories (id,title) OVERRIDING SYSTEM VALUE VALUES (1,'контроль');
		INSERT INTO news (id,source_id,url,title,story_id) OVERRIDING SYSTEM VALUE VALUES
			(1,'demo','demo://prio/1','представитель',1),(2,'demo','demo://prio/2','перепечатка',1);
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown,selected)
			VALUES ('C1','cfo',1,1,0.61,'{}',true);`)
	if err != nil {
		t.Fatal(err)
	}
	priority := float64(float32(0.61)) + 0.15
	match := mlapi.Match{CompanyID: "C1", UserRole: "cfo", Score: 0.61, Priority: &priority,
		PriorityVersion: "role-accent-v1", PriorityReasons: []string{"role_primary_factor:key_rate"}}
	known := map[string]bool{"C1": true}
	if _, err := saveMatches(ctx, pool, 1, 1, []mlapi.Match{match}, known); err != nil {
		t.Fatal(err)
	}
	priority = float64(float32(0.61))
	match.Priority = &priority
	match.PriorityReasons = nil
	if _, err := saveMatches(ctx, pool, 1, 1, []mlapi.Match{match}, known); err != nil {
		t.Fatal(err)
	}
	higherPriority := 0.99
	match.Priority = &higherPriority
	if _, err := saveMatches(ctx, pool, 2, 1, []mlapi.Match{match}, known); err != nil {
		t.Fatal(err)
	}
	var newsID int64
	var selected bool
	var breakdown []byte
	if err := pool.QueryRow(ctx, `SELECT news_id,selected,score_breakdown FROM feed_items`).Scan(&newsID, &selected, &breakdown); err != nil {
		t.Fatal(err)
	}
	var relevance mlapi.ToolRelevance
	if err := json.Unmarshal(breakdown, &relevance); err != nil {
		t.Fatal(err)
	}
	if newsID != 1 || !selected || relevance.Priority == nil || *relevance.Priority != priority ||
		relevance.PriorityVersion != "role-accent-v1" || !slices.Equal(relevance.PriorityReasons, match.PriorityReasons) {
		t.Fatalf("representative=%d selected=%v breakdown=%s", newsID, selected, breakdown)
	}
}

func TestClaimSkipsExhaustedAttempts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	cfg := DefaultConfig()
	_, err := pool.Exec(ctx, `INSERT INTO news (source_id, url, title, attempts) VALUES
		('rbc', 'https://test.invalid/fresh', 'новая', 0),
		('rbc', 'https://test.invalid/retry', 'повтор', $1 - 1),
		('rbc', 'https://test.invalid/exhausted', 'исчерпана', $1)`, cfg.MaxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg, pool, nil, slog.New(slog.DiscardHandler))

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
	if _, err := pool.Exec(ctx, `INSERT INTO news (source_id, url, title) VALUES ('rbc', 'https://test.invalid/1', 'новость')`); err != nil {
		t.Fatal(err)
	}
	p := New(DefaultConfig(), pool, nil, slog.New(slog.DiscardHandler))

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
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (1, 'свежий'), (2, 'старый');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status) OVERRIDING SYSTEM VALUE VALUES
			(1, 'rbc', 'https://test.invalid/1', 'свежая', now() - interval '1 hour', 1, 'matched'),
			(2, 'rbc', 'https://test.invalid/2', 'старая', now() - interval '30 days', 2, 'matched');
		INSERT INTO news_enrichment (news_id, factors, importance, key_facts, model, prompt_version) VALUES
			(1, '{key_rate}', 0.7, '["Решение ЦБ"]', 'm', 'rank-v5'), (2, '{key_rate}', 0.1, '[]', 'm', 'rank-v5');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES
			('C1', 'cfo', 1, 1, 999, '{}'), ('C1', 'cfo', 2, 2, 999, '{}');`)
	if err != nil {
		t.Fatal(err)
	}
	// ML возвращает новую строку ленты: старая строка свежего сюжета заменяется, разметку ML получает готовой.
	var got []mlapi.RankNews
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		got = append(got, req.News...)
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true), Matches: []mlapi.Match{{CompanyID: "C1", UserRole: "cfo", Score: 0.5}}})
		}
		return resp
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	if _, err := p.Rescore(ctx, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	var stale, fresh, old int
	err = pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM feed_items WHERE story_id = 1 AND score = 999),
		(SELECT count(*) FROM feed_items WHERE story_id = 1 AND score = 0.5),
		(SELECT count(*) FROM feed_items WHERE story_id = 2 AND score = 999)`).Scan(&stale, &fresh, &old)
	if err != nil || stale != 0 || fresh != 1 || old != 1 {
		t.Errorf("rescored story: stale rows %d, new rows %d; story outside window rows %d, err %v", stale, fresh, old, err)
	}
	if len(got) != 1 || got[0].ID != 1 || got[0].Enrichment == nil || !slices.Equal(got[0].Enrichment.Factors, []string{"key_rate"}) {
		t.Fatalf("rescore sent to ML %+v", got)
	}
	if e := got[0].Enrichment; e.Importance != 0.7 || !slices.Equal(e.KeyFacts, []string{"Решение ЦБ"}) {
		t.Errorf("rescore changed ML inputs: importance %.17g, key facts %v", e.Importance, e.KeyFacts)
	}
}

// Ошибка обработки снимает захват; новость, исчерпавшая попытки, получает статус failed.
func TestFailMarksExhausted(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	cfg := DefaultConfig()
	_, err := pool.Exec(ctx, `INSERT INTO news (id, source_id, url, title, attempts, claimed_at) OVERRIDING SYSTEM VALUE VALUES
		(1, 'rbc', 'https://test.invalid/1', 'ещё есть попытки', 1, now()), (2, 'rbc', 'https://test.invalid/2', 'последняя', $1, now())`, cfg.MaxAttempts)
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg, pool, nil, slog.New(slog.DiscardHandler))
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

func realTestEnrichment(relevant bool) mlapi.Enrichment {
	return mlapi.Enrichment{Relevant: relevant, Model: "m", PromptVersion: "rank-v5"}
}

// rankFunc — ML для тестов.
type rankFunc func(mlapi.RankRequest) mlapi.RankResponse

func (f rankFunc) Rank(_ context.Context, req mlapi.RankRequest) (mlapi.RankResponse, error) {
	return f(req), nil
}

// Ответ ML записывается как есть: статусы новостей, дубль — в сюжет исходной новости, лента — только для
// известных компаний и ролей с корректным скором.
func TestRunOnceStoresRankResults(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h');
		INSERT INTO news (id, source_id, url, title, published_at) OVERRIDING SYSTEM VALUE VALUES
			(1, 'rbc', 'https://test.invalid/1', 'ЦБ сохранил ставку', now() - interval '1 hour'),
			(2, 'rbc', 'https://test.invalid/2', 'Банк России оставил ставку 14%', now() - interval '2 hours'),
			(3, 'rbc', 'https://test.invalid/3', 'Футбол', now() - interval '3 hours'),
			(4, 'rbc', 'https://test.invalid/4', 'Далёкая новость', now() - interval '4 hours')`)
	if err != nil {
		t.Fatal(err)
	}
	var profiles []mlapi.RankProfile
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		profiles = req.Profiles
		results := map[int64]mlapi.RankResult{
			1: {NewsID: 1, Status: mlapi.RankRanked, Enrichment: mlapi.Enrichment{Relevant: true, Factors: []string{"key_rate"}, Model: "m", PromptVersion: "rank-v5"},
				Matches: []mlapi.Match{
					{CompanyID: "C1", UserRole: "cfo", Score: 0.6},
					{CompanyID: "C9", UserRole: "cfo", Score: 0.9},    // компании нет
					{CompanyID: "C1", UserRole: "intern", Score: 0.9}, // роли нет
					{CompanyID: "C1", UserRole: "ceo", Score: 7},      // скор вне 0..1
					{CompanyID: "C1", UserRole: "hr_director", Score: 0.9, // нет связи с компанией
						Breakdown: mlapi.ToolRelevance{Link: mlapi.LinkNone}},
				}},
			2: {NewsID: 2, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true), DuplicateOf: 1, Matches: []mlapi.Match{{CompanyID: "C1", UserRole: "cfo", Score: 0.7}}},
			3: {NewsID: 3, Status: mlapi.RankIrrelevant, Enrichment: realTestEnrichment(false)},
			4: {NewsID: 4, Status: mlapi.RankIrrelevant, Enrichment: realTestEnrichment(false)},
		}
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, results[n.ID])
		}
		return resp
	})
	// Пачки по одной новости, свежие первыми: дубль 2 приходит после исходной новости 1.
	cfg := DefaultConfig()
	cfg.BatchSize = 1
	p := New(cfg, pool, ml, slog.New(slog.DiscardHandler))
	for range 4 {
		if _, err := p.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(profiles) != 1 || profiles[0].CompanyID != "C1" || profiles[0].Hash != "h" {
		t.Errorf("profiles sent to ML = %+v", profiles)
	}

	rows, err := pool.Query(ctx, `SELECT n.id::text || ':' || n.status || ':' || coalesce(e.model, '-') || ':' ||
			coalesce((SELECT string_agg(s.id::text, ',') FROM news s WHERE s.story_id = n.story_id AND s.id <> n.id), '-')
		FROM news n LEFT JOIN news_enrichment e ON e.news_id = n.id ORDER BY n.id`)
	if err != nil {
		t.Fatal(err)
	}
	gotNews, err := pgx.CollectRows(rows, pgx.RowTo[string])
	want := []string{"1:matched:m:2", "2:matched:m:1", "3:skipped:m:-", "4:skipped:m:-"}
	if err != nil || !slices.Equal(gotNews, want) {
		t.Errorf("news = %v, want %v (err %v)", gotNews, want, err)
	}

	rows, err = pool.Query(ctx, `SELECT company_id || ':' || user_role || ':' || score::text FROM feed_items ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	feed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(feed, []string{"C1:cfo:0.7"}) {
		t.Errorf("feed = %v (one story, best score of its news), err %v", feed, err)
	}
}

// duplicate_of принимается, только если исходная новость в ленте и в окне сюжета: иначе это ошибка ML
// (например, индекс ML пережил пересоздание БД) и новость открывает свой сюжет.
func TestDuplicateOfValidation(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (10, 'старый'), (12, 'свежий');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status) OVERRIDING SYSTEM VALUE VALUES
			(10, 'rbc', 'https://test.invalid/10', 'давняя', now() - interval '10 days', 10, 'matched'),
			(11, 'rbc', 'https://test.invalid/11', 'спорт', now() - interval '2 hours', NULL, 'skipped'),
			(12, 'rbc', 'https://test.invalid/12', 'исходная', now() - interval '3 hours', 12, 'matched'),
			(1, 'rbc', 'https://test.invalid/1', 'к давней', now() - interval '1 hour', NULL, 'new'),
			(2, 'rbc', 'https://test.invalid/2', 'к спорту', now() - interval '1 hour', NULL, 'new'),
			(3, 'rbc', 'https://test.invalid/3', 'к исходной', now() - interval '1 hour', NULL, 'new')`)
	if err != nil {
		t.Fatal(err)
	}
	dup := map[int64]int64{1: 10, 2: 11, 3: 12}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true), DuplicateOf: dup[n.ID]})
		}
		return resp
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	if _, err := p.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT id::text || ':' || (story_id IN (10, 11, 12))::text ||
		CASE WHEN story_id = 12 THEN ':12' ELSE '' END FROM news WHERE id IN (1, 2, 3) ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if want := []string{"1:false", "2:false", "3:true:12"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("stories = %v, want %v (err %v)", got, want, err)
	}
}

// Новая разметка проходит запись в БД и загрузку в ML при пересчёте без потери NULL/пустого списка.
func TestEnrichmentMarketsRoundtrip(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (10, 'сюжет');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status) OVERRIDING SYSTEM VALUE VALUES
			(1, 'rbc', 'https://test.invalid/markets1', 'рынок', now(), 10, 'matched'),
			(2, 'rbc', 'https://test.invalid/markets2', 'старый формат', now(), 10, 'matched'),
			(3, 'rbc', 'https://test.invalid/markets3', 'без рынка', now(), 10, 'matched')`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64]mlapi.Enrichment{
		1: {Markets: []string{"fuel"}, Impact: "Рост стоимости сырья", Model: "rank-v5", PromptVersion: "rank-v5"},
		2: {Markets: nil, Model: "legacy", PromptVersion: "rank-v5"},
		3: {Markets: []string{}, Model: "rank-v5", PromptVersion: "rank-v5"},
	}
	got := map[int64]*mlapi.Enrichment{}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			got[n.ID] = n.Enrichment
			resp.Results = append(resp.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true)})
		}
		return resp
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	for id, e := range want {
		if err := p.saveEnrichment(ctx, id, e, true); err != nil {
			t.Fatal(err)
		}
		var marketsNull, impactNull bool
		if err := pool.QueryRow(ctx, `SELECT markets IS NULL, impact IS NULL FROM news_enrichment WHERE news_id=$1`, id).Scan(&marketsNull, &impactNull); err != nil {
			t.Fatal(err)
		}
		if marketsNull != (e.Markets == nil) || impactNull != (e.Impact == "") {
			t.Errorf("news %d: markets NULL=%v, impact NULL=%v", id, marketsNull, impactNull)
		}
	}
	if _, err := p.Rescore(ctx, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("sent %d enrichments, want %d", len(got), len(want))
	}
	for id, e := range want {
		actual := got[id]
		if actual == nil || actual.Impact != e.Impact || !slices.Equal(actual.Markets, e.Markets) || (actual.Markets == nil) != (e.Markets == nil) {
			t.Errorf("news %d: enrichment=%+v, want markets=%v impact=%q", id, actual, e.Markets, e.Impact)
		}
	}
}

// Новость с уже назначенным сюжетом (принятая из веб-поиска, затем пришедшая из RSS) размечается и
// ранжируется в своём сюжете: ни duplicate_of, ни похожий заголовок её не переносят.
func TestRunOnceKeepsAssignedStory(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1'), ('C2');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash) VALUES
			('C1', '{"company_id": "C1"}', 'профиль', 'h1'), ('C2', '{"company_id": "C2"}', 'профиль', 'h2');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (5, 'выбран пользователем'), (6, 'другой');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status, title_simhash) OVERRIDING SYSTEM VALUE VALUES
			(6, 'rbc', 'https://test.invalid/6', 'ЦБ сохранил ставку', now() - interval '2 hours', 6, 'matched', 42),
			(5, 'rbc', 'https://test.invalid/5', 'ЦБ сохранил ставку', now() - interval '1 hour', 5, 'new', 42);
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES ('C1', 'cfo', 5, 5, 0, '{}')`)
	if err != nil {
		t.Fatal(err)
	}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true), DuplicateOf: 6,
				Matches: []mlapi.Match{{CompanyID: "C1", UserRole: "cfo", Score: 0.5}, {CompanyID: "C2", UserRole: "cfo", Score: 0.4}}})
		}
		return resp
	})
	if _, err := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler)).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var story int64
	var status string
	if err := pool.QueryRow(ctx, `SELECT story_id, status FROM news WHERE id = 5`).Scan(&story, &status); err != nil || story != 5 || status != "matched" {
		t.Fatalf("news 5: story %d, status %s, err %v", story, status, err)
	}
	rows, err := pool.Query(ctx, `SELECT company_id || ':' || story_id::text || ':' || score::text FROM feed_items ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	feed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if want := []string{"C1:5:0.5", "C2:5:0.4"}; err != nil || !slices.Equal(feed, want) {
		t.Fatalf("feed = %v, want %v (err %v)", feed, want, err)
	}
}

// Rescore не удаляет строки, открытые пользователем: совпадение ML для той же компании и роли обновляет
// балл и оставляет строку выбранной, строка без совпадения остаётся с нулевым баллом, устаревший балл ML
// выбранной строки сбрасывается. Строки ML без совпадения удаляются.
func TestRescoreKeepsSelectedRows(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
			VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (1, 'выбран');
		INSERT INTO news (id, source_id, url, title, published_at, story_id, status) OVERRIDING SYSTEM VALUE VALUES
			(1, 'rbc', 'https://test.invalid/1', 'выбранная', now() - interval '1 hour', 1, 'matched');
		INSERT INTO news_enrichment (news_id, factors, model, prompt_version) VALUES (1, '{key_rate}', 'm', 'rank-v5');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown, selected) VALUES
			('C1', 'cfo', 1, 1, 0, '{"reasons": ["выбрано"]}', true),
			('C1', 'ceo', 1, 1, 0, '{"reasons": ["выбрано"]}', true),
			('C1', 'treasurer', 1, 1, 0.8, '{"reasons": ["старый балл"]}', true),
			('C1', 'hr_director', 1, 1, 0.7, '{}', false);`)
	if err != nil {
		t.Fatal(err)
	}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true), Matches: []mlapi.Match{{CompanyID: "C1", UserRole: "cfo", Score: 0.5,
				Breakdown: mlapi.ToolRelevance{Reasons: []string{"ставка"}}}}})
		}
		return resp
	})
	if _, err := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler)).Rescore(ctx, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT user_role || ':' || score::text || ':' || selected::text || ':' || (score_breakdown->'reasons'->>0)
		FROM feed_items ORDER BY user_role`)
	if err != nil {
		t.Fatal(err)
	}
	feed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	want := []string{"ceo:0:true:выбрано", "cfo:0.5:true:ставка", "treasurer:0:true:" + selectionRecheckReason}
	if err != nil || !slices.Equal(feed, want) {
		t.Fatalf("feed = %v, want %v (err %v)", feed, want, err)
	}
}

func TestClaimExcludesSyntheticNewsWithoutExcludingManualKind(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `INSERT INTO news(id,source_id,url,title) OVERRIDING SYSTEM VALUE VALUES
 (1,'rbc','https://test.invalid/real','реальная'),
 (2,'demo','https://test.invalid/synthetic','синтетическая'),
 (3,'rbc','DeMo://synthetic','синтетический URL'),
 (4,'manual','urn:manual-event:example','пользовательское событие')`)
	if err != nil {
		t.Fatal(err)
	}
	p := New(DefaultConfig(), pool, nil, slog.New(slog.DiscardHandler))
	items, err := p.claim(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{1, 4}) {
		t.Fatalf("claimed source IDs=%v", ids)
	}
	var touched int
	if err = pool.QueryRow(t.Context(), `SELECT count(*) FROM news WHERE id IN(2,3) AND (attempts<>0 OR claimed_at IS NOT NULL)`).Scan(&touched); err != nil || touched != 0 {
		t.Fatalf("synthetic rows changed: %d %v", touched, err)
	}
}

func TestRunOnceRejectsTemplateOrUnattributedResultsWithoutPersistence(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `INSERT INTO companies(id) VALUES('C1');
 INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES('C1','{}','профиль','hash');
 INSERT INTO news(id,source_id,url,title) OVERRIDING SYSTEM VALUE VALUES(1,'rbc','https://test.invalid/real','публикация')`)
	if err != nil {
		t.Fatal(err)
	}
	current := mlapi.RankResult{NewsID: 1, Status: mlapi.RankRanked, Enrichment: realTestEnrichment(true)}
	ml := rankFunc(func(mlapi.RankRequest) mlapi.RankResponse {
		return mlapi.RankResponse{Results: []mlapi.RankResult{current}}
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	for _, tc := range []struct {
		model, prompt string
		status        string
	}{
		{"rules-stub", "stub-v1", mlapi.RankRanked},
		{"rules-fallback", "rules-v1:budget", mlapi.RankRanked},
		{"mock", "rank-v5", mlapi.RankRanked},
		{"", "rank-v5", mlapi.RankRanked},
		{"m", "", mlapi.RankRanked},
		{"m", "rank-v5", mlapi.RankPrefiltered},
	} {
		current.Status = tc.status
		current.Enrichment = realTestEnrichment(tc.status == mlapi.RankRanked)
		current.Enrichment.Model, current.Enrichment.PromptVersion = tc.model, tc.prompt
		st, err := p.RunOnce(t.Context())
		if err == nil || st.Taken != 1 || st.Matched != 0 || st.Prefiltered != 0 {
			t.Fatalf("fake success %+v: stats=%+v err=%v", tc, st, err)
		}
		var labels, feed, attempts int
		var claimed bool
		if err = pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM news_enrichment),(SELECT count(*) FROM feed_items),attempts,claimed_at IS NOT NULL FROM news WHERE id=1`).Scan(&labels, &feed, &attempts, &claimed); err != nil || labels != 0 || feed != 0 || attempts != 0 || claimed {
			t.Fatalf("invalid result persisted labels=%d feed=%d attempts=%d claimed=%v err=%v", labels, feed, attempts, claimed, err)
		}
	}
}

func TestRescoreExcludesSyntheticAndLegacyLabels(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `INSERT INTO companies(id) VALUES('C1');
 INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES('C1','{}','профиль','hash');
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE SELECT g,'сюжет '||g FROM generate_series(1,4)g;
 INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE VALUES
 (1,'rbc','https://test.invalid/real','реальная',1,'matched',now()),
 (2,'demo','https://test.invalid/synthetic','синтетическая',2,'matched',now()),
 (3,'rbc','DEMO://synthetic','синтетический URL',3,'matched',now()),
 (4,'rbc','https://test.invalid/legacy','старая заглушка',4,'matched',now());
 INSERT INTO news_enrichment(news_id,model,prompt_version,relevant) VALUES(1,'m','rank-v5',true),(2,'m','rank-v5',true),(3,'m','rank-v5',true),(4,'rules-stub','stub-v1',true)`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		var out mlapi.RankResponse
		for _, n := range req.News {
			ids = append(ids, n.ID)
			out.Results = append(out.Results, mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked, Enrichment: *n.Enrichment})
		}
		return out
	})
	if _, err = New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler)).Rescore(t.Context(), time.Hour); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []int64{1}) {
		t.Fatalf("rescore sent nonproduction news: %v", ids)
	}
	var stored int
	if err = pool.QueryRow(t.Context(), `SELECT count(*) FROM news`).Scan(&stored); err != nil || stored != 4 {
		t.Fatalf("stored history removed: count=%d err=%v", stored, err)
	}
}

func TestSyntheticNewsCannotBeDuplicateOrSimhashTarget(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(100,'синтетический'),(200,'синтетический URL');
 INSERT INTO news(id,source_id,url,title,story_id,status,published_at,title_simhash) OVERRIDING SYSTEM VALUE VALUES
 (10,'demo','https://test.invalid/synthetic','заголовок',100,'matched',now(),42),
 (11,'rbc','DEMO://synthetic','заголовок',200,'matched',now(),42),
 (1,'rbc','https://test.invalid/real','заголовок',NULL,'new',now(),42)`)
	if err != nil {
		t.Fatal(err)
	}
	p := New(DefaultConfig(), pool, nil, slog.New(slog.DiscardHandler))
	story, err := p.assignStory(t.Context(), item{RankNews: mlapi.RankNews{NewsItem: mlapi.NewsItem{ID: 1, Title: "заголовок", PublishedAt: time.Now()}}, simhash: 42}, 10, false)
	if err != nil || story == 100 || story == 200 {
		t.Fatalf("synthetic duplicate target used: story=%d err=%v", story, err)
	}
}
