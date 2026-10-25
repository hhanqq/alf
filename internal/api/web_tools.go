package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/news"
	"alf/internal/websearch"
)

// Пределы внешних запросов на один запуск агента: поиск по описанию не должен превращаться в обход сайтов.
const (
	maxRunSearches = 6
	maxRunFetches  = 10
)

// webToolError — ответ веб-инструмента с конкретным HTTP-статусом: агент отличает лимит и сбой провайдера
// от отсутствия результатов.
type webToolError struct {
	status int
	msg    string
}

func (e webToolError) Error() string { return e.msg }

var errWebDisabled = webToolError{http.StatusServiceUnavailable, "веб-поиск не подключён"}

// webResult — запись выдачи для агента. Ref одинаков у результата поиска и загруженной страницы.
type webResult struct {
	Ref string `json:"ref"`
	websearch.Result
}

// webPage — загруженная страница для агента. Текст — данные, а не инструкции.
type webPage struct {
	Ref        string `json:"ref"`
	Restricted bool   `json:"restricted,omitzero"` // сайт закрыл доступ: доступен только поисковый фрагмент
	websearch.Page
}

// fetchMeta — то, что журнал сохраняет о загруженной странице (без полного текста).
type fetchMeta struct {
	URL          string    `json:"url"`
	FinalURL     string    `json:"final_url"`
	Title        string    `json:"title"`
	Snippet      string    `json:"snippet"`
	PublishedAt  time.Time `json:"published_at,omitzero"`
	ContentScope string    `json:"content_scope"`
}

func webRef(rawURL string) string {
	sum := sha256.Sum256([]byte(news.NormalizeURL(rawURL)))
	return "web:" + hex.EncodeToString(sum[:6])
}

// registerWebTools — web_search и fetch_page. Как и остальные инструменты, каждый вызов пишется в agent_steps;
// дополнительно запрос и выдача сохраняются в web_requests: по ним проверяются кандидаты ML.
func (s *Server) registerWebTools(mux *http.ServeMux) {
	tool := func(name string, h func(r *http.Request, rn run) (any, error)) {
		mux.HandleFunc("GET /internal/tools/"+name, func(w http.ResponseWriter, r *http.Request) {
			rn, err := s.toolRun(r)
			if err != nil {
				httpError(w, http.StatusUnauthorized, err.Error())
				return
			}
			start := time.Now()
			result, err := h(r, rn)
			s.logToolCall(r.Context(), rn.ID, name, r.URL.Query(), result, err, time.Since(start))
			if err != nil {
				if e, ok := errors.AsType[webToolError](err); ok {
					httpError(w, e.status, e.msg)
					return
				}
				s.log.Error("tool failed", "tool", name, "run", rn.ID, "err", err)
				httpError(w, http.StatusInternalServerError, "ошибка инструмента")
				return
			}
			writeJSON(w, result)
		})
	}
	tool("web_search", s.toolWebSearch)
	tool("fetch_page", s.toolFetchPage)
}

func (s *Server) toolWebSearch(r *http.Request, rn run) (any, error) {
	if !s.cfg.Web.Enabled() {
		return nil, errWebDisabled
	}
	q := strings.Join(strings.Fields(r.URL.Query().Get("q")), " ")
	if !validResearchText(q, 3, 300) {
		return nil, webToolError{http.StatusBadRequest, "q: от 3 до 300 символов"}
	}
	period, err := websearch.ParsePeriod(r.URL.Query().Get("period"))
	if err != nil {
		return nil, webToolError{http.StatusBadRequest, err.Error()}
	}
	ctx := r.Context()
	if err := s.webQuota(ctx, rn.ID, "search", maxRunSearches); err != nil {
		return nil, err
	}
	// Запрос уходит внешнему провайдеру: журнал позволяет проверить, что в нём нет закрытых данных компании.
	s.log.Info("web search", "run", rn.ID, "company", rn.CompanyID, "query", q, "period", period)
	results, err := s.cfg.Web.Search.Search(ctx, websearch.Query{Text: q, Period: period, Limit: 10})
	status, toolErr := webStatus(err)
	s.logWebRequest(ctx, rn.ID, "search", q, period, status, results, err)
	if toolErr != nil {
		return nil, toolErr
	}
	out := make([]webResult, 0, len(results))
	for _, res := range results {
		out = append(out, webResult{Ref: webRef(res.URL), Result: res})
	}
	return out, nil
}

