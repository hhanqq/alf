package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

type legacyRankFunc func(mlapi.RankRequest) (mlapi.RankResponse, error)

func (f legacyRankFunc) Rank(_ context.Context, req mlapi.RankRequest) (mlapi.RankResponse, error) {
	return f(req)
}

func legacyProfiles(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash)
		VALUES ('C1', '{"company_id":"C1"}', 'профиль', 'h1');`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func legacyFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := legacyProfiles(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (100, 'старый сюжет'), (200, 'другой сюжет');
		INSERT INTO news (id, source_id, url, title, body, published_at, status, story_id) OVERRIDING SYSTEM VALUE VALUES
		(11, 'rbc', 'https://example.test/11', 'пропущенная новость', 'полный текст для повторной разметки', now()-interval '1 hour', 'skipped', NULL),
		(12, 'rbc', 'https://example.test/12', 'устаревшая разметка', '', now()-interval '2 hours', 'matched', 100),
		(13, 'rbc', 'https://example.test/13', 'другая публикация того же сюжета', '', now()-interval '3 hours', 'matched', 100),
		(14, 'rbc', 'https://example.test/14', 'не затрагиваем', '', now()-interval '1 hour', 'matched', 200);
		INSERT INTO news_enrichment (news_id, model, prompt_version, relevant, factors) VALUES
		(11, 'rules-stub', 'stub-v1', false, '{}'), (12, 'rules-stub', 'stub-v1', true, '{fx}'),
		(13, 'deepseek/real', 'rank-v5', true, '{key_rate}'), (14, 'deepseek/real', 'rank-v5', true, '{key_rate}');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES
		('C1', 'cfo', 100, 12, 0.9, '{}'), ('C1', 'cfo', 200, 14, 0.7, '{}');
		INSERT INTO agent_runs (id, company_id, user_role, story_id, news_id, kind, status) OVERRIDING SYSTEM VALUE
		VALUES (100, 'C1', 'cfo', 100, 12, 'insight', 'done');
		INSERT INTO insights (id, company_id, user_role, story_id, profile_hash, payload, model, prompt_version, agent_run_id)
		OVERRIDING SYSTEM VALUE VALUES (100, 'C1', 'cfo', 100, 'h1', '{"headline":"готовый разбор"}', 'deepseek/real', 'insight-v2', 100);`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func realLegacyResult(n mlapi.RankNews) mlapi.RankResult {
	return mlapi.RankResult{NewsID: n.ID, Status: mlapi.RankRanked,
		Enrichment: mlapi.Enrichment{Relevant: true, Factors: []string{"key_rate"}, Model: "deepseek/real", PromptVersion: "rank-v5"},
		Matches:    []mlapi.Match{{CompanyID: "C1", UserRole: "cfo", Score: 0.55}}}
}

