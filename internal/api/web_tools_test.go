package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"alf/internal/mlapi"
	"alf/internal/websearch"
)

// fakeSearch — провайдер поиска для тестов: запоминает запросы и отдаёт заданную выдачу.
type fakeSearch struct {
	mu      sync.Mutex
	queries []websearch.Query
	results []websearch.Result
	err     error
}

func (f *fakeSearch) Search(_ context.Context, q websearch.Query) ([]websearch.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	return f.results, f.err
}

// pageServer — «сайт» публикаций на 127.0.0.1. Загрузчик разрешает только его адрес, остальное проверяется как в работе.
func pageServer(t *testing.T) (*httptest.Server, *websearch.Fetcher) {
	t.Helper()
	body := strings.Repeat("Банк России объявил о новых требованиях к проверке платежей. ", 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head><title>Новые требования %s</title><meta property="article:published_time" content="2026-10-24T09:00:00Z"></head><body><article><p>%s</p></article></body></html>`, r.URL.Path, body)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return srv, websearch.NewFetcher("alf-test", netip.MustParseAddrPort(u.Host))
}

func toolGet(t *testing.T, h http.Handler, token, path string) (int, string) {
	t.Helper()
	return call(t, h, "GET", "/internal/tools/"+path, token, "", nil)
}

func TestWebToolsDisabled(t *testing.T) {
	f := newFixture(t)
	token := f.srv.runToken(f.run)
	for _, path := range []string{"web_search?q=ключевая+ставка", "fetch_page?url=https://example.com/"} {
		if code, raw := toolGet(t, f.srv.ToolsHandler(), token, path); code != http.StatusServiceUnavailable {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
	}
}

func TestWebSearchTool(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	search := &fakeSearch{results: []websearch.Result{{URL: "https://www.cbr.ru/press/1", Title: "Решение", Snippet: "Совет директоров", Source: "cbr.ru"}}}
	_, fetcher := pageServer(t)
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	h, token := f.srv.ToolsHandler(), f.srv.runToken(f.run)

	code, raw := toolGet(t, h, token, "web_search?q="+url.QueryEscape("  ключевая   ставка ЦБ ")+"&period=7d")
	if code != 200 {
		t.Fatalf("search=%d %s", code, raw)
	}
	var results []webResult
	json.Unmarshal([]byte(raw), &results)
	if len(results) != 1 || results[0].URL != "https://www.cbr.ru/press/1" || !strings.HasPrefix(results[0].Ref, "web:") ||
		search.queries[0].Text != "ключевая ставка ЦБ" || search.queries[0].Period != "week" {
		t.Fatalf("results=%+v queries=%+v", results, search.queries)
	}
	var logged, args string
	f.pool.QueryRow(ctx, `SELECT query||'|'||period||'|'||status FROM web_requests WHERE run_id=$1`, f.run).Scan(&logged)
	f.pool.QueryRow(ctx, `SELECT args::text FROM agent_steps WHERE run_id=$1 AND tool='web_search'`, f.run).Scan(&args)
	if logged != "ключевая ставка ЦБ|week|ok" || !strings.Contains(args, "ставка") {
		t.Fatalf("journal %q, step args %q", logged, args)
	}

	for _, path := range []string{"web_search?q=ab", "web_search?q=" + strings.Repeat("я", 301), "web_search?q=ставка&period=decade", "web_search?q=" + url.QueryEscape("ставка\x00")} {
		if code, raw := toolGet(t, h, token, path); code != 400 {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
	}
	if code, _ := toolGet(t, h, "", "web_search?q=ставка"); code != 401 {
		t.Fatalf("anonymous=%d", code)
	}

	search.err = fmt.Errorf("%w: test", websearch.ErrLimited)
	if code, raw := toolGet(t, h, token, "web_search?q=ставка"); code != http.StatusTooManyRequests {
		t.Fatalf("limit=%d %s", code, raw)
	}
	search.err = fmt.Errorf("%w: test", websearch.ErrUnavailable)
	if code, raw := toolGet(t, h, token, "web_search?q=ставка"); code != http.StatusBadGateway {
		t.Fatalf("unavailable=%d %s", code, raw)
	}
	var statuses string
	f.pool.QueryRow(ctx, `SELECT string_agg(status,',' ORDER BY id) FROM web_requests WHERE run_id=$1`, f.run).Scan(&statuses)
	if statuses != "ok,limit,error" {
		t.Fatalf("statuses %s", statuses)
	}
	search.err = nil
	for range maxRunSearches - 3 {
		toolGet(t, h, token, "web_search?q=ставка")
	}
	if code, raw := toolGet(t, h, token, "web_search?q=ставка"); code != http.StatusTooManyRequests {
		t.Fatalf("run quota=%d %s", code, raw)
	}
}

func TestFetchPageTool(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	pages, fetcher := pageServer(t)
	search := &fakeSearch{results: []websearch.Result{
		{URL: pages.URL + "/article", Title: "Статья", Source: "127.0.0.1"},
		{URL: "http://169.254.169.254/latest/meta-data/", Title: "Metadata"},
		{URL: "http://10.0.0.1/admin", Title: "Внутренний"},
	}}
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	h, token := f.srv.ToolsHandler(), f.srv.runToken(f.run)
	var researchID int64
	err := f.pool.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,request_id,query,run_id) VALUES('C1','cfo','fetch-1','Ссылка https://example.org/user-link. и описание',$1) RETURNING id`, f.run).Scan(&researchID)
	if err != nil {
		t.Fatal(err)
	}

	// Ссылки нет в выдаче запуска: загрузка по произвольному адресу запрещена.
	if code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(pages.URL+"/article")); code != 400 {
		t.Fatalf("unknown url=%d %s", code, raw)
	}
	if code, raw := toolGet(t, h, token, "web_search?q=требования"); code != 200 {
		t.Fatalf("search=%d %s", code, raw)
	}
	for _, link := range []string{"http://169.254.169.254/latest/meta-data/", "http://10.0.0.1/admin", "http://127.0.0.1/", "file:///etc/passwd"} {
		if code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(link)); code != 400 {
			t.Fatalf("%s: %d %s", link, code, raw)
		}
	}
	code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(pages.URL+"/article"))
	if code != 200 {
		t.Fatalf("fetch=%d %s", code, raw)
	}
	var page webPage
	json.Unmarshal([]byte(raw), &page)
	if page.ContentScope != "full" || !strings.Contains(page.Text, "проверке платежей") || page.Title != "Новые требования /article" ||
		page.Ref != webRef(pages.URL+"/article") || page.PublishedAt.IsZero() || page.FetchedAt.IsZero() {
		t.Fatalf("page %+v", page)
	}
	var status string
	f.pool.QueryRow(ctx, `SELECT status FROM research_sessions WHERE id=$1`, researchID).Scan(&status)
	if status != "checking" {
		t.Fatalf("session status %s", status)
	}
	var blocked int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM web_requests WHERE run_id=$1 AND kind='fetch' AND status='blocked'`, f.run).Scan(&blocked)
	if blocked != 2 {
		t.Fatalf("blocked fetches logged %d", blocked)
	}
	known, err := f.srv.runWebURLs(ctx, f.run)
	if err != nil || !known["https://example.org/user-link"] {
		t.Fatalf("user link not allowed: %v %v", known, err)
	}
}

// webML — ML, который ищет в вебе через Tool API и возвращает кандидатов; respond строит ответ по выдаче.
func webML(t *testing.T, query string, respond func(results []webResult) mlapi.ResearchResponse) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ResearchRequest
		json.NewDecoder(r.Body).Decode(&req)
		if !req.WebSearch {
			t.Error("web_search flag not set")
		}
		get, _ := http.NewRequest("GET", req.Tools.BaseURL+"/web_search?q="+url.QueryEscape(query), nil)
		get.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		var results []webResult
		if resp, err := http.DefaultClient.Do(get); err == nil {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			json.Unmarshal(raw, &results)
		}
		json.NewEncoder(w).Encode(respond(results))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResearchWebCandidates(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	pages, fetcher := pageServer(t)
	known := addResearchPublication(t, f, "rbc", "Публикация уже есть в ленте")
	var knownURL string
	f.pool.QueryRow(ctx, `SELECT url FROM news WHERE id=$1`, known.news).Scan(&knownURL)
	search := &fakeSearch{results: []websearch.Result{
		{URL: pages.URL + "/new?utm_source=x", Title: "Новые требования", Snippet: "Фрагмент выдачи", Source: "127.0.0.1", PublishedAt: time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)},
		{URL: knownURL, Title: "Та же публикация", Source: "example.com"},
		{URL: pages.URL + "/other", Title: "Другое событие", Source: "127.0.0.1"},
	}}
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	tools := httptest.NewServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	ml := webML(t, "требования к проверке платежей", func(results []webResult) mlapi.ResearchResponse {
		return mlapi.ResearchResponse{Outcome: mlapi.OutcomeAmbiguous, WebCandidates: []mlapi.WebCandidate{
			{URL: pages.URL + "/new", Verdict: "match", Reason: "Дата и организация\x07 совпадают"},
			{URL: "https://evil.example/forged", Verdict: "match", Reason: "не из выдачи"},
			{URL: knownURL, Verdict: "related", Reason: "Похожее событие"},
			{URL: pages.URL + "/other", Verdict: "bogus", Reason: "неверный вердикт"},
		}}
	})
	f.srv.ml = mlapi.NewClient(ml.URL)
	body := `{"query":"Слышал, что банки ужесточили проверку платежей","question":"Что это значит для нас?","request_id":"research-web-1"}`
	code, raw := call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 {
		t.Fatalf("research=%d %s", code, raw)
	}
	var view researchView
	json.Unmarshal([]byte(raw), &view)
	if view.Status != "ambiguous" || view.SearchScope != "web" || view.Outcome != "ambiguous" || !view.Ambiguous || len(view.WebCandidates) != 2 {
		t.Fatalf("view=%+v", view)
	}
	first, second := view.WebCandidates[0], view.WebCandidates[1]
	if first.Title != "Новые требования" || first.Reason != "Дата и организация совпадают" || first.ContentScope != "snippet" || first.StoryID != 0 ||
		second.StoryID != known.story || second.Verdict != "related" {
		t.Fatalf("candidates=%+v", view.WebCandidates)
	}
	if search.queries[0].Text != "требования к проверке платежей" {
		t.Fatalf("query sent to provider %+v", search.queries)
	}

	selectPath := fmt.Sprintf("/api/news/research/%d/select", view.ID)
	for _, forged := range []string{`{"url":"https://evil.example/forged"}`, `{"url":"http://169.254.169.254/"}`, `{"candidate":5}`, `{"candidate":-1}`, `{}`} {
		if code, raw := call(t, f.srv.Handler(), "POST", selectPath, "", forged, cookie); code != 400 {
			t.Fatalf("%s: %d %s", forged, code, raw)
		}
	}
	var before int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM news`).Scan(&before)
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", `{"candidate":0}`, cookie)
	if code != 200 || !strings.Contains(raw, "Что это значит для нас?") {
		t.Fatalf("select=%d %s", code, raw)
	}
	var selected struct{ Item feedItem }
	json.Unmarshal([]byte(raw), &selected)
	var source, scope, site, status, newsURL string
	var published *time.Time
	var bodyLen int
	f.pool.QueryRow(ctx, `SELECT source_id,content_scope,site,status,url,published_at,length(coalesce(body,'')) FROM news WHERE id=$1`, selected.Item.NewsID).
		Scan(&source, &scope, &site, &status, &newsURL, &published, &bodyLen)
	if source != "web" || scope != "full" || site != "127.0.0.1" || status != "enriched" || newsURL != strings.Replace(pages.URL, "http://", "https://", 1)+"/new" ||
		published == nil || !published.Equal(time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)) || bodyLen < 500 || selected.Item.Source != "127.0.0.1" {
		t.Fatalf("stored web news %s %s %s %s %s %v %d item=%+v", source, scope, site, status, newsURL, published, bodyLen, selected.Item)
	}
	var feedScore float64
	if err := f.pool.QueryRow(ctx, `SELECT score FROM feed_items WHERE company_id='C1' AND user_role='cfo' AND story_id=$1`, selected.Item.StoryID).Scan(&feedScore); err != nil || feedScore != 0 {
		t.Fatalf("feed item %v %v", feedScore, err)
	}
	// Повторный выбор той же ссылки (по адресу, с другой меткой) не создаёт дубль.
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", fmt.Sprintf(`{"url":%q}`, pages.URL+"/new"), cookie)
	if code != 200 || !strings.Contains(raw, fmt.Sprintf(`"story_id":%d`, selected.Item.StoryID)) {
		t.Fatalf("reselect=%d %s", code, raw)
	}
	// Ссылка уже в корпусе: используется существующий сюжет.
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", `{"candidate":1}`, cookie)
	if code != 200 || !strings.Contains(raw, fmt.Sprintf(`"story_id":%d`, known.story)) {
		t.Fatalf("known=%d %s", code, raw)
	}
	var after int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM news`).Scan(&after)
	if after != before+1 {
		t.Fatalf("news %d -> %d", before, after)
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id) VALUES('web_other','CFO','cfo','C2')`)
	if err != nil {
		t.Fatal(err)
	}
	other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "web_other")}
	if code, raw := call(t, f.srv.Handler(), "POST", selectPath, "", `{"candidate":0}`, other); code != 404 {
		t.Fatalf("other company select=%d %s", code, raw)
	}
	// Восстановление поиска: стадия, варианты и выбор.
	restored, err := f.srv.researchView(ctx, User{CompanyID: "C1", Role: "cfo"}, view.ID)
	if err != nil || restored.SelectedStoryID != known.story || restored.WebCandidates[0].StoryID != selected.Item.StoryID {
		t.Fatalf("restored %+v %v", restored, err)
	}
}

