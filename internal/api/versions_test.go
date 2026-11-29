package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
)

// Разбор другой версии промпта не отдаётся из кэша: после выката нового промпта лента не показывает старый разбор,
// а открытие собирает новый. Разбор текущей версии — из кэша, без вызова ML.
func TestInsightCacheFollowsMLPromptVersion(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	publication := addResearchPublication(t, f, "rbc", "ЦБ сохранил ключевую ставку")
	_, err := f.pool.Exec(ctx, `
		WITH enriched AS (
			INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other','test') RETURNING news_id)
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
			SELECT 'C1','cfo',$2,news_id,0.5,'{}' FROM enriched`, publication.news, publication.story)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
		VALUES('C1','cfo',$1,'h1','{}','deepseek/test','insight-v2')`, publication.story); err != nil {
		t.Fatal(err)
	}
	var insightCalls, versionCalls atomic.Int32
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/versions" {
			versionCalls.Add(1)
			fmt.Fprint(w, `{"insight":["insight-v4","insight-template-v1"],"chat":"chat-v2","impact":"impact-v2","rank":"rank-v5"}`)
			return
		}
		insightCalls.Add(1)
		var req mlapi.InsightRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad request", 400)
			return
		}
		payload, _ := json.Marshal(mlapi.Insight{
			Headline: "Новый разбор", Model: "deepseek/test", PromptVersion: "insight-v4",
			Risks: []mlapi.Claim{{Text: "Изменение условий расчётов может увеличить затраты компании.", Kind: mlapi.KindModel,
				Sources: []string{fmt.Sprintf("news:%d", req.NewsID), "feature:profile"}}},
			WhatHappened: []mlapi.Claim{{Text: "Ставка сохранена.", Kind: mlapi.KindFact,
				Sources: []string{fmt.Sprintf("news:%d", req.NewsID)}}},
		})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: insight\ndata: %s\n\n", payload)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)

	feedInsight := func() *int64 {
		t.Helper()
		code, raw := call(t, f.srv.Handler(), "GET", "/api/feed", "", "", cookie)
		var feed []feedItem
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &feed) != nil || len(feed) != 1 {
			t.Fatalf("feed=%d %s", code, raw)
		}
		return feed[0].InsightID
	}
	open := func(cached bool) {
		t.Helper()
		code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/stories/%d/insight", publication.story), "", "", cookie)
		if code != http.StatusOK || !strings.Contains(raw, fmt.Sprintf(`"cached":%t`, cached)) {
			t.Fatalf("open=%d %s", code, raw)
		}
	}

	if id := feedInsight(); id != nil {
		t.Fatalf("feed shows insight %d of an old prompt version", *id)
	}
	open(false)
	if insightCalls.Load() != 1 {
		t.Fatalf("old version was not regenerated: ML insight calls=%d", insightCalls.Load())
	}
	if feedInsight() == nil {
		t.Fatal("feed does not show the new insight")
	}
	open(true)
	if insightCalls.Load() != 1 || versionCalls.Load() != 1 {
		t.Errorf("insight calls=%d (want 1), version calls=%d (want 1: cached for a minute)", insightCalls.Load(), versionCalls.Load())
	}
}