func TestReclassifyLegacyPreservesStoriesAndReadyInsights(t *testing.T) {
	pool := legacyFixture(t)
	var classified, rescored []int64
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			r := realLegacyResult(n)
			if n.Enrichment == nil {
				classified = append(classified, n.ID)
				if n.ID == 11 && n.Body != "полный текст для повторной разметки" {
					t.Errorf("classification lost body: %+v", n)
				}
				if n.ID == 12 {
					r.Status, r.Enrichment.Relevant, r.Matches = mlapi.RankIrrelevant, false, nil
				}
			} else {
				rescored = append(rescored, n.ID)
			}
			resp.Results = append(resp.Results, r)
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	st, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300)
	if err != nil || st.Taken != 2 || st.Ranked != 1 || st.Irrelevant != 1 {
		t.Fatalf("reclassify: %+v, %v", st, err)
	}
	slices.Sort(classified)
	if !slices.Equal(classified, []int64{11, 12}) || !slices.Equal(rescored, []int64{13}) {
		t.Fatalf("classified %v; rescored %v", classified, rescored)
	}
	var ranked, skipped, oldStory, ready, unaffected, stale int
	err = pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM news n JOIN news_enrichment e ON e.news_id=n.id JOIN feed_items f ON f.news_id=n.id
		 WHERE n.id=11 AND n.status='matched' AND n.story_id IS NOT NULL AND e.model='deepseek/real'),
		(SELECT count(*) FROM news n JOIN news_enrichment e ON e.news_id=n.id WHERE n.id=12 AND n.status='skipped' AND NOT e.relevant),
		(SELECT count(*) FROM news WHERE id=12 AND story_id=100),
		(SELECT count(*) FROM insights i JOIN agent_runs ar ON ar.id=i.agent_run_id WHERE i.id=100 AND i.story_id=100
		 AND i.payload->>'headline'='готовый разбор' AND ar.status='done'),
		(SELECT count(*) FROM feed_items WHERE story_id=200 AND news_id=14 AND score BETWEEN 0.699 AND 0.701),
		(SELECT count(*) FROM feed_items WHERE story_id=100 AND news_id=12)`).
		Scan(&ranked, &skipped, &oldStory, &ready, &unaffected, &stale)
	if err != nil || ranked != 1 || skipped != 1 || oldStory != 1 || ready != 1 || unaffected != 1 || stale != 0 {
		t.Fatalf("ranked=%d skipped=%d story=%d ready=%d unaffected=%d stale=%d err=%v", ranked, skipped, oldStory, ready, unaffected, stale, err)
	}
	var representative int64
	if err := pool.QueryRow(t.Context(), `SELECT news_id FROM feed_items WHERE story_id=100 AND company_id='C1' AND user_role='cfo'`).Scan(&representative); err != nil || representative != 13 {
		t.Fatalf("other relevant publication was lost: representative=%d err=%v", representative, err)
	}
}

func TestReclassifyLegacyLimitDateSourceAndModel(t *testing.T) {
	pool := legacyProfiles(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO news (id, source_id, url, title, published_at, status) OVERRIDING SYSTEM VALUE
		SELECT g, 'rbc', 'https://example.test/'||g, 'новость '||g, now()-g*interval '1 minute', 'skipped' FROM generate_series(1, 12) g;
		INSERT INTO news_enrichment (news_id, model, prompt_version)
		SELECT g, CASE WHEN g=1 THEN 'prefilter' WHEN g=2 THEN 'mock' WHEN g=3 THEN 'demo' ELSE 'rules-stub' END,
		CASE WHEN g=1 THEN 'max_sim=0.748' ELSE 'stub-v1' END FROM generate_series(1, 12) g;
		INSERT INTO news (id, source_id, url, title, published_at, status) OVERRIDING SYSTEM VALUE VALUES
		(21, 'demo', 'demo://21', 'не RSS', now(), 'skipped'),
		(22, 'rbc', 'https://example.test/22', 'без даты', NULL, 'skipped'),
		(23, 'rbc', 'https://example.test/23', 'будущая', now()+interval '1 hour', 'skipped'),
		(24, 'rbc', 'https://example.test/24', 'старая', now()-interval '8 days', 'skipped'),
		(25, 'rbc', 'https://example.test/25', 'настоящая ML', now(), 'matched'),
		(26, 'rbc', 'https://example.test/26', 'разметка правилами: ML больше так не размечает', now(), 'skipped'),
		(27, 'rbc', 'https://example.test/27', 'другой prefilter', now(), 'skipped');
		INSERT INTO news_enrichment (news_id, model, prompt_version)
		SELECT g, CASE WHEN g=25 THEN 'deepseek/real' WHEN g=26 THEN 'rules-fallback' WHEN g=27 THEN 'prefilter' ELSE 'rules-stub' END,
		CASE WHEN g=25 THEN 'rank-v5' WHEN g=27 THEN 'budget_exhausted:no_factors' ELSE 'stub-v1' END FROM generate_series(21, 27) g;`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	var batchSizes []int
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		batchSizes = append(batchSizes, len(req.News))
		var resp mlapi.RankResponse
		for _, n := range req.News {
			if n.Enrichment != nil {
				t.Fatal("legacy news was sent with cached enrichment")
			}
			ids = append(ids, n.ID)
			resp.Results = append(resp.Results, realLegacyResult(n))
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	st, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 10)
	if err != nil || st.Taken != 10 || !slices.Equal(batchSizes, []int{8, 2}) {
		t.Fatalf("bounded pass: %+v, batches=%v, err=%v", st, batchSizes, err)
	}
	slices.Sort(ids)
	// Свежая разметка правилами (26) переразмечается первой; лимит 10 оставляет самую старую заглушку (10).
	if !slices.Equal(ids, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 26}) {
		t.Fatalf("selected %v", ids)
	}
	var untouched int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM news_enrichment WHERE news_id IN (10,11,12,21,22,23,24,25,27)
		AND model <> 'deepseek/real' OR news_id=25 AND model='deepseek/real'`).Scan(&untouched); err != nil || untouched != 9 {
		t.Fatalf("excluded news changed: count=%d err=%v", untouched, err)
	}
}

func TestReclassifyLegacyFailureRollsBackWholeBatch(t *testing.T) {
	for _, failure := range []string{"budget", "prefilter", "ml_error", "rebuild_error"} {
		t.Run(failure, func(t *testing.T) {
			pool := legacyFixture(t)
			ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
				if failure == "ml_error" || (failure == "rebuild_error" && req.News[0].Enrichment != nil) {
					return mlapi.RankResponse{}, errors.New("ML unavailable")
				}
				var resp mlapi.RankResponse
				for _, n := range req.News {
					r := realLegacyResult(n)
					if n.ID == 12 && failure == "budget" {
						r.Enrichment.Model, r.Enrichment.PromptVersion = "rules-fallback", "rules-v1:budget"
					}
					if n.ID == 12 && failure == "prefilter" {
						r.Status, r.Enrichment.Model = mlapi.RankPrefiltered, "prefilter"
					}
					resp.Results = append(resp.Results, r)
				}
				return resp, nil
			})
			p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
			st, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300)
			if err == nil || st.Taken != 0 {
				t.Fatalf("unsafe batch committed: %+v, %v", st, err)
			}
			var labels, feed, stories int
			err = pool.QueryRow(t.Context(), `SELECT
				(SELECT count(*) FROM news_enrichment WHERE news_id IN (11,12) AND model='rules-stub'),
				(SELECT count(*) FROM feed_items WHERE story_id=100 AND news_id=12 AND score > 0.89),
				(SELECT count(*) FROM stories)`).Scan(&labels, &feed, &stories)
			if err != nil || labels != 2 || feed != 1 || stories != 2 {
				t.Fatal(fmt.Sprintf("partial write: labels=%d feed=%d stories=%d err=%v", labels, feed, stories, err))
			}
		})
	}
}

func TestReclassifyLegacyRemovesFeedWhenWholeStoryIsIrrelevant(t *testing.T) {
	pool := legacyFixture(t)
	if _, err := pool.Exec(t.Context(), `UPDATE news SET status='skipped' WHERE id=13;
		UPDATE news_enrichment SET relevant=false WHERE news_id=13`); err != nil {
		t.Fatal(err)
	}
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			r := realLegacyResult(n)
			r.Status, r.Enrichment.Relevant, r.Matches = mlapi.RankIrrelevant, false, nil
			resp.Results = append(resp.Results, r)
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	st, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300)
	if err != nil || st.Irrelevant != 2 || st.FeedItems != 0 {
		t.Fatalf("irrelevant story: %+v, %v", st, err)
	}
	var feed, ready, other int
	err = pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM feed_items WHERE story_id=100),
		(SELECT count(*) FROM insights WHERE id=100 AND story_id=100),
		(SELECT count(*) FROM feed_items WHERE story_id=200 AND news_id=14)`).Scan(&feed, &ready, &other)
	if err != nil || feed != 0 || ready != 1 || other != 1 {
		t.Fatalf("stale feed=%d preserved insight=%d other=%d err=%v", feed, ready, other, err)
	}
}

