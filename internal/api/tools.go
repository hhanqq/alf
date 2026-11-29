package api

import (
	"alf/internal/production"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

// run — запуск агента, к которому привязан токен Tool API.
type run struct {
	Mode      string
	ID        int64
	CompanyID string
	Role      string
	StoryID   int64
	NewsID    int64
	Kind      string // insight, chat, research, assessment
	Status    string // running, done, failed, cancelled
}

// badRequest — ошибка в параметрах вызова инструмента: ответ 400 вместо 500.
type badRequest string

func (e badRequest) Error() string { return string(e) }

// registerTools — Tool API: только чтение, данные ограничены компанией запуска, каждый вызов журналируется.
func (s *Server) registerTools(mux *http.ServeMux) {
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
				if bad, ok := errors.AsType[badRequest](err); ok {
					httpError(w, http.StatusBadRequest, bad.Error())
					return
				}
				if errors.Is(err, pgx.ErrNoRows) {
					httpError(w, http.StatusNotFound, "не найдено")
					return
				}
				s.log.Error("tool failed", "tool", name, "run", rn.ID, "err", err)
				httpError(w, http.StatusInternalServerError, "ошибка инструмента")
				return
			}
			writeJSON(w, result)
		})
	}

	tool("news", func(r *http.Request, rn run) (any, error) { return s.toolNews(r.Context(), rn.NewsID, rn) })
	tool("news_fulltext", func(r *http.Request, rn run) (any, error) { return s.fulltextNews(r.Context(), rn.NewsID, rn) })
	tool("news_corpus", s.toolNewsCorpus)
	tool("general_news", func(r *http.Request, rn run) (any, error) {
		return s.generalNews(r.Context(), rn.CompanyID, rn.Role)
	})
	tool("related_news", s.toolRelatedNews)
	tool("company_profile", s.toolProfile)
	tool("relevance", s.toolRelevance)
	tool("counterparties", s.toolCounterparties)
	tool("analytics_corpus", s.toolAnalyticsCorpus)
	tool("bank_forecasts", func(r *http.Request, _ run) (any, error) {
		return s.forecasts(r.Context(), r.URL.Query().Get("indicator"))
	})
	tool("market_data", func(r *http.Request, _ run) (any, error) {
		return s.marketData(r.Context(), r.URL.Query().Get("indicator"), queryInt(r, "days", 30, 365))
	})
	// Веб-поиск и загрузка страниц: свои статусы ответа (лимит, сбой провайдера), журнал запросов в web_requests.
	s.registerWebTools(mux)

	mux.HandleFunc("POST /internal/tools/log_step", func(w http.ResponseWriter, r *http.Request) {
		rn, err := s.toolRun(r)
		if err != nil {
			httpError(w, http.StatusUnauthorized, err.Error())
			return
		}
		var st mlapi.LogStep
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&st); err != nil {
			httpError(w, http.StatusBadRequest, "неверный шаг")
			return
		}
		if msg := checkStep(st); msg != "" {
			httpError(w, http.StatusBadRequest, msg)
			return
		}
		if err := s.logStep(r.Context(), rn.ID, st); err != nil {
			s.serverError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// maxStepCost — предел numeric(10, 4) в agent_steps и llm_usage.
const maxStepCost = 1e6

func checkStep(st mlapi.LogStep) string {
	switch {
	case !slices.Contains([]string{"plan", "search", "llm", "check", "final"}, st.Kind):
		return "kind: plan, search, llm, check, final"
	case st.TokensIn < 0 || st.TokensOut < 0 || st.TokensIn > math.MaxInt32 || st.TokensOut > math.MaxInt32:
		return "tokens_in, tokens_out: от 0 до 2^31-1"
	case st.CostRub < 0 || st.CostRub >= maxStepCost:
		return "cost_rub: от 0 до 999999"
	case st.DurationMs < 0 || st.DurationMs > 3_600_000: // дольше часа не живёт токен запуска
		return "duration_ms: от 0 до 3600000"
	}
	return ""
}

func (s *Server) toolRun(r *http.Request) (run, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return run{}, errors.New("нужен токен запуска")
	}
	value, ok := s.verify(purposeTool, token)
	if !ok {
		return run{}, errors.New("неверный токен")
	}
	idText, ok := strings.CutPrefix(value, "run:")
	if !ok {
		return run{}, errors.New("неверный токен")
	}
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return run{}, errors.New("неверный токен")
	}
	var rn run
	err = s.db.QueryRow(r.Context(), `
		SELECT ar.id, ar.company_id, coalesce(ar.user_role, u.role, 'cfo'), coalesce(ar.story_id, 0), coalesce(ar.news_id, 0), ar.kind, ar.status
		FROM agent_runs ar LEFT JOIN users u ON u.id = ar.user_id
		WHERE ar.id = $1 AND ar.started_at > now() - interval '1 hour'`, id).
		Scan(&rn.ID, &rn.CompanyID, &rn.Role, &rn.StoryID, &rn.NewsID, &rn.Kind, &rn.Status)
	if err != nil {
		return run{}, errors.New("запуск не найден или истёк")
	}
	return rn, nil
}

