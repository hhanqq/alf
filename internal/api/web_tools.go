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
	"slices"
	"strings"
	"sync"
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
			// Внешние запросы — только у идущего поиска публикаций: агенты разбора и чата держат в контексте
			// профиль и платежи компании, и их токен не должен открывать канал наружу.
			if rn.Kind != "research" || rn.Status != "running" {
				denied := webToolError{http.StatusForbidden, "инструмент доступен только идущему поиску публикаций"}
				s.logToolCall(r.Context(), rn.ID, name, r.URL.Query(), nil, denied, 0)
				httpError(w, denied.status, denied.msg)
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
	tool("research_articles", s.toolResearchArticles)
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
	reqID, err := s.reserveWebRequest(ctx, rn.ID, "search", q, period, maxRunSearches, cmp.Or(s.cfg.Web.DailyLimit, websearch.DefaultDailyLimit))
	if err != nil {
		return nil, err
	}
	// Запрос уходит внешнему провайдеру: журнал позволяет проверить, что в нём нет закрытых данных компании.
	s.log.Info("web search", "run", rn.ID, "company", rn.CompanyID, "query", q, "period", period)
	// Источники, которые и так собираются по RSS, исключаются: их публикации уже есть в корпусе и находятся
	// поиском по нему, а веб-поиск нужен для того, чего в корпусе нет.
	exclude, err := s.parsed.get(ctx, s)
	if err != nil {
		s.log.Warn("parsed domains", "err", err)
	}
	results, err := s.cfg.Web.Search.Search(ctx, websearch.Query{Text: q, Period: period, Limit: 10, Exclude: exclude})
	status, toolErr := webStatus(err)
	s.finishWebRequest(ctx, reqID, status, results, err)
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
	// Загружается сохранённый адрес, а не присланный: нормализация отбрасывает utm-метки, фрагмент, www и схему,
	// и через них агент вынес бы данные на сайт из выдачи.
	known, err := s.runWebURLs(ctx, rn.ID)
	if err != nil {
		return nil, err
	}
	target, ok := known[news.NormalizeURL(raw)]
	if !ok {
		return nil, webToolError{http.StatusBadRequest, "url: можно загрузить только ссылку из выдачи web_search или из запроса пользователя"}
	}
	reqID, err := s.reserveWebRequest(ctx, rn.ID, "fetch", target, "", maxRunFetches, 0)
	if err != nil {
		return nil, err
	}
	s.db.Exec(ctx, `UPDATE research_sessions SET status='checking',updated_at=now() WHERE run_id=$1 AND status='searching'`, rn.ID) //nolint:errcheck
	s.log.Info("fetch page", "run", rn.ID, "url", target)
	page, err := s.cfg.Web.Fetch.Fetch(ctx, target)
	status, toolErr := webStatus(err)
	meta := fetchMeta{URL: target, FinalURL: page.URL, Title: page.Title, Snippet: truncate(page.Text, 500), PublishedAt: page.PublishedAt, ContentScope: page.ContentScope}
	if status == "restricted" {
		meta.ContentScope = "snippet"
	}
	s.finishWebRequest(ctx, reqID, status, meta, err)
	if status == "restricted" {
		// Ограничение сайта не обходим: агент получает ссылку и границу доступного содержания.
		return webPage{Ref: webRef(target), Restricted: true, Page: websearch.Page{URL: target, FetchedAt: time.Now().UTC(), ContentScope: "snippet"}}, nil
	}
	if toolErr != nil {
		return nil, toolErr
	}
	return webPage{Ref: webRef(target), Page: page}, nil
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

// reserveWebRequest записывает внешний запрос строкой pending до обращения наружу. Квота на запуск (limit) и
// дневная по всем запускам (daily, 0 — не проверяется) считаются под блокировкой, поэтому параллельные вызовы
// их не превышают. Отказ по квоте журналируется статусом quota и в квоты не входит.
func (s *Server) reserveWebRequest(ctx context.Context, runID int64, kind, query, period string, limit, daily int) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('web:run:'||$1::bigint,0))`, runID); err != nil {
		return 0, err
	}
	if daily > 0 {
		// Общая блокировка берётся всегда после блокировки запуска: порядок один, взаимной блокировки нет.
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('web:daily:'||$1::text,0))`, kind); err != nil {
			return 0, err
		}
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO web_requests(run_id,kind,query,period,status)
        SELECT $1::bigint,$2::text,$3::text,$4::text,'pending'
        WHERE (SELECT count(*) FROM web_requests WHERE run_id=$1 AND kind=$2 AND status<>'quota') < $5::bigint
          AND ($6::bigint = 0 OR (SELECT count(*) FROM web_requests WHERE kind=$2 AND status<>'quota' AND created_at > now()-interval '1 day') < $6::bigint)
        RETURNING id`, runID, kind, query, period, limit, daily).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		var used int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM web_requests WHERE run_id=$1 AND kind=$2 AND status<>'quota'`, runID, kind).Scan(&used); err != nil {
			return 0, err
		}
		denied := webToolError{http.StatusTooManyRequests, "лимит внешних запросов для одного поиска исчерпан"}
		if used < limit {
			denied.msg = "дневной лимит веб-поиска исчерпан, повторите завтра"
		}
		if _, err = tx.Exec(ctx, `INSERT INTO web_requests(run_id,kind,query,period,status,error) VALUES($1,$2,$3,$4,'quota',$5)`,
			runID, kind, query, period, denied.msg); err != nil {
			return 0, err
		}
		if err = tx.Commit(ctx); err != nil {
			return 0, err
		}
		return 0, denied
	}
	if err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// finishWebRequest записывает итог зарезервированного запроса. Уход агента не оставляет строку в pending.
