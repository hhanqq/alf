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

func previewFixture(t *testing.T) (fixture, researchFixturePublication, *http.Cookie, string) {
	t.Helper()
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Банк сохранил ставку 16%")
	_, err := f.pool.Exec(t.Context(), `UPDATE news SET summary='',content_scope='full',content_status='available',body='Банк сохранил ставку 16%. Следующее заседание запланировано.' WHERE id=$1`, p.news)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(t.Context(), `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C1','cfo',$1,$2,0.8,'{}')`, p.story, p.news)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.srv.Close(context.Background()) })
	return f, p, &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}, fmt.Sprintf("/api/stories/%d/preview", p.story)
}

func goodPreview() mlapi.CardPreviewResponse {
	return mlapi.CardPreviewResponse{Status: "ready", Summary: "Следующее заседание запланировано.", Quotes: []string{"Следующее заседание запланировано."}, Model: "test", PromptVersion: mlapi.CardPreviewPromptVersion}
}

func waitPreview(t *testing.T, f fixture, path string, cookie *http.Cookie, want string) cardPreviewView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		code, raw := call(t, f.srv.Handler(), "GET", path, "", "", cookie)
		var v cardPreviewView
		if code != 200 || json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatalf("preview=%d %s", code, raw)
		}
		if v.Status == want {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("preview never became %s", want)
	return cardPreviewView{}
}

func TestCardPreviewCacheScopeContentAndNoInsight(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	var calls atomic.Int32
	requests := make(chan mlapi.CardPreviewRequest, 1)
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/preview" {
			t.Errorf("unexpected ML path %s", r.URL.Path)
		}
		var sent mlapi.CardPreviewRequest
		json.NewDecoder(r.Body).Decode(&sent)
		if sent.MaxChars != 140 || sent.News.ID != p.news || sent.News.Enrichment != nil || sent.News.Body == "" {
			t.Errorf("invalid request %+v", sent)
		}
		code, raw := call(t, f.srv.ToolsHandler(), "POST", "/internal/tools/preview/log_step", sent.Tools.Token, `{"kind":"llm","title":"Пересказ","model":"test","tokens_in":10,"tokens_out":5,"cost_rub":0.01}`, nil)
		if code != 204 {
			t.Errorf("preview usage log %d %s", code, raw)
		}
		requests <- sent
		writeJSON(w, goodPreview())
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	if code, raw := call(t, f.srv.Handler(), "GET", path, "", "", cookie); code != 200 || !strings.Contains(raw, `"status":"missing"`) {
		t.Fatalf("missing %d %s", code, raw)
	}
	for i := 0; i < 12; i++ {
		code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", cookie)
		if code != 200 && code != 202 {
			t.Fatalf("post %d %s", code, raw)
		}
	}
	v := waitPreview(t, f, path, cookie, "ready")
	if v.Summary != goodPreview().Summary || calls.Load() != 1 {
		t.Fatalf("cache %+v calls=%d", v, calls.Load())
	}
	sent := <-requests
	var snapshot mlapi.ToolNews
	var output mlapi.CardPreviewResponse
	var rawSnapshot, rawOutput []byte
	var hash string
	if err := f.pool.QueryRow(t.Context(), `SELECT content_hash,source_snapshot,output FROM news_card_previews WHERE news_id=$1`, p.news).Scan(&hash, &rawSnapshot, &rawOutput); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(rawSnapshot, &snapshot)
	json.Unmarshal(rawOutput, &output)
	if hash != sent.News.ContentHash || snapshot.ContentHash != hash || snapshot.Body != sent.News.Body || len(output.Quotes) != 1 {
		t.Fatalf("wrong snapshot %s %+v %+v", hash, snapshot, output)
	}
	// Fresh Server sees persistent cache without an ML call.
	reloaded := New(f.srv.cfg, f.pool, f.srv.ml, nil, f.srv.log)
	code, raw := call(t, reloaded.Handler(), "GET", path, "", "", cookie)
	reloaded.Close(context.Background())
	if code != 200 || !strings.Contains(raw, `"status":"ready"`) {
		t.Fatalf("reload %d %s", code, raw)
	}
	// Purpose-separated logging token cannot read any company or source tool.
	code, _ = call(t, f.srv.ToolsHandler(), "GET", "/internal/tools/company_profile", sent.Tools.Token, "", nil)
	if code != 401 {
		t.Fatalf("preview token grants profile: %d", code)
	}
	code, _ = call(t, f.srv.ToolsHandler(), "GET", "/internal/tools/news_fulltext", sent.Tools.Token, "", nil)
	if code != 401 {
		t.Fatalf("preview token grants scraping: %d", code)
	}
	var logged int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM llm_usage WHERE run_id=$1 AND model='test' AND cost_rub=0.01`, sent.RunID).Scan(&logged)
	if logged != 1 {
		t.Fatalf("usage not accounted: %d", logged)
	}
	var insights, web int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM insights`).Scan(&insights)
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM web_requests`).Scan(&web)
	if insights != 0 || web != 0 {
		t.Fatalf("unintended insight=%d web=%d", insights, web)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET body=body||' Источник обновлён.' WHERE id=$1`, p.news); err != nil {
		t.Fatal(err)
	}
	code, raw = call(t, f.srv.Handler(), "GET", path, "", "", cookie)
	if code != 200 || !strings.Contains(raw, `"status":"missing"`) {
		t.Fatalf("stale cache %d %s", code, raw)
	}
}