func TestReclassifyLegacyPreservesAssignedStoryDespiteDuplicateSuggestion(t *testing.T) {
	pool := legacyFixture(t)
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			r := realLegacyResult(n)
			if n.ID == 11 {
				r.DuplicateOf = 13 // previously skipped publication joins an existing story
			}
			if n.ID == 12 {
				r.DuplicateOf = 14 // assigned publication must keep story 100, not move to 200
			}
			resp.Results = append(resp.Results, r)
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	if _, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300); err != nil {
		t.Fatal(err)
	}
	var joined, stories, insight int
	err := pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM news WHERE id IN (11,12) AND status='matched' AND story_id=100),
		(SELECT count(*) FROM stories),
		(SELECT count(*) FROM insights WHERE id=100 AND story_id=100)`).Scan(&joined, &stories, &insight)
	if err != nil || joined != 2 || stories != 2 || insight != 1 {
		t.Fatalf("joined=%d stories=%d insight=%d err=%v", joined, stories, insight, err)
	}
}

func TestReclassifyLegacyKeepsPreviouslyCommittedBatchOnLaterFailure(t *testing.T) {
	pool := legacyProfiles(t)
	if _, err := pool.Exec(t.Context(), `
		INSERT INTO news (id, source_id, url, title, published_at, status) OVERRIDING SYSTEM VALUE
		SELECT g, 'rbc', 'https://example.test/'||g, 'новость '||g, now()-g*interval '1 minute', 'skipped' FROM generate_series(1,12) g;
		INSERT INTO news_enrichment (news_id, model, prompt_version) SELECT g, 'rules-stub', 'stub-v1' FROM generate_series(1,12) g;`); err != nil {
		t.Fatal(err)
	}
	classified := 0
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			r := realLegacyResult(n)
			if n.Enrichment == nil {
				classified++
				if classified > 8 {
					r.Enrichment.Model, r.Enrichment.PromptVersion = "rules-fallback", "rules-v1:budget"
				}
			}
			resp.Results = append(resp.Results, r)
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	st, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 12)
	if err == nil || st.Taken != 8 || st.Batches != 1 {
		t.Fatalf("bounded failure: %+v, %v", st, err)
	}
	var real, legacy, feed int
	err = pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM news_enrichment WHERE model='deepseek/real'),
		(SELECT count(*) FROM news_enrichment WHERE model='rules-stub'),
		(SELECT count(*) FROM feed_items)`).Scan(&real, &legacy, &feed)
	if err != nil || real != 8 || legacy != 4 || feed != 8 {
		t.Fatalf("committed=%d legacy=%d feed=%d err=%v", real, legacy, feed, err)
	}
}

