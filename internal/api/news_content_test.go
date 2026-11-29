package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"alf/internal/mlapi"
	"alf/internal/websearch"
)

func TestFulltextCacheInvalidatesLegacyAndChangedEvidence(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Полная публикация")
	_, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
 VALUES('C1','cfo',$1,'h1','{}','model','insight-v2')`, p.story); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		var ok bool
		err := f.pool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM insights i JOIN news n ON n.story_id=i.story_id WHERE n.id=$1 `+f.srv.insightContentSQL("n")+`)`, p.news).Scan(&ok)
		if err != nil || ok != want {
			t.Fatalf("cache visible=%t want=%t err=%v", ok, want, err)
		}
	}
	check(false)
	hash, err := f.srv.currentNewsHash(t.Context(), p.news, run{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.pool.Exec(t.Context(), `UPDATE insights SET prompt_version=$2,news_content_hash=$3 WHERE story_id=$1`, p.story, fulltextPromptVersion, hash); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err = f.pool.Exec(t.Context(), `UPDATE news SET body='Текст дополнен первоисточником' WHERE id=$1`, p.news); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestInsightCacheFingerprintsTheTextActuallyRead(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Меняющийся источник")
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `WITH enriched AS (INSERT INTO news_enrichment(news_id) VALUES($1) RETURNING news_id)
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) SELECT 'C1','cfo',$2,news_id,0.8,'{}' FROM enriched`, p.news, p.story); err != nil {
		t.Fatal(err)
	}
	tools := httptest.NewServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	var readHash string
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Остальные методы ML (например, /v1/versions) этому тесту не нужны.
		if r.URL.Path != "/v1/insight" {
			http.NotFound(w, r)
			return
		}
		var req mlapi.InsightRequest
		json.NewDecoder(r.Body).Decode(&req)
		request, _ := http.NewRequestWithContext(r.Context(), "GET", req.Tools.BaseURL+"/news_fulltext", nil)
		request.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		res, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Error(err)
			http.Error(w, "bad", 500)
			return
		}
		defer res.Body.Close()
		var n mlapi.ToolNews
		json.NewDecoder(res.Body).Decode(&n)
		readHash = n.ContentHash
		if _, err := f.pool.Exec(t.Context(), `UPDATE news SET body=body||' Дополнение после чтения модели.' WHERE id=$1`, p.news); err != nil {
			t.Error(err)
		}
		payload, _ := json.Marshal(mlapi.Insight{Headline: "Разбор", Model: "test", PromptVersion: fulltextPromptVersion})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: insight\ndata: %s\n\n", payload)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/stories/%d/insight", p.story), "", "", cookie)
	if code != 200 || !strings.Contains(raw, `"cached":false`) {
		t.Fatalf("insight=%d %s", code, raw)
	}
	var stored string
	if err := f.pool.QueryRow(t.Context(), `SELECT news_content_hash FROM insights WHERE story_id=$1`, p.story).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	current, err := f.srv.currentNewsHash(t.Context(), p.news, run{})
	if err != nil || readHash == "" || stored != readHash || stored == current {
		t.Fatalf("cache fingerprint: read=%s stored=%s current=%s err=%v", readHash, stored, current, err)
	}
}

func TestOldInsightChatRecoversNewsAndUsesFulltext(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Старый разбор")
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
 VALUES('C1','cfo',$1,'h1','{}','model','insight-v2') RETURNING id`, p.story).Scan(&id); err != nil {
		t.Fatal(err)
	}
	tools := httptest.NewServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad", 400)
			return
		}
		if req.NewsID != p.news {
			t.Errorf("news ID=%d expected=%d", req.NewsID, p.news)
		}
		request, _ := http.NewRequestWithContext(r.Context(), "GET", req.Tools.BaseURL+"/news_fulltext", nil)
		request.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		res, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Error(err)
			http.Error(w, "bad", 500)
			return
		}
		defer res.Body.Close()
		var n mlapi.ToolNews
		json.NewDecoder(res.Body).Decode(&n)
		if n.ContentScope != "full" {
			t.Errorf("old chat did not hydrate: %+v", n)
		}
		json.NewEncoder(w).Encode(mlapi.ChatResponse{Model: "test", Answer: "Подробный ответ", Claims: []mlapi.Claim{{Kind: mlapi.KindFact, Text: "Банк России объявил о новых требованиях к проверке платежей.", Sources: []string{n.Ref}}}})
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	var uid int64
	if err := f.pool.QueryRow(t.Context(), `SELECT id FROM users WHERE login='c1_cfo'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	res, err := f.srv.answerChat(t.Context(), User{ID: uid, CompanyID: "C1", Role: "cfo"}, id, mlapi.ChatRequest{Question: "Какие подробности?"})
	if err != nil || res.Response.Answer == "" {
		t.Fatalf("answer=%+v err=%v", res, err)
	}
}