func (s *Server) finishWebRequest(ctx context.Context, id int64, status string, results any, callErr error) {
	raw, _ := json.Marshal(results)
	if string(raw) == "null" {
		raw = []byte("[]")
	}
	var errText *string
	if callErr != nil {
		errText = new(callErr.Error())
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.Exec(ctx, `UPDATE web_requests SET status=$2,results=$3,error=$4 WHERE id=$1`, id, status, raw, errText); err != nil {
		s.log.Warn("log web request", "request", id, "err", err)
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
			c = webCandidateView{URL: m.URL, Snippet: m.Snippet, Source: websearch.SourceName(u)}
		}
		c.Title = cmp.Or(c.Title, m.Title)
		c.PublishedAt = cmp.Or(m.PublishedAt, c.PublishedAt)
		c.ContentScope = m.ContentScope
		out[key] = c
	}
	return out, nil
}

var userURLRe = regexp.MustCompile(`https?://[^\s<>"'«»]+`)

// runWebURLs — ссылки, которые запуску разрешено загрузить: из выдачи поиска и из текста пользователя.
// Ключ — нормализованная ссылка, значение — адрес как в выдаче или как написал пользователь: загружается он.
func (s *Server) runWebURLs(ctx context.Context, runID int64) (map[string]string, error) {
	known := map[string]string{}
	results, err := s.runWebResults(ctx, runID)
	if err != nil {
		return nil, err
	}
	for key, c := range results {
		known[key] = c.URL
	}
	var query, question string
	err = s.db.QueryRow(ctx, `SELECT query,question FROM research_sessions WHERE run_id=$1`, runID).Scan(&query, &question)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	for _, link := range userURLRe.FindAllString(query+"\n"+question, 10) {
		link = strings.TrimRight(link, ".,;:)!?")
		if key := news.NormalizeURL(link); known[key] == "" {
			known[key] = link
		}
	}
	return known, nil
}

// webSearchStats — сколько поисковых запросов запуска прошло, упёрлось в лимит провайдера или квоту, завершилось ошибкой.
func (s *Server) webSearchStats(ctx context.Context, runID int64) (ok, limited, failed int, err error) {
	err = s.db.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='ok'), count(*) FILTER (WHERE status IN ('limit','quota')), count(*) FILTER (WHERE status='error')
        FROM web_requests WHERE run_id=$1 AND kind='search'`, runID).Scan(&ok, &limited, &failed)
	return ok, limited, failed, err
}

// parsedDomainsTTL — как часто перечитывать список источников: collector меняет его только при старте.
const parsedDomainsTTL = 10 * time.Minute

// parsedDomains — зарегистрированные домены включённых RSS-источников, самые частые первыми; кэш на parsedDomainsTTL.
type parsedDomains struct {
	mu      sync.Mutex
	at      time.Time
	domains []string
}

func (p *parsedDomains) get(ctx context.Context, s *Server) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.domains != nil && time.Since(p.at) < parsedDomainsTTL {
		return p.domains, nil
	}
	// Первыми — источники с наибольшим числом публикаций за 30 дней: они чаще попадают в выдачу, а в запрос
	// помещается только часть исключений (websearch.WithExclusions).
	rows, err := s.db.Query(ctx, `SELECT s.url FROM sources s WHERE s.enabled AND s.kind = 'rss'
		ORDER BY (SELECT count(*) FROM news n WHERE n.source_id = s.id AND n.fetched_at > now() - interval '30 days') DESC,
			s.trust DESC, s.id`)
	if err != nil {
		return p.domains, err
	}
	feeds, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return p.domains, err
	}
	domains := []string{}
	for _, feed := range feeds {
		u, err := url.Parse(feed)
		if err != nil || u.Hostname() == "" {
			continue
		}
		if d := websearch.RegistrableDomain(u.Hostname()); !slices.Contains(domains, d) {
			domains = append(domains, d)
		}
	}
	p.domains, p.at = domains, time.Now()
	return domains, nil
}
