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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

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
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/publisher-redirect" {
			http.Redirect(w, r, "/article", http.StatusFound)
			return
		}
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

// researchRun — запуск поиска публикаций пользователя компании C1 с заданным статусом: веб-инструменты
// доступны только ему.
func researchRun(t *testing.T, f fixture, status string) int64 {
	t.Helper()
	var id int64
	err := f.pool.QueryRow(t.Context(), `INSERT INTO agent_runs(company_id,user_id,user_role,kind,status)
		VALUES('C1',(SELECT id FROM users WHERE login='c1_cfo'),'cfo','research',$1) RETURNING id`, status).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func toolGet(t *testing.T, h http.Handler, token, path string) (int, string) {
	t.Helper()
	return call(t, h, "GET", "/internal/tools/"+path, token, "", nil)
}

// mustScan читает строку запроса: пустой результат или ошибка не должны выглядеть как неверное значение.
func mustScan(t *testing.T, row pgx.Row, dest ...any) {
	t.Helper()
	if err := row.Scan(dest...); err != nil {
		t.Fatalf("scan: %v", err)
	}
}

func mustDecode(t *testing.T, raw []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %T: %v, body %s", v, err, raw)
	}
}

// Дневной предел общий для всех запусков: параллельные запуски вместе не превышают его, лишние вызовы
// провайдер не получает.
func TestWebSearchDailyLimitAcrossParallelRuns(t *testing.T) {
	f := newFixture(t)
	search := &fakeSearch{results: []websearch.Result{{URL: "https://example.com/a", Title: "Статья"}}}
	_, fetcher := pageServer(t)
	const daily, n = 5, 10
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher, DailyLimit: daily}
	h := f.srv.ToolsHandler()
	tokens := make([]string, n)
	for i := range n {
		tokens[i] = f.srv.runToken(researchRun(t, f, "running"))
	}
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { codes[i], _ = toolGet(t, h, tokens[i], "web_search?q=ставка") })
	}
	wg.Wait()
	ok, limited := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusTooManyRequests:
			limited++
		}
	}
	search.mu.Lock()
	provider := len(search.queries)
	search.mu.Unlock()
	if ok != daily || limited != n-daily || provider != daily {
		t.Fatalf("ok=%d limited=%d provider calls=%d, codes %v", ok, limited, provider, codes)
	}
	var okRows, quotaRows int
	mustScan(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE status='ok'), count(*) FILTER (WHERE status='quota' AND error LIKE 'дневной%')
		FROM web_requests WHERE kind='search'`), &okRows, &quotaRows)
	if okRows != daily || quotaRows != n-daily {
		t.Fatalf("journal ok=%d quota=%d", okRows, quotaRows)
	}
}

// Загрузок страниц на запуск не больше maxRunFetches: следующая получает 429, отказ виден в журнале.
func TestFetchPageRunQuota(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
	pages, fetcher := pageServer(t)
	f.srv.cfg.Web = websearch.Web{Search: &fakeSearch{results: []websearch.Result{{URL: pages.URL + "/a", Title: "Статья"}}}, Fetch: fetcher}
	h, token := f.srv.ToolsHandler(), f.srv.runToken(f.run)
	if code, raw := toolGet(t, h, token, "web_search?q=статья"); code != http.StatusOK {
		t.Fatalf("search=%d %s", code, raw)
	}
	path := "fetch_page?url=" + url.QueryEscape(pages.URL+"/a")
	for i := range maxRunFetches {
		if code, raw := toolGet(t, h, token, path); code != http.StatusOK {
			t.Fatalf("fetch %d=%d %s", i, code, raw)
		}
	}
	if code, raw := toolGet(t, h, token, path); code != http.StatusTooManyRequests {
		t.Fatalf("fetch over quota=%d %s", code, raw)
	}
	var okRows, quotaRows int
	mustScan(t, f.pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE status='ok'), count(*) FILTER (WHERE status='quota')
		FROM web_requests WHERE run_id=$1 AND kind='fetch'`, f.run), &okRows, &quotaRows)
	if okRows != maxRunFetches || quotaRows != 1 {
		t.Fatalf("journal ok=%d quota=%d", okRows, quotaRows)
	}
}

