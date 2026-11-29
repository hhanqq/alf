package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
)

// Флаг меняет только использование старого кэша: обычное открытие готовит реальный разбор один раз.
func TestIgnoreStubCacheOnOrdinaryOpen(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	publication := addResearchPublication(t, f, "rbc", "ЦБ изменил условия расчётов")
	_, err := f.pool.Exec(ctx, `
		WITH enriched AS (
			INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other','test') RETURNING news_id)
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
			SELECT 'C1','cfo',$2,news_id,0.5,'{}' FROM enriched`, publication.news, publication.story)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "",
		`{"text":"Компания изменила условия расчётов.","request_id":"stub-cache-manual"}`, cookie)
	var manual feedItem
	if code != http.StatusCreated || json.Unmarshal([]byte(raw), &manual) != nil {
		t.Fatalf("manual=%d %s", code, raw)
	}
	ids := map[int64]int64{}
	for _, story := range []int64{publication.story, manual.StoryID} {
		var id int64
		if err := f.pool.QueryRow(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
			VALUES('C1','cfo',$1,'h1','{}','rules-stub','test') RETURNING id`, story).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[story] = id
	}
	var calls atomic.Int32
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req mlapi.InsightRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad request", 400)
			return
		}
		payload, _ := json.Marshal(mlapi.Insight{
			Headline: "Новый разбор", Model: "deepseek/test", PromptVersion: "test",
			Risks: []mlapi.Claim{{Text: "Изменение условий расчётов может увеличить затраты компании.", Kind: mlapi.KindModel,
				Sources: []string{fmt.Sprintf("news:%d", req.NewsID), "feature:profile"}}},
			WhatHappened: []mlapi.Claim{{Text: "Условия расчётов требуют проверки.", Kind: mlapi.KindModel,
				Sources: []string{fmt.Sprintf("news:%d", req.NewsID)}}},
		})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: insight\ndata: %s\n\n", payload)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)

	checkVisible := func(wantPublic, wantManual bool) {
		t.Helper()
		code, raw := call(t, f.srv.Handler(), "GET", "/api/feed", "", "", cookie)
		var feed []feedItem
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &feed) != nil || len(feed) != 2 {
			t.Fatalf("feed=%d %s", code, raw)
		}
		for _, item := range feed {
			want := wantPublic
			if item.StoryID == manual.StoryID {
				want = wantManual
			}
			if (item.InsightID != nil) != want || (want && *item.InsightID != ids[item.StoryID]) {
				t.Errorf("story %d: visible insight=%v, want visible=%v", item.StoryID, item.InsightID, want)
			}
		}
		code, raw = call(t, f.srv.Handler(), "GET", "/api/manual-events", "", "", cookie)
		var manualItems []feedItem
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &manualItems) != nil || len(manualItems) != 1 {
			t.Fatalf("manual list=%d %s", code, raw)
		}
		if (manualItems[0].InsightID != nil) != wantManual {
			t.Errorf("manual cache visibility=%v, want %v", manualItems[0].InsightID, wantManual)
		}
		item, err := f.srv.researchItem(ctx, User{CompanyID: "C1", Role: "cfo"}, publication.news, publication.story)
		if err != nil || (item.InsightID != nil) != wantPublic {
			t.Errorf("research cache visibility=%v, want %v; err=%v", item.InsightID, wantPublic, err)
		}
	}
	open := func(story int64, cached bool) {
		t.Helper()
		code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/stories/%d/insight", story), "", "", cookie)
		if code != http.StatusOK || !strings.Contains(raw, fmt.Sprintf(`"cached":%t`, cached)) {
			t.Fatalf("open story %d=%d %s", story, code, raw)
		}
	}

	// Production never exposes the old stub cache, even with a zero-value Config.
	checkVisible(false, false)
	if !f.srv.cfg.IgnoreStubCache {
		t.Fatal("production allowed stub cache")
	}
	f.srv.cfg.IgnoreStubCache = true
	checkVisible(false, false)
	open(publication.story, false)
	checkVisible(true, false)
	open(publication.story, true)
	open(manual.StoryID, false)
	checkVisible(true, true)
	open(manual.StoryID, true)
	if calls.Load() != 2 {
		t.Fatalf("ML calls=%d, want one per ordinary first open", calls.Load())
	}
	var remaining int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM insights WHERE id=ANY($1)`, []int64{ids[publication.story], ids[manual.StoryID]}).Scan(&remaining); err != nil || remaining != 2 {
		t.Fatalf("original insight rows=%d, err=%v", remaining, err)
	}
}