func TestCardPreviewConcurrentRolesAndFailureRetry(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	if _, err := f.pool.Exec(t.Context(), `WITH added_user AS (INSERT INTO users(login,display_name,role,company_id) VALUES('c1_ceo','CEO','ceo','C1') RETURNING id)
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) SELECT company_id,'ceo',story_id,news_id,score,score_breakdown FROM feed_items WHERE story_id=$1`, p.story); err != nil {
		t.Fatal(err)
	}
	other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_ceo")}
	var calls atomic.Int32
	unblock := make(chan struct{})
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			<-unblock
			http.Error(w, "private upstream diagnostics", 502)
			return
		}
		writeJSON(w, goodPreview())
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Go(func() {
			c := cookie
			if i%2 == 0 {
				c = other
			}
			code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", c)
			if code != 202 {
				t.Errorf("concurrent %d %s", code, raw)
			}
		})
	}
	wg.Wait()
	close(unblock)
	waitPreview(t, f, path, cookie, "error")
	if calls.Load() != 1 {
		t.Fatalf("dedupe failed: %d", calls.Load())
	}
	for i := 0; i < 3; i++ {
		code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", cookie)
		if code != 200 || strings.Contains(raw, "private") {
			t.Fatalf("safe error %d %s", code, raw)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("automatic paid retry")
	}
	call(t, f.srv.Handler(), "POST", path, "", `{"retry":true}`, cookie)
	waitPreview(t, f, path, cookie, "ready")
	if calls.Load() != 2 {
		t.Fatalf("explicit retry calls %d", calls.Load())
	}
}