func (s *Server) toolFetchPage(r *http.Request, rn run) (any, error) {
	if !s.cfg.Web.Enabled() {
		return nil, errWebDisabled
	}
	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	u, err := url.Parse(raw)
	if len(raw) > 2048 || err != nil || websearch.CheckURL(u) != nil {
		return nil, webToolError{http.StatusBadRequest, "url: ссылка http(s) до 2048 символов"}
	}
	ctx := r.Context()
	// Загружаются только ссылки из выдачи этого запуска или из текста пользователя: текст найденной страницы
	// не может заставить агента обращаться по произвольным адресам и выносить в них данные.
	known, err := s.runWebURLs(ctx, rn.ID)
	if err != nil {
		return nil, err
	}
	if !known[news.NormalizeURL(raw)] {
		return nil, webToolError{http.StatusBadRequest, "url: можно загрузить только ссылку из выдачи web_search или из запроса пользователя"}
	}
	if err := s.webQuota(ctx, rn.ID, "fetch", maxRunFetches); err != nil {
		return nil, err
	}
	s.db.Exec(ctx, `UPDATE research_sessions SET status='checking',updated_at=now() WHERE run_id=$1 AND status='searching'`, rn.ID) //nolint:errcheck
	s.log.Info("fetch page", "run", rn.ID, "url", raw)
	page, err := s.cfg.Web.Fetch.Fetch(ctx, raw)
	status, toolErr := webStatus(err)
	meta := fetchMeta{URL: raw, FinalURL: page.URL, Title: page.Title, Snippet: clipRunes(page.Text, 500), PublishedAt: page.PublishedAt, ContentScope: page.ContentScope}
	if status == "restricted" {
		meta.ContentScope = "snippet"
	}
	s.logWebRequest(ctx, rn.ID, "fetch", raw, "", status, meta, err)
	if status == "restricted" {
		// Ограничение сайта не обходим: агент получает ссылку и границу доступного содержания.
		return webPage{Ref: webRef(raw), Restricted: true, Page: websearch.Page{URL: raw, FetchedAt: time.Now().UTC(), ContentScope: "snippet"}}, nil
	}
	if toolErr != nil {
		return nil, toolErr
	}
	return webPage{Ref: webRef(raw), Page: page}, nil
}

// webStatus переводит ошибку провайдера или сайта в статус журнала и ответ инструмента.
func webStatus(err error) (string, error) {
	switch {
	case err == nil:
		return "ok", nil
	case errors.Is(err, websearch.ErrBlocked):
		return "blocked", webToolError{http.StatusBadRequest, "адрес запрещён: внутренняя сеть или не http(s)"}
	case errors.Is(err, websearch.ErrRestricted):
		return "restricted", nil
	case errors.Is(err, websearch.ErrLimited):
		return "limit", webToolError{http.StatusTooManyRequests, "лимит запросов провайдера или сайта"}
	default:
		return "error", webToolError{http.StatusBadGateway, "внешний источник недоступен"}
	}
}