// Сайт закрыл страницу (robots.txt или 402): ограничение не обходится, агент получает только границу содержания.
func TestFetchPageRestricted(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
	var privateHits atomic.Int32
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /private/\n")
		case strings.HasPrefix(r.URL.Path, "/private/"):
			privateHits.Add(1)
			fmt.Fprint(w, "<html><body><article><p>закрытый текст</p></article></body></html>")
		default:
			http.Error(w, "оформите подписку", http.StatusPaymentRequired)
		}
	}))
	t.Cleanup(srv.Close)
	addr, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	links := []string{srv.URL + "/private/doc", srv.URL + "/paywall"}
	f.srv.cfg.Web = websearch.Web{
		Search: &fakeSearch{results: []websearch.Result{{URL: links[0], Title: "Закрыто robots"}, {URL: links[1], Title: "Платный доступ"}}},
		Fetch:  websearch.NewFetcher("alf-test", netip.MustParseAddrPort(addr.Host)),
	}
	h, token := f.srv.ToolsHandler(), f.srv.runToken(f.run)
	if code, raw := toolGet(t, h, token, "web_search?q=статья"); code != http.StatusOK {
		t.Fatalf("search=%d %s", code, raw)
	}
	for _, link := range links {
		code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(link))
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", link, code, raw)
		}
		var page webPage
		mustDecode(t, []byte(raw), &page)
		if !page.Restricted || page.ContentScope != "snippet" || page.Text != "" || page.Ref != webRef(link) {
			t.Errorf("%s: %+v", link, page)
		}
	}
	if n := privateHits.Load(); n != 0 {
		t.Errorf("page disallowed by robots.txt requested %d times", n)
	}
	var journal string
	mustScan(t, f.pool.QueryRow(t.Context(), `SELECT string_agg(status||'|'||(results->>'content_scope'),',' ORDER BY id)
		FROM web_requests WHERE run_id=$1 AND kind='fetch'`, f.run), &journal)
	if journal != "restricted|snippet,restricted|snippet" {
		t.Fatalf("journal %s", journal)
	}
}

// insertWebResearch — поиск пользователя c1_cfo с готовыми веб-кандидатами в заданном статусе.
func insertWebResearch(t *testing.T, f fixture, requestID, status string, candidates []webCandidateView) int64 {
	t.Helper()
	raw, err := json.Marshal(candidates)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	mustScan(t, f.pool.QueryRow(t.Context(), `INSERT INTO research_sessions(company_id,user_role,request_id,query,status,search_scope,web_candidates,created_by)
		VALUES('C1','cfo',$1,'Описание публикации из веб-поиска',$2,'web',$3,(SELECT id FROM users WHERE login='c1_cfo')) RETURNING id`,
		requestID, status, raw), &id)
	return id
}