// insertStep — шаг агента с очередным номером в рамках запуска. При параллельных вызовах номера могут
// совпасть: трасса упорядочивается по (seq, id).
const insertStep = `
	INSERT INTO agent_steps (run_id, seq, kind, tool, args, result, error, tokens_in, tokens_out, cost_rub, duration_ms)
	VALUES ($1, (SELECT coalesce(max(seq), 0) + 1 FROM agent_steps WHERE run_id = $1), $2, $3, $4, $5, $6, $7, $8, $9, $10)`

func (s *Server) logToolCall(ctx context.Context, runID int64, name string, args map[string][]string, result any, callErr error, took time.Duration) {
	flat := map[string]string{}
	for k, v := range args {
		flat[k] = strings.Join(v, ",")
	}
	argsJSON, _ := json.Marshal(flat)
	resultJSON, _ := json.Marshal(result)
	if len(resultJSON) > 4000 {
		resultJSON, _ = json.Marshal(map[string]any{"truncated": true, "bytes": len(resultJSON), "preview": string(resultJSON[:1500])})
	}
	var errText *string
	if callErr != nil {
		errText = new(callErr.Error())
	}
	if _, err := s.db.Exec(ctx, insertStep, runID, "tool", name, argsJSON, resultJSON, errText, 0, 0, 0, took.Milliseconds()); err != nil {
		s.log.Warn("log tool call", "run", runID, "err", err)
	}
}

// logStep пишет шаг в трассу и расход в llm_usage независимо друг от друга: сбой журнала не теряет расход.
// Ошибка журнала только логируется (как у вызовов инструментов), иначе повтор шага ML учёл бы расход дважды.
func (s *Server) logStep(ctx context.Context, runID int64, st mlapi.LogStep) error {
	detail, _ := json.Marshal(map[string]any{"title": st.Title, "detail": st.Detail, "model": st.Model})
	var duration *int // ML не прислал длительность — NULL, а не ноль: в процентили не попадает
	if st.DurationMs > 0 {
		duration = &st.DurationMs
	}
	if _, err := s.db.Exec(ctx, insertStep, runID, st.Kind, nil, nil, detail, nil, st.TokensIn, st.TokensOut, st.CostRub, duration); err != nil {
		s.log.Warn("log step", "run", runID, "kind", st.Kind, "err", err)
	}
	if st.TokensIn+st.TokensOut == 0 && st.CostRub == 0 {
		return nil
	}
	_, err := s.db.Exec(ctx, `INSERT INTO llm_usage (model, purpose, tokens_in, tokens_out, cost_rub, run_id)
		VALUES ($1, $2, $3, $4, $5, $6)`, st.Model, st.Kind, st.TokensIn, st.TokensOut, st.CostRub, runID)
	return err
}

func (s *Server) toolNews(ctx context.Context, id int64, actors ...run) (mlapi.ToolNews, error) {
	var actor run
	if len(actors) > 0 {
		actor = actors[0]
	}
	return readToolNews(ctx, s.db, id, actor)
}