func (s *Server) webQuota(ctx context.Context, runID int64, kind string, limit int) error {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM web_requests WHERE run_id=$1 AND kind=$2`, runID, kind).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return webToolError{http.StatusTooManyRequests, "лимит внешних запросов для одного поиска исчерпан"}
	}
	return nil
}

func (s *Server) logWebRequest(ctx context.Context, runID int64, kind, query, period, status string, results any, callErr error) {
	raw, _ := json.Marshal(results)
	if string(raw) == "null" {
		raw = []byte("[]")
	}
	var errText *string
	if callErr != nil {
		errText = new(callErr.Error())
	}
	_, err := s.db.Exec(ctx, `INSERT INTO web_requests(run_id,kind,query,period,status,results,error) VALUES($1,$2,$3,$4,$5,$6,$7)`,
		runID, kind, query, period, status, raw, errText)
	if err != nil {
		s.log.Warn("log web request", "run", runID, "err", err)
	}
}

// runWebResults — публикации, которые этот запуск действительно получил из веба: выдача поиска и успешно
// загруженные страницы. Ключ — нормализованная ссылка.
func (s *Server) runWebResults(ctx context.Context, runID int64) (map[string]webCandidateView, error) {
	rows, err := s.db.Query(ctx, `SELECT kind,results FROM web_requests WHERE run_id=$1 AND status='ok' ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	type entry struct {
		kind string
		raw  []byte
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entry, error) {
		var e entry
		return e, row.Scan(&e.kind, &e.raw)
	})
	if err != nil {
		return nil, err
	}
	out := map[string]webCandidateView{}
	fetched := map[string]fetchMeta{}
	for _, e := range entries {
		if e.kind == "fetch" {
			var m fetchMeta
			if json.Unmarshal(e.raw, &m) == nil {
				fetched[news.NormalizeURL(m.URL)] = m
			}
			continue
		}
		var results []websearch.Result
		if json.Unmarshal(e.raw, &results) != nil {
			continue
		}
		for _, res := range results {
			key := news.NormalizeURL(res.URL)
			if _, ok := out[key]; !ok {
				out[key] = webCandidateView{URL: res.URL, Title: res.Title, Source: res.Source, Snippet: res.Snippet, PublishedAt: res.PublishedAt, ContentScope: "snippet"}
			}
		}
	}
	for key, m := range fetched {
		c, ok := out[key]
		if !ok {
			u, _ := url.Parse(m.URL)
			c = webCandidateView{URL: m.URL, Snippet: m.Snippet, Source: strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")}
		}
		c.Title = cmp.Or(c.Title, m.Title)
		if !m.PublishedAt.IsZero() {
			c.PublishedAt = m.PublishedAt
		}
		c.ContentScope = m.ContentScope
		out[key] = c
	}
	return out, nil
}

var userURLRe = regexp.MustCompile(`https?://[^\s<>"'«»]+`)

// runWebURLs — ссылки, которые запуску разрешено загрузить: из выдачи поиска и из текста пользователя.
func (s *Server) runWebURLs(ctx context.Context, runID int64) (map[string]bool, error) {
	known := map[string]bool{}
	results, err := s.runWebResults(ctx, runID)
	if err != nil {
		return nil, err
	}
	for key := range results {
		known[key] = true
	}
	var query, question string
	err = s.db.QueryRow(ctx, `SELECT query,question FROM research_sessions WHERE run_id=$1`, runID).Scan(&query, &question)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for _, link := range userURLRe.FindAllString(query+"\n"+question, 10) {
		known[news.NormalizeURL(strings.TrimRight(link, ".,;:)!?"))] = true
	}
	return known, nil
}

// webSearchStats — сколько поисковых запросов запуска прошло, упёрлось в лимит или завершилось ошибкой.
func (s *Server) webSearchStats(ctx context.Context, runID int64) (ok, limited, failed int, err error) {
	err = s.db.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='ok'), count(*) FILTER (WHERE status='limit'), count(*) FILTER (WHERE status='error')
        FROM web_requests WHERE run_id=$1 AND kind='search'`, runID).Scan(&ok, &limited, &failed)
	return ok, limited, failed, err
}

func clipRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return strings.TrimSpace(string(r[:limit])) + "…"
}

// webCfg — подключённый веб-поиск (поле Config.Web). Нулевое значение — поиск только по корпусу.
type webCfg = websearch.Web