// Страница выбранного кандидата не загрузилась: публикация сохраняется с фрагментом выдачи (content_scope snippet).
// Пока поиск не завершён, выбрать из него нельзя.
func TestSelectWebCandidateFetchFailsAndSearching(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := sessionFor(f, "c1_cfo")
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "сбой", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	addr, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	f.srv.cfg.Web = websearch.Web{Search: &fakeSearch{}, Fetch: websearch.NewFetcher("alf-test", netip.MustParseAddrPort(addr.Host))}
	candidates := []webCandidateView{{URL: srv.URL + "/down", Title: "Заголовок из выдачи", Snippet: "Фрагмент из выдачи", Source: "127.0.0.1",
		ContentScope: "snippet", Verdict: "match"}}

	searching := insertWebResearch(t, f, "web-searching-1", "searching", candidates)
	if code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/news/research/%d/select", searching), "", `{"candidate":0}`, cookie); code != http.StatusConflict {
		t.Fatalf("select while searching: %d %s", code, raw)
	}
	var webNews int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM news WHERE source_id='web'`), &webNews)
	if webNews != 0 {
		t.Fatalf("news stored while searching: %d", webNews)
	}

	ready := insertWebResearch(t, f, "web-ready-1", "ready", candidates)
	code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/news/research/%d/select", ready), "", `{"candidate":0}`, cookie)
	if code != http.StatusOK {
		t.Fatalf("select: %d %s", code, raw)
	}
	var selected struct{ Item feedItem }
	mustDecode(t, []byte(raw), &selected)
	var title, summary, scope string
	var bodyLen int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT title,coalesce(summary,''),content_scope,length(coalesce(body,'')) FROM news WHERE id=$1 AND source_id='web'`,
		selected.Item.NewsID), &title, &summary, &scope, &bodyLen)
	if title != "Заголовок из выдачи" || summary != "Фрагмент из выдачи" || scope != "snippet" || bodyLen != 0 || selected.Item.StoryID == 0 {
		t.Fatalf("stored news: %q %q %q body %d, item %+v", title, summary, scope, bodyLen, selected.Item)
	}
}

// Два одновременных выбора одной новой ссылки: одна публикация и один сюжет. Сайт отвечает, только когда
// загрузку начали оба запроса, — сохранение действительно идёт параллельно.
func TestSelectWebCandidateConcurrent(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := sessionFor(f, "c1_cfo")
	var arrived atomic.Int32
	both := make(chan struct{})
	body := strings.Repeat("Текст публикации о новых требованиях к платежам. ", 20)
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head><title>Новые требования</title></head><body><article><p>%s</p></article></body></html>`, body)
	}))
	t.Cleanup(srv.Close)
	addr, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	f.srv.cfg.Web = websearch.Web{Search: &fakeSearch{}, Fetch: websearch.NewFetcher("alf-test", netip.MustParseAddrPort(addr.Host))}
	id := insertWebResearch(t, f, "web-concurrent-1", "ready", []webCandidateView{{URL: srv.URL + "/new", Title: "Новые требования",
		Snippet: "Фрагмент", Source: "127.0.0.1", ContentScope: "snippet", Verdict: "match"}})
	var stories int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM stories`), &stories)

	const n = 2
	codes, raws := make([]int, n), make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			codes[i], raws[i] = call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/news/research/%d/select", id), "", `{"candidate":0}`, cookie)
		})
	}
	wg.Wait()
	items := make([]feedItem, n)
	for i := range n {
		var selected struct{ Item feedItem }
		if codes[i] != http.StatusOK || json.Unmarshal([]byte(raws[i]), &selected) != nil {
			t.Fatalf("select %d: %d %s", i, codes[i], raws[i])
		}
		items[i] = selected.Item
	}
	if items[0].NewsID != items[1].NewsID || items[0].StoryID != items[1].StoryID {
		t.Fatalf("selections differ: %+v / %+v", items[0], items[1])
	}
	var webNews, storiesAfter int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM news WHERE source_id='web'), (SELECT count(*) FROM stories)`), &webNews, &storiesAfter)
	if webNews != 1 || storiesAfter != stories+1 {
		t.Fatalf("web news %d, stories %d -> %d", webNews, stories, storiesAfter)
	}
}

func TestWebToolsDisabled(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
	token := f.srv.runToken(f.run)
	for _, path := range []string{"web_search?q=ключевая+ставка", "fetch_page?url=https://example.com/"} {
		if code, raw := toolGet(t, f.srv.ToolsHandler(), token, path); code != http.StatusServiceUnavailable {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
	}
}

func TestWebSearchTool(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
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
	mustDecode(t, []byte(raw), &results)
	if len(results) != 1 || results[0].URL != "https://www.cbr.ru/press/1" || !strings.HasPrefix(results[0].Ref, "web:") ||
		search.queries[0].Text != "ключевая ставка ЦБ" || search.queries[0].Period != "week" {
		t.Fatalf("results=%+v queries=%+v", results, search.queries)
	}
	var logged, args string
	mustScan(t, f.pool.QueryRow(ctx, `SELECT query||'|'||period||'|'||status FROM web_requests WHERE run_id=$1`, f.run), &logged)
	mustScan(t, f.pool.QueryRow(ctx, `SELECT args::text FROM agent_steps WHERE run_id=$1 AND tool='web_search'`, f.run), &args)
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
	mustScan(t, f.pool.QueryRow(ctx, `SELECT string_agg(status,',' ORDER BY id) FROM web_requests WHERE run_id=$1`, f.run), &statuses)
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
	f.run = researchRun(t, f, "running")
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
	mustDecode(t, []byte(raw), &page)
	if page.ContentScope != "full" || !strings.Contains(page.Text, "проверке платежей") || page.Title != "Новые требования /article" ||
		page.Ref != webRef(pages.URL+"/article") || page.PublishedAt.IsZero() || page.FetchedAt.IsZero() {
		t.Fatalf("page %+v", page)
	}
	var status string
	mustScan(t, f.pool.QueryRow(ctx, `SELECT status FROM research_sessions WHERE id=$1`, researchID), &status)
	if status != "checking" {
		t.Fatalf("session status %s", status)
	}
	var blocked int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM web_requests WHERE run_id=$1 AND kind='fetch' AND status='blocked'`, f.run), &blocked)
	if blocked != 2 {
		t.Fatalf("blocked fetches logged %d", blocked)
	}
	known, err := f.srv.runWebURLs(ctx, f.run)
	if err != nil || known["https://example.org/user-link"] != "https://example.org/user-link" {
		t.Fatalf("user link not allowed: %v %v", known, err)
	}
}