func TestCollectionFulltextRefreshKeepsOriginalSnapshot(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Подборка")
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	ref := fmt.Sprintf("news:%d", p.news)
	before := collectionSnapshot{Sources: map[string]mlapi.CollectionSource{ref: {Ref: ref, Kind: "news", NewsID: p.news, StoryID: p.story, Text: "Первоначальный анонс"}}}
	raw, _ := json.Marshal(before)
	var turn collectionSnapshot
	json.Unmarshal(raw, &turn)
	if err := f.srv.hydrateCollection(t.Context(), User{CompanyID: "C1", Role: "cfo"}, &turn); err != nil {
		t.Fatal(err)
	}
	if before.Sources[ref].Text != "Первоначальный анонс" || turn.Sources[ref].ContentScope != "full" || len(turn.Sources[ref].Text) < 500 {
		t.Fatal("turn hydration lost fulltext or mutated original snapshot")
	}
}

func TestFulltextContinuesAfterCallerLeaves(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Долгая загрузка")
	started, release := make(chan struct{}), make(chan struct{})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		close(started)
		<-release
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<article><p>%s</p></article>", strings.Repeat("Полная статья о требованиях к расчётам. ", 40))
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("alf-test", netip.MustParseAddrPort(u.Host))
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := f.srv.fulltextNews(ctx, p.news, run{}); done <- err }()
	<-started
	cancel()
	if err := <-done; err != context.Canceled {
		t.Fatalf("leave=%v", err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		n, err := f.srv.toolNews(t.Context(), p.news)
		if err == nil && n.ContentScope == "full" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("download was not persisted after the caller left")
}

func TestFulltextPersistedSharedAndSourceEvidence(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Новые правила")
	var requests atomic.Int32
	tail := "В конце статьи: исключение действует до 31 декабря для импортёров."
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<html><title>Новые правила</title><article><p>%s</p><p>%s</p></article></html>", strings.Repeat("Подробные условия публикации и сведения для компаний. ", 180), tail)
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("alf-test", netip.MustParseAddrPort(u.Host))
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE agent_runs SET news_id=$2 WHERE id=$1`, f.run, p.news); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			n, err := f.srv.fulltextNews(t.Context(), p.news, run{CompanyID: "C1", Role: "cfo"})
			if err != nil || n.ContentScope != "full" || n.ContentOrigin != "web" || !strings.Contains(n.Body, tail) {
				t.Errorf("fulltext scope=%s origin=%s tail=%t err=%v", n.ContentScope, n.ContentOrigin, strings.Contains(n.Body, tail), err)
			}
		})
	}
	wg.Wait()
	code, raw := toolGet(t, f.srv.ToolsHandler(), f.srv.runToken(f.run), "news_fulltext?url=http://127.0.0.1/")
	var n mlapi.ToolNews
	if code != 200 || json.Unmarshal([]byte(raw), &n) != nil || !strings.Contains(n.Body, tail) {
		t.Fatalf("tool=%d %.300s", code, raw)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests=%d, want persistent shared cache", requests.Load())
	}
	features, _, err := f.srv.companyFeatures(t.Context(), "C1")
	if err != nil {
		t.Fatal(err)
	}
	sources, err := f.srv.resolve(t.Context(), []string{fmt.Sprintf("news:%d", p.news)}, features, "cfo")
	if err != nil || !strings.Contains(sources[n.Ref].Text, tail) {
		t.Fatalf("resolved source lost article tail: %v", err)
	}
}

func TestFulltextRestrictedRetainsEvidenceAndCooldown(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Закрытая публикация")
	var requests atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		http.Error(w, "subscription", 403)
	}))
	defer web.Close()
	u, _ := url.Parse(web.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("alf-test", netip.MustParseAddrPort(u.Host))
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2 WHERE id=$1`, p.news, web.URL+"/closed"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		n, err := f.srv.fulltextNews(t.Context(), p.news, run{})
		if err != nil || n.ContentStatus != "restricted" || n.Body != "Текст реального тестового источника" || n.ContentScope == "full" {
			t.Fatalf("n=%+v err=%v", n, err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("restricted source fetched %d times", requests.Load())
	}
}

func TestFulltextManualNeverFetchesAndHonorsScope(t *testing.T) {
	f := newFixture(t)
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", `{"text":"Изменились наши условия поставок","request_id":"fulltext-manual"}`, cookie)
	var it feedItem
	if code != 201 || json.Unmarshal([]byte(raw), &it) != nil {
		t.Fatalf("manual=%d %s", code, raw)
	}
	n, err := f.srv.fulltextNews(t.Context(), it.NewsID, run{CompanyID: "C1", Role: "cfo"})
	if err != nil || n.ContentOrigin != "user" || n.ContentReason != "user_unverified" {
		t.Fatalf("manual=%+v err=%v", n, err)
	}
	if _, err := f.srv.fulltextNews(t.Context(), it.NewsID, run{CompanyID: "C2", Role: "cfo"}); err == nil {
		t.Fatal("foreign manual material accessible")
	}
}