func TestRequireGenerativeResultRejectsFallbackMetadata(t *testing.T) {
	for _, tc := range []struct{ model, prompt, status string }{
		{"rules-fallback", "rules-v1:budget", mlapi.RankRanked},
		{"deepseek/real", "stub-v1", mlapi.RankRanked},
		{"deepseek/real", "rules-v1:llm_error", mlapi.RankRanked},
		{"prefilter", "max_sim=0.77", mlapi.RankPrefiltered},
		{"", "rank-v5", mlapi.RankRanked},
		{"deepseek/real", "", mlapi.RankRanked},
	} {
		r := realLegacyResult(mlapi.RankNews{})
		r.Status, r.Enrichment.Model, r.Enrichment.PromptVersion = tc.status, tc.model, tc.prompt
		if err := requireGenerativeResult(r); err == nil {
			t.Errorf("accepted non-generative result: %+v", tc)
		}
	}
}

// Пересбор ленты сюжета при переразметке сохраняет строку, выбранную пользователем, даже если весь сюжет
// оказался нерелевантным; строки ML удаляются.
func TestReclassifyLegacyKeepsSelectedRow(t *testing.T) {
	pool := legacyFixture(t)
	if _, err := pool.Exec(t.Context(), `UPDATE news SET status='skipped' WHERE id=13;
		UPDATE news_enrichment SET relevant=false WHERE news_id=13;
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown, selected)
		VALUES ('C1', 'ceo', 100, 13, 0, '{"reasons": ["выбрано"]}', true)`); err != nil {
		t.Fatal(err)
	}
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			r := realLegacyResult(n)
			r.Status, r.Enrichment.Relevant, r.Matches = mlapi.RankIrrelevant, false, nil
			resp.Results = append(resp.Results, r)
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	if _, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300); err != nil {
		t.Fatal(err)
	}
	var selected, other int
	err := pool.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM feed_items WHERE story_id=100 AND user_role='ceo' AND selected AND score=0),
		(SELECT count(*) FROM feed_items WHERE story_id=100 AND user_role<>'ceo')`).Scan(&selected, &other)
	if err != nil || selected != 1 || other != 0 {
		t.Fatalf("selected row %d, ML rows %d, err %v", selected, other, err)
	}
}

// ML ранжирует сюжет выбранной строки при пересборе: балл обновляется, строка остаётся выбранной.
func TestReclassifyLegacyUpdatesSelectedRowScore(t *testing.T) {
	pool := legacyFixture(t)
	if _, err := pool.Exec(t.Context(), `UPDATE feed_items SET score=0, selected=true WHERE story_id=100`); err != nil {
		t.Fatal(err)
	}
	ml := legacyRankFunc(func(req mlapi.RankRequest) (mlapi.RankResponse, error) {
		var resp mlapi.RankResponse
		for _, n := range req.News {
			resp.Results = append(resp.Results, realLegacyResult(n))
		}
		return resp, nil
	})
	p := New(DefaultConfig(), pool, ml, slog.New(slog.DiscardHandler))
	if _, err := p.ReclassifyLegacy(t.Context(), 168*time.Hour, 300); err != nil {
		t.Fatal(err)
	}
	var score float64
	var selected bool
	err := pool.QueryRow(t.Context(), `SELECT score::float8, selected FROM feed_items WHERE story_id=100 AND company_id='C1' AND user_role='cfo'`).Scan(&score, &selected)
	if err != nil || score < 0.549 || score > 0.551 || !selected {
		t.Fatalf("selected row: score %v, selected %v, err %v", score, selected, err)
	}
}