// webML — ML, который ищет в вебе через Tool API и возвращает кандидатов; respond строит ответ по выдаче.
func webML(t *testing.T, query string, respond func(results []webResult) mlapi.ResearchResponse) *httptest.Server {
	t.Helper()
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ResearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("research request: %v", err)
		}
		if !req.WebSearch {
			t.Error("web_search flag not set")
		}
		get, _ := http.NewRequest("GET", req.Tools.BaseURL+"/web_search?q="+url.QueryEscape(query), nil)
		get.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		var results []webResult
		if resp, err := http.DefaultClient.Do(get); err != nil {
			t.Errorf("web_search: %v", err)
		} else {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			// Ошибка провайдера приходит объектом {"error": ...}: выдачи нет.
			if err := json.Unmarshal(raw, &results); resp.StatusCode == http.StatusOK && err != nil {
				t.Errorf("web_search results: %v, body %s", err, raw)
			}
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
	mustScan(t, f.pool.QueryRow(ctx, `SELECT url FROM news WHERE id=$1`, known.news), &knownURL)
	search := &fakeSearch{results: []websearch.Result{
		{URL: pages.URL + "/new?utm_source=x", Title: "Новые требования", Snippet: "Фрагмент выдачи", Source: "127.0.0.1", PublishedAt: time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)},
		{URL: knownURL, Title: "Та же публикация", Source: "example.com"},
		{URL: pages.URL + "/other", Title: "Другое событие", Source: "127.0.0.1"},
	}}
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	tools := newMLTestServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	ml := webML(t, "требования к проверке платежей", func(results []webResult) mlapi.ResearchResponse {
		return mlapi.ResearchResponse{Model: "test-model", Outcome: mlapi.OutcomeAmbiguous, WebCandidates: []mlapi.WebCandidate{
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
	mustDecode(t, []byte(raw), &view)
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
	mustScan(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM news`), &before)
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", `{"candidate":0}`, cookie)
	if code != 200 || !strings.Contains(raw, "Что это значит для нас?") {
		t.Fatalf("select=%d %s", code, raw)
	}
	var selected struct{ Item feedItem }
	mustDecode(t, []byte(raw), &selected)
	var source, scope, site, status, newsURL string
	var published *time.Time
	var bodyLen int
	mustScan(t, f.pool.QueryRow(ctx, `SELECT source_id,content_scope,site,status,url,published_at,length(coalesce(body,'')) FROM news WHERE id=$1`, selected.Item.NewsID),
		&source, &scope, &site, &status, &newsURL, &published, &bodyLen)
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
	mustScan(t, f.pool.QueryRow(ctx, `SELECT count(*) FROM news`), &after)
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
	owner := User{CompanyID: "C1", Role: "cfo"}
	if err := f.pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'c1_cfo'`).Scan(&owner.ID); err != nil {
		t.Fatal(err)
	}
	restored, err := f.srv.researchView(ctx, owner, view.ID)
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
			return mlapi.ResearchResponse{Model: "test-model", Outcome: "confirmed", WebCandidates: []mlapi.WebCandidate{{URL: r[0].URL, Verdict: "match"}}}
		}, "ready", "web", ""},
		{"forged_primary", nil, func(r []webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Outcome: "confirmed", WebCandidates: []mlapi.WebCandidate{{URL: "https://forged.example/", Verdict: "match"}, {URL: r[0].URL, Verdict: "match"}}}
		}, "ambiguous", "web", ""},
		{"not_confirmed", nil, func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Outcome: "not_confirmed"}
		}, "not_confirmed", "web", ""},
		{"provider_limit", fmt.Errorf("%w: test", websearch.ErrLimited), func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Outcome: "not_confirmed"}
		}, "error", "corpus", "search_limit"},
		{"provider_down", fmt.Errorf("%w: test", websearch.ErrUnavailable), func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Matches: []mlapi.ResearchMatch{}}
		}, "error", "corpus", "search_unavailable"},
		{"filtered_all", nil, func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Outcome: "confirmed", Matches: []mlapi.ResearchMatch{{NewsID: 99999, StoryID: 99999, Score: 1}}}
		}, "not_confirmed", "web", ""},
		{"no_web_fields", nil, func([]webResult) mlapi.ResearchResponse {
			return mlapi.ResearchResponse{Model: "test-model", Matches: []mlapi.ResearchMatch{}}
		}, "not_confirmed", "web", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
			search := &fakeSearch{results: []websearch.Result{{URL: pages.URL + "/a", Title: "Публикация", Source: "127.0.0.1"}}, err: test.searchErr}
			f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
			tools := newMLTestServer(f.srv.ToolsHandler())
			defer tools.Close()
			f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
			f.srv.ml = mlapi.NewClient(webML(t, "проверка платежей", test.response).URL)
			payload := fmt.Sprintf(`{"query":"Описание события о проверке платежей","request_id":"research-%s"}`, test.name)
			code, raw := call(t, f.srv.Handler(), "POST", "/api/news/research", "", payload, cookie)
			if code != 200 {
				t.Fatalf("status=%d %s", code, raw)
			}
			var view researchView
			mustDecode(t, []byte(raw), &view)
			if view.Status != test.status || view.SearchScope != test.scope || view.ErrorReason != test.reason || (test.reason != "" && view.ErrorMessage == "") {
				t.Fatalf("view=%+v", view)
			}
			code, polled := call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/news/research/%d", view.ID), "", "", cookie)
			if code != http.StatusOK || polled != raw {
				t.Fatalf("poll differs from POST: %d %s", code, polled)
			}
		})
	}
}