func TestResearchWebOutcomes(t *testing.T) {
	pages, fetcher := pageServer(t)
	for _, test := range []struct {
		name      string
		searchErr error
		response  func([]webResult) mlapi.ResearchResponse
		status    string
		scope     string
		reason    string
	}{
		{"confirmed", nil, func(r []webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Outcome: "confirmed", WebCandidates: []mlapi.WebCandidate{{URL: r[0].URL, Verdict: "match"}}}
		}, "ready", "web", ""},
		{"forged_primary", nil, func(r []webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Outcome: "confirmed", WebCandidates: []mlapi.WebCandidate{{URL: "https://forged.example/", Verdict: "match"}, {URL: r[0].URL, Verdict: "match"}}}
		}, "ambiguous", "web", ""},
		{"not_confirmed", nil, func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Outcome: "not_confirmed"}
		}, "not_confirmed", "web", ""},
		{"provider_limit", fmt.Errorf("%w: test", websearch.ErrLimited), func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Outcome: "not_confirmed"}
		}, "error", "corpus", "search_limit"},
		{"provider_down", fmt.Errorf("%w: test", websearch.ErrUnavailable), func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Matches: []mlapi.ResearchMatch{}}
		}, "error", "corpus", "search_unavailable"},
		{"no_web_fields", nil, func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Matches: []mlapi.ResearchMatch{}}
		}, "ready", "web", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
			search := &fakeSearch{results: []websearch.Result{{URL: pages.URL + "/a", Title: "Публикация", Source: "127.0.0.1"}}, err: test.searchErr}
			f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
			tools := httptest.NewServer(f.srv.ToolsHandler())
			defer tools.Close()
			f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
			f.srv.ml = mlapi.NewClient(webML(t, "проверка платежей", test.response).URL)
			payload := fmt.Sprintf(`{"query":"Описание события о проверке платежей","request_id":"research-%s"}`, test.name)
			code, raw := call(t, f.srv.Handler(), "POST", "/api/news/research", "", payload, cookie)
			if code != 200 {
				t.Fatalf("status=%d %s", code, raw)
			}
			var view researchView
			json.Unmarshal([]byte(raw), &view)
			if view.Status != test.status || view.SearchScope != test.scope || view.ErrorReason != test.reason || (test.reason != "" && view.ErrorMessage == "") {
				t.Fatalf("view=%+v", view)
			}
		})
	}
}