func TestCardPreviewRestartRecoveryAndPrivateManual(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	n, err := f.srv.toolNews(t.Context(), p.news)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(n)
	_, err = f.pool.Exec(t.Context(), `INSERT INTO news_card_previews(news_id,content_hash,max_chars,prompt_version,status,source_snapshot,attempt,lease_until)
 VALUES($1,$2,140,$3,'pending',$4,'old-process',now()+interval '3 minutes')`, n.ID, n.ContentHash, mlapi.CardPreviewPromptVersion, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.srv.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitPreview(t, f, path, cookie, "error")
	noFeed := addResearchPublication(t, f, "rbc", "Публикация другой ленты")
	for _, method := range []string{"GET", "POST"} {
		code, _ := call(t, f.srv.Handler(), method, fmt.Sprintf("/api/stories/%d/preview", noFeed.story), "", "{}", cookie)
		if code != 404 {
			t.Fatalf("foreign story %s=%d", method, code)
		}
	}
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", `{"text":"Конфиденциальные сведения пользователя о договоре.","request_id":"preview-manual"}`, cookie)
	if code != 201 {
		t.Fatalf("manual %d %s", code, raw)
	}
	var item feedItem
	json.Unmarshal([]byte(raw), &item)
	manualPath := fmt.Sprintf("/api/stories/%d/preview", item.StoryID)
	code, raw = call(t, f.srv.Handler(), "POST", manualPath, "", "{}", cookie)
	if code != 200 || !strings.Contains(raw, `"status":"insufficient"`) {
		t.Fatalf("manual preview %d %s", code, raw)
	}
	if _, err = f.pool.Exec(t.Context(), `WITH added_user AS (INSERT INTO users(login,display_name,role,company_id) VALUES('c2_cfo','CFO2','cfo','C2') RETURNING id)
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C2','cfo',$1,$2,0.8,'{}')`, item.StoryID, item.NewsID); err != nil {
		t.Fatal(err)
	}
	foreign := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c2_cfo")}
	code, _ = call(t, f.srv.Handler(), "POST", manualPath, "", "{}", foreign)
	if code != 404 {
		t.Fatalf("manual leaks through forged feed: %d", code)
	}
	var count int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM news_card_previews WHERE news_id=$1`, item.NewsID).Scan(&count)
	code, raw = call(t, f.srv.Handler(), "POST", manualPath, "", `{"retry":true}`, cookie)
	if code != 200 || !strings.Contains(raw, `"status":"insufficient"`) {
		t.Fatalf("manual retry %d %s", code, raw)
	}
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM news_card_previews WHERE news_id=$1`, item.NewsID).Scan(&count)
	if count != 0 {
		t.Fatal("private manual cached globally")
	}
}

func TestValidateCardPreview(t *testing.T) {
	n := mlapi.ToolNews{NewsContent: mlapi.NewsContent{ContentScope: "full"}, Title: "Банк сохранил ставку 16%", Body: "Банк сохранил ставку 16%. Следующее заседание запланировано."}
	if err := validateCardPreview(goodPreview(), n); err != nil {
		t.Fatal(err)
	}
	for _, summary := range []string{"", strings.Repeat("я", 140) + ".", "Банк сохранил ставку…", "Банк сохранил ставку...", "Банк сохранил ставку", "Ставка 17%.", "См. https://bank.ru.", "Строка\nтекста.", "Первое. Второе. Третье.", "Источник bank.ru."} {
		out := goodPreview()
		out.Summary = summary
		if err := validateCardPreview(out, n); err == nil {
			t.Errorf("accepted invalid %q", summary)
		}
	}
	out := goodPreview()
	out.Quotes = []string{"Несуществующая цитата"}
	if validateCardPreview(out, n) == nil {
		t.Fatal("accepted fabricated quote")
	}
	n.ContentScope = "snippet"
	if validateCardPreview(goodPreview(), n) == nil {
		t.Fatal("partial source presented as full")
	}
	out = goodPreview()
	out.Summary = "По фрагменту: банк оставил ставку 16%."
	if err := validateCardPreview(out, n); err != nil {
		t.Fatal(err)
	}
}