// Загружается адрес из выдачи или из текста пользователя, а не присланный агентом: метки, отброшенные
// нормализацией, не уходят на сайт.
func TestFetchPageUsesStoredURL(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
	ctx := t.Context()
	var (
		mu   sync.Mutex
		seen []string
	)
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		seen = append(seen, r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head><title>Страница</title></head><body><article><p>%s</p></article></body></html>`, strings.Repeat("Текст публикации. ", 40))
	}))
	t.Cleanup(srv.Close)
	addr, _ := url.Parse(srv.URL)
	search := &fakeSearch{results: []websearch.Result{{URL: srv.URL + "/a", Title: "Статья"}}}
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: websearch.NewFetcher("alf-test", netip.MustParseAddrPort(addr.Host))}
	h, token := f.srv.ToolsHandler(), f.srv.runToken(f.run)
	userLink := srv.URL + "/b?utm_source=mail"
	if _, err := f.pool.Exec(ctx, `INSERT INTO research_sessions(company_id,user_role,request_id,query,run_id) VALUES('C1','cfo','stored-1',$1,$2)`, "Новость по ссылке "+userLink, f.run); err != nil {
		t.Fatal(err)
	}
	if code, raw := toolGet(t, h, token, "web_search?q=статья"); code != 200 {
		t.Fatalf("search=%d %s", code, raw)
	}
	exfil := strings.Replace(srv.URL, "http://", "https://www.", 1) + "/a/?utm_source=secret-payments&ref=profile#frag"
	code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(exfil))
	var page webPage
	if code != 200 || json.Unmarshal([]byte(raw), &page) != nil || page.Ref != webRef(srv.URL+"/a") {
		t.Fatalf("fetch=%d %s", code, raw)
	}
	// Ссылка из текста пользователя загружается так, как он её написал, даже если агент прислал её без метки.
	if code, raw := toolGet(t, h, token, "fetch_page?url="+url.QueryEscape(srv.URL+"/b")); code != 200 {
		t.Fatalf("user link=%d %s", code, raw)
	}
	mu.Lock()
	got := strings.Join(seen, ",")
	mu.Unlock()
	if got != "/a,/b?utm_source=mail" {
		t.Fatalf("site received %s", got)
	}
	var logged string
	mustScan(t, f.pool.QueryRow(ctx, `SELECT string_agg(query||'|'||(results->>'url'),',' ORDER BY id) FROM web_requests WHERE run_id=$1 AND kind='fetch'`, f.run), &logged)
	if logged != srv.URL+"/a|"+srv.URL+"/a,"+userLink+"|"+userLink {
		t.Fatalf("journal %s", logged)
	}
}

// Квота запуска резервируется до обращения к провайдеру: параллельные вызовы её не превышают.
// Дневной предел общий для всех запусков, отказ видно в журнале и в причине ошибки поиска.
func TestWebSearchQuotaConcurrent(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	search := &fakeSearch{results: []websearch.Result{{URL: "https://example.com/a", Title: "Статья"}}}
	_, fetcher := pageServer(t)
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher, DailyLimit: maxRunSearches + 2}
	h := f.srv.ToolsHandler()
	first := researchRun(t, f, "running")
	const n = 20
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { codes[i], _ = toolGet(t, h, f.srv.runToken(first), "web_search?q=ставка") })
	}
	wg.Wait()
	ok, limited := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case http.StatusTooManyRequests:
			limited++
		}
	}
	if ok != maxRunSearches || limited != n-maxRunSearches || len(search.queries) != maxRunSearches {
		t.Fatalf("ok=%d limited=%d provider calls=%d", ok, limited, len(search.queries))
	}
	var statuses string
	mustScan(t, f.pool.QueryRow(ctx, `SELECT string_agg(DISTINCT status,',') FROM web_requests WHERE run_id=$1 AND status<>'quota'`, first), &statuses)
	if statuses != "ok" {
		t.Fatalf("reserved rows %s", statuses)
	}

	second := researchRun(t, f, "running")
	for range 2 {
		if code, raw := toolGet(t, h, f.srv.runToken(second), "web_search?q=ставка"); code != 200 {
			t.Fatalf("second run=%d %s", code, raw)
		}
	}
	code, raw := toolGet(t, h, f.srv.runToken(second), "web_search?q=ставка")
	if code != http.StatusTooManyRequests || !strings.Contains(raw, "дневной лимит") {
		t.Fatalf("daily limit=%d %s", code, raw)
	}
	third := researchRun(t, f, "running")
	if code, _ := toolGet(t, h, f.srv.runToken(third), "web_search?q=ставка"); code != http.StatusTooManyRequests {
		t.Fatalf("daily limit for another run=%d", code)
	}
	searched, limitedRows, _, err := f.srv.webSearchStats(ctx, third)
	if err != nil || searched != 0 || limitedRows != 1 {
		t.Fatalf("stats searched=%d limited=%d err=%v", searched, limitedRows, err)
	}
	// Запросы старше суток в дневной предел не входят.
	if _, err := f.pool.Exec(ctx, `UPDATE web_requests SET created_at = now() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if code, raw := toolGet(t, h, f.srv.runToken(third), "web_search?q=ставка"); code != 200 {
		t.Fatalf("after a day=%d %s", code, raw)
	}
}

// Веб-инструменты открыты только идущему поиску публикаций: токен разбора или чата (в их контексте профиль
// и платежи компании) и токен завершённого поиска их не получают. Остальные инструменты не меняются.
func TestWebToolsRequireRunningResearch(t *testing.T) {
	f := newFixture(t)
	search := &fakeSearch{results: []websearch.Result{{URL: "https://example.com/a", Title: "Статья"}}}
	_, fetcher := pageServer(t)
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	h := f.srv.ToolsHandler()
	var chat int64
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO agent_runs(company_id,kind) VALUES('C1','chat') RETURNING id`).Scan(&chat); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]int64{"insight": f.run, "chat": chat, "finished research": researchRun(t, f, "done")} {
		for _, path := range []string{"web_search?q=ставка", "fetch_page?url=https://example.com/a"} {
			if code, raw := toolGet(t, h, f.srv.runToken(id), path); code != http.StatusForbidden {
				t.Errorf("%s %s: %d %s", name, path, code, raw)
			}
		}
	}
	if len(search.queries) != 0 {
		t.Fatalf("provider called %d times", len(search.queries))
	}
	if code, _ := toolGet(t, h, f.srv.runToken(f.run), "company_profile"); code != 200 {
		t.Fatalf("insight company_profile=%d", code)
	}
	if code, raw := toolGet(t, h, f.srv.runToken(researchRun(t, f, "running")), "web_search?q=ставка"); code != 200 {
		t.Fatalf("running research=%d %s", code, raw)
	}
}

// В веб-поиск уходят исключения для доменов включённых RSS-источников: их публикации ищутся в корпусе.
func TestWebSearchExcludesParsedSources(t *testing.T) {
	f := newFixture(t)
	f.run = researchRun(t, f, "running")
	_, err := f.pool.Exec(t.Context(), `
		INSERT INTO sources (id, name, url, kind, trust, enabled) VALUES
			('t_one', 'Первый', 'https://rss.parsed-one.ru/news/full.rss', 'rss', 1, true),
			('t_two', 'Второй', 'https://www.parsed-two.com/rss.xml', 'rss', 1, true),
			('t_off', 'Выключен', 'https://www.off-source.ru/rss', 'rss', 1, false)`)
	if err != nil {
		t.Fatal(err)
	}
	search := &fakeSearch{}
	_, fetcher := pageServer(t)
	f.srv.cfg.Web = websearch.Web{Search: search, Fetch: fetcher}
	if code, raw := toolGet(t, f.srv.ToolsHandler(), f.srv.runToken(f.run), "web_search?q=дизель"); code != http.StatusOK {
		t.Fatalf("search=%d %s", code, raw)
	}
	exclude := search.queries[0].Exclude
	if !slices.Contains(exclude, "parsed-one.ru") || !slices.Contains(exclude, "parsed-two.com") || slices.Contains(exclude, "off-source.ru") {
		t.Errorf("exclude = %v", exclude)
	}
}