func readToolNews(ctx context.Context, db rowQuerier, id int64, actor run) (mlapi.ToolNews, error) {
	var isManual bool
	var (
		n         mlapi.ToolNews
		e         mlapi.Enrichment
		entities  []byte
		facts     []byte
		divisions []int16
		imp       *float32
		event     *string
		model     *string
		relevant  *bool
	)
	err := db.QueryRow(ctx, `
		SELECT n.id, n.title, coalesce(n.summary, ''), coalesce(n.body, ''), src.name, CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE `+publicationURLSQL+` END,
			coalesce(n.published_at, n.fetched_at),
			e.relevant, e.event_type, e.factors, e.okved_sections, e.okved_divisions, e.countries, e.currencies,
			e.commodities, e.entities, e.key_facts, e.importance, e.model, m.story_id IS NOT NULL, e.markets, coalesce(e.impact, ''),
			coalesce(to_char(e.effective_date, 'YYYY-MM-DD'), ''),
			n.content_scope,n.content_origin,n.content_status,n.content_reason,n.content_url,n.content_fetched_at,n.content_truncated,`+newsHashSQL("n")+`
		FROM news n JOIN sources src ON src.id = n.source_id
		LEFT JOIN news_enrichment e ON e.news_id = n.id
		LEFT JOIN manual_events m ON m.news_id=n.id
		WHERE n.id = $1 AND `+production.NewsSQL("n")+` AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3))`, id, actor.CompanyID, actor.Role).
		Scan(&n.ID, &n.Title, &n.Summary, &n.Body, &n.Source, &n.URL, &n.PublishedAt,
			&relevant, &event, &e.Factors, &e.OkvedSections, &divisions, &e.Countries, &e.Currencies,
			&e.Commodities, &entities, &facts, &imp, &model, &isManual, &e.Markets, &e.Impact, &e.EffectiveDate,
			&n.ContentScope, &n.ContentOrigin, &n.ContentStatus, &n.ContentReason, &n.ContentURL, &n.ContentFetchedAt, &n.ContentTruncated, &n.ContentHash)
	if err != nil {
		return n, err
	}
	if isManual {
		n.IsManual = true
		n.ContentOrigin = "user"
		n.ContentStatus = "available"
		n.ContentScope = "partial"
		n.ContentReason = "user_unverified"
		n.Body = "Сведения введены пользователем; внешняя проверка не выполнена. Не считайте их независимо подтверждёнными фактами.\n\n" + n.Body
	}
	n.Ref = fmt.Sprintf("news:%d", n.ID)
	if relevant != nil {
		e.Relevant = *relevant
		if event != nil {
			e.EventType = *event
		}
		for _, d := range divisions {
			e.OkvedDivisions = append(e.OkvedDivisions, int(d))
		}
		json.Unmarshal(entities, &e.Entities) //nolint:errcheck
		json.Unmarshal(facts, &e.KeyFacts)    //nolint:errcheck
		if imp != nil {
			e.Importance = float64(*imp)
		}
		if model != nil {
			e.Model = *model
		}
		if production.ModelAllowed(e.Model) {
			n.Enrichment = &e
		}
	}
	return n, nil
}

// generalNews supplies publication snippets from the current company's role-specific feed.
// Only the run token selects the company and role; clients cannot widen them with query parameters.
func (s *Server) generalNews(ctx context.Context, company, role string) ([]mlapi.ToolNews, error) {
	rows, err := s.db.Query(ctx, `
		SELECT n.id, n.title, left(coalesce(n.summary,''), 1200), coalesce(length(n.summary) > 1200, false),
		       src.name, `+publicationURLSQL+`, coalesce(n.published_at,n.fetched_at)
		FROM feed_items f JOIN news n ON n.id = f.news_id AND n.story_id = f.story_id
		JOIN sources src ON src.id = n.source_id
		WHERE f.company_id=$1 AND f.user_role=$2 AND `+production.NewsSQL("n")+`
		  AND NOT EXISTS (SELECT 1 FROM manual_events m WHERE m.story_id=n.story_id)
		  AND coalesce(n.published_at,n.fetched_at) BETWEEN now() - interval '30 days' AND now()
		ORDER BY coalesce(n.published_at,n.fetched_at) DESC, n.id DESC LIMIT 40`, company, role)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.ToolNews, error) {
		var n mlapi.ToolNews
		err := row.Scan(&n.ID, &n.Title, &n.Summary, &n.ContentTruncated, &n.Source, &n.URL, &n.PublishedAt)
		n.Ref = fmt.Sprintf("news:%d", n.ID)
		n.ContentScope = "snippet"
		return n, err
	})
}

func (s *Server) toolProfile(r *http.Request, rn run) (any, error) {
	var p mlapi.ToolProfile
	err := s.db.QueryRow(r.Context(), `SELECT company_id, profile_text, features FROM company_profiles WHERE company_id = $1`,
		rn.CompanyID).Scan(&p.CompanyID, &p.Text, &p.Features)
	p.Ref = "feature:profile"
	return p, err
}