func TestCardPreviewRejectsMalformedMLAndRetainsReadSnapshot(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	var mu sync.Mutex
	response := goodPreview()
	var mutate bool
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		out, change := response, mutate
		mu.Unlock()
		if change {
			if _, err := f.pool.Exec(r.Context(), `UPDATE news SET body=body||' Позднее уточнение.' WHERE id=$1`, p.news); err != nil {
				t.Error(err)
			}
		}
		writeJSON(w, out)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	for i, summary := range []string{strings.Repeat("я", 140) + ".", "Банк оставил ставку…", "Банк оставил ставку", "Банк оставил ставку 99%."} {
		mu.Lock()
		response = goodPreview()
		response.Summary = summary
		mu.Unlock()
		if _, err := f.pool.Exec(t.Context(), `UPDATE news SET body='Банк сохранил ставку 16%. Следующее заседание запланировано. '||$2 WHERE id=$1`, p.news, fmt.Sprintf("Новый снимок %d", i)); err != nil {
			t.Fatal(err)
		}
		code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", cookie)
		if code != 202 {
			t.Fatalf("post invalid %d %s", code, raw)
		}
		v := waitPreview(t, f, path, cookie, "error")
		if v.Summary != "" {
			t.Fatal("invalid output exposed")
		}
	}
	mu.Lock()
	response = goodPreview()
	mutate = true
	mu.Unlock()
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET body='Банк сохранил ставку 16%. Следующее заседание запланировано. Текст перед чтением.' WHERE id=$1`, p.news); err != nil {
		t.Fatal(err)
	}
	n, err := f.srv.toolNews(t.Context(), p.news)
	if err != nil {
		t.Fatal(err)
	}
	code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", cookie)
	if code != 202 {
		t.Fatalf("post snapshot %d %s", code, raw)
	}
	deadline := time.Now().Add(5 * time.Second)
	var state string
	var stored []byte
	for time.Now().Before(deadline) {
		err = f.pool.QueryRow(t.Context(), `SELECT status,source_snapshot FROM news_card_previews WHERE news_id=$1 AND content_hash=$2`, p.news, n.ContentHash).Scan(&state, &stored)
		if err != nil {
			t.Fatal(err)
		}
		if state == "ready" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	var actual mlapi.ToolNews
	json.Unmarshal(stored, &actual)
	if state != "ready" || actual.ContentHash != n.ContentHash || actual.Body != n.Body {
		t.Fatalf("snapshot mutated: %s %+v", state, actual)
	}
	waitPreview(t, f, path, cookie, "missing")
}

func TestCardPreviewTitleOnlySkipsMLAndPersistsInsufficient(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary=title,body='',content_scope='unknown',content_status='unavailable' WHERE id=$1`, p.news); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "must not call ML", 500) }))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	for _, body := range []string{"{}", `{"retry":true}`} {
		code, raw := call(t, f.srv.Handler(), "POST", path, "", body, cookie)
		var v cardPreviewView
		json.Unmarshal([]byte(raw), &v)
		if code != 200 || v.Status != "insufficient" || v.Reason != "title_only" {
			t.Fatalf("title only %d %s", code, raw)
		}
	}
	v := waitPreview(t, f, path, cookie, "insufficient")
	if v.Reason != "title_only" || calls.Load() != 0 {
		t.Fatalf("title-only state %+v ML=%d", v, calls.Load())
	}
	var cached int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM news_card_previews WHERE news_id=$1 AND status='insufficient'`, p.news).Scan(&cached)
	if cached != 1 {
		t.Fatalf("title-only cache=%d", cached)
	}
}

func TestCardPreviewSnapshotsHydratedSourceBeforeGeneration(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary=title,body='',url=$2,content_scope='unknown',content_status='unavailable' WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	before, err := f.srv.toolNews(t.Context(), p.news)
	if err != nil {
		t.Fatal(err)
	}
	requests := make(chan mlapi.CardPreviewRequest, 1)
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.CardPreviewRequest
		json.NewDecoder(r.Body).Decode(&req)
		requests <- req
		out := goodPreview()
		out.Summary = "Банк России объявил о новых требованиях к проверке платежей."
		out.Quotes = []string{"Банк России объявил о новых требованиях к проверке платежей."}
		writeJSON(w, out)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	code, raw := call(t, f.srv.Handler(), "POST", path, "", "{}", cookie)
	if code != 202 {
		t.Fatalf("hydration post %d %s", code, raw)
	}
	waitPreview(t, f, path, cookie, "ready")
	req := <-requests
	if req.News.ContentHash == before.ContentHash || req.News.Body == "" || req.News.ContentScope != "full" || req.News.Enrichment != nil {
		t.Fatalf("ML saw stale source %+v", req.News)
	}
	var hash string
	var snapshot []byte
	if err = f.pool.QueryRow(t.Context(), `SELECT content_hash,source_snapshot FROM news_card_previews WHERE news_id=$1 AND status='ready'`, p.news).Scan(&hash, &snapshot); err != nil {
		t.Fatal(err)
	}
	var stored mlapi.ToolNews
	json.Unmarshal(snapshot, &stored)
	if hash != req.News.ContentHash || stored.ContentHash != hash || stored.Body != req.News.Body {
		t.Fatalf("wrong hydrated snapshot %s %+v", hash, stored)
	}
}

func TestUsefulRSSDescription(t *testing.T) {
	for _, tc := range []struct{ title, summary, want string }{
		{"Банк сохранил ставку", "", ""},
		{"Банк сохранил ставку", "БАНК сохранил ставку!!!", ""},
		{"Банк сохранил ставку", "<p>Банк  сохранил ставку!</p> <p>Следующее&nbsp;заседание запланировано.</p>", "Следующее заседание запланировано."},
		{"Банк сохранил ставку", "Банк сохранил ставку. Банк сохранил ставку! Подробности решения опубликованы.", "Банк сохранил ставку! Подробности решения опубликованы."},
		{"Банк сохранил ставку", "  Содержательное\nописание  решения. ", "Содержательное описание решения."},
		{"Заголовок", "...", ""},
	} {
		if got := usefulRSSDescription(tc.title, tc.summary); got != tc.want {
			t.Errorf("description(%q,%q)=%q want=%q", tc.title, tc.summary, got, tc.want)
		}
	}
}

func TestCardPreviewNativeRSSPrecedesCacheWithoutMLOrFetch(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	var modelCalls, fetchCalls atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fetchCalls.Add(1); http.Error(w, "must not fetch", 500) }))
	defer source.Close()
	parsed, _ := url.Parse(source.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("preview-test", netip.MustParseAddrPort(parsed.Host))
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modelCalls.Add(1)
		http.Error(w, "must not call ML", 500)
	}))
	defer model.Close()
	f.srv.ml = mlapi.NewClient(model.URL)
	native := "Следующее заседание запланировано. " + strings.Repeat("Существенные подробности решения сохранены в исходном описании. ", 4)
	native = strings.TrimSpace(native)
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary=title||'. '||$2,body='',content_scope='unknown',url=$3 WHERE id=$1`, p.news, native, source.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	n, err := f.srv.toolNews(t.Context(), p.news)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(n)
	if _, err = f.pool.Exec(t.Context(), `INSERT INTO news_card_previews(news_id,content_hash,max_chars,prompt_version,status,summary,source_snapshot,attempt) VALUES($1,$2,140,'card-preview-v1','ready','Старый повтор заголовка.',$3,'legacy')`, n.ID, n.ContentHash, snapshot); err != nil {
		t.Fatal(err)
	}
	for _, req := range []struct{ method, body string }{{"GET", ""}, {"POST", "{}"}, {"POST", `{"retry":true}`}} {
		code, raw := call(t, f.srv.Handler(), req.method, path, "", req.body, cookie)
		var v cardPreviewView
		json.Unmarshal([]byte(raw), &v)
		if code != 200 || v.Status != "ready" || v.Origin != "rss" || v.Version != "rss-description-v1" || v.Summary != native || len([]rune(v.Summary)) <= 140 {
			t.Fatalf("native %d %s", code, raw)
		}
	}
	if modelCalls.Load() != 0 || fetchCalls.Load() != 0 {
		t.Fatalf("native RSS incurred model=%d fetch=%d", modelCalls.Load(), fetchCalls.Load())
	}
	var cached int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM news_card_previews WHERE news_id=$1`, p.news).Scan(&cached)
	if cached != 1 {
		t.Fatalf("native mutated/generated cache: %d", cached)
	}
}

func TestCardPreviewOldAIVersionIsNotServed(t *testing.T) {
	f, p, cookie, path := previewFixture(t)
	n, err := f.srv.toolNews(t.Context(), p.news)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(n)
	if _, err = f.pool.Exec(t.Context(), `INSERT INTO news_card_previews(news_id,content_hash,max_chars,prompt_version,status,summary,source_snapshot,attempt) VALUES($1,$2,140,'card-preview-v1','ready','Старый повтор заголовка.',$3,'legacy')`, n.ID, n.ContentHash, snapshot); err != nil {
		t.Fatal(err)
	}
	code, raw := call(t, f.srv.Handler(), "GET", path, "", "", cookie)
	var v cardPreviewView
	json.Unmarshal([]byte(raw), &v)
	if code != 200 || v.Status != "missing" || v.Origin != "ai" || v.Version != "card-preview-v2" || v.Summary != "" {
		t.Fatalf("legacy AI served: %d %s", code, raw)
	}
}