func (s *Server) toolRelevance(r *http.Request, rn run) (any, error) {
	var raw []byte
	err := s.db.QueryRow(r.Context(), `SELECT score_breakdown FROM feed_items WHERE company_id = $1 AND user_role = $2 AND story_id = $3`,
		rn.CompanyID, rn.Role, rn.StoryID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return mlapi.ToolRelevance{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var rel mlapi.ToolRelevance
	return rel, json.Unmarshal(raw, &rel)
}

func (s *Server) toolCounterparties(r *http.Request, rn run) (any, error) {
	f, _, err := s.companyFeatures(r.Context(), rn.CompanyID)
	if err != nil {
		return nil, err
	}
	var list []profile.Counterparty
	switch direction := r.URL.Query().Get("direction"); direction {
	case "", "recipients":
		list = f.PaymentRecipients
	case "senders":
		list = f.PaymentSenders
	default:
		return nil, badRequest(fmt.Sprintf("direction: recipients или senders, не %q", direction))
	}
	limit := queryInt(r, "limit", 5, 5)
	out := []mlapi.ToolCounterparty{}
	for _, c := range list[:min(limit, len(list))] {
		out = append(out, mlapi.ToolCounterparty{
			Ref: "counterparty:" + c.ID, ID: c.ID, OkvedName: c.OkvedName, Section: c.Section,
			Region: c.Region, AmountRub: c.AmountRub, Share: c.Share,
		})
	}
	return out, nil
}

// toolAnalyticsCorpus отдаёт все фрагменты аналитики банка: индекс и поиск по ним — на стороне ML.
// Корпус общий для всех компаний, поэтому доступен по токену любого запуска. Версия — отпечаток содержимого:
// ML перестраивает индекс, только если она изменилась.
func (s *Server) toolAnalyticsCorpus(r *http.Request, _ run) (any, error) {
	rows, err := s.db.Query(r.Context(), `
		SELECT c.id, d.id, d.title, d.factors, d.published_on::text, d.stale, c.page, c.kind, c.origin, c.content
		FROM analytics_chunks c JOIN analytics_docs d ON d.id = c.doc_id
		ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	chunks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.ToolChunk, error) {
		var (
			c  mlapi.ToolChunk
			id int64
		)
		err := row.Scan(&id, &c.DocID, &c.DocTitle, &c.DocFactors, &c.PublishedOn, &c.Stale, &c.Page, &c.Kind, &c.Origin, &c.Content)
		c.Ref = fmt.Sprintf("chunk:%d", id)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, c := range chunks {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%v\x00%v\x00%s\x00", c.Ref, c.DocTitle, c.PublishedOn, c.Stale, c.DocFactors, c.Content)
	}
	return mlapi.ToolCorpus{Version: hex.EncodeToString(h.Sum(nil))[:16], Chunks: chunks}, nil
}

func (s *Server) forecasts(ctx context.Context, indicator string) ([]mlapi.ToolForecast, error) {
	rows, err := s.db.Query(ctx, `
		SELECT f.id, f.indicator, f.period, f.value::float8, f.unit, d.id, d.title, f.page, coalesce(f.note, '')
		FROM bank_forecasts f JOIN analytics_docs d ON d.id = f.doc_id
		WHERE $1 = '' OR f.indicator = $1 ORDER BY f.indicator, f.period`, indicator)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.ToolForecast, error) {
		var (
			f  mlapi.ToolForecast
			id int64
		)
		err := row.Scan(&id, &f.Indicator, &f.Period, &f.Value, &f.Unit, &f.DocID, &f.DocTitle, &f.Page, &f.Note)
		f.Ref = fmt.Sprintf("forecast:%d", id)
		return f, err
	})
}

func (s *Server) marketData(ctx context.Context, indicator string, days int) (mlapi.ToolMarket, error) {
	m := mlapi.ToolMarket{Ref: "market:" + indicator, Indicator: indicator, Points: []mlapi.MarketPoint{}}
	rows, err := s.db.Query(ctx, `
		SELECT date::text, value::float8 FROM market_data
		WHERE indicator = $1 AND source='cbr' AND date > current_date - $2::int ORDER BY date`, indicator, days)
	if err != nil {
		return m, err
	}
	m.Points, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.MarketPoint, error) {
		var p mlapi.MarketPoint
		err := row.Scan(&p.Date, &p.Value)
		return p, err
	})
	return m, err
}
