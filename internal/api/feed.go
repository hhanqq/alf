package api

import (
	"alf/internal/production"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"alf/internal/demo"
	"alf/internal/mlapi"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

func roleTitle(role string) string { return taxonomy.RoleTitle[role] }

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	// Пользователи без пароля войти не могут: в подсказке на странице входа их нет.
	rows, err := s.db.Query(r.Context(), `
		SELECT u.id, u.login, u.display_name, u.role, u.roles, u.company_id, coalesce(c.okved_name, ''), coalesce(c.region, '')
		FROM users u JOIN companies c ON c.id = u.company_id WHERE u.password_hash IS NOT NULL AND u.disabled_at IS NULL ORDER BY u.id`)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	users, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var (
			u     User
			roles []string
		)
		err := row.Scan(&u.ID, &u.Login, &u.DisplayName, &u.Role, &roles, &u.CompanyID, &u.Company, &u.Region)
		u.Roles = roleOptions(u.Role, roles)
		u.RoleTitle = roleTitle(u.Role)
		return u, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, users)
}

const badCredentials = "Неверный логин или пароль"

// dummyHash — с ним сравнивается пароль неизвестного логина: ответ занимает столько же времени,
// и по нему нельзя узнать, существует ли логин.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	return h
})

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Mode     string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	mode, validMode := sessionMode(req.Mode)
	if !validMode {
		httpError(w, 400, "Выберите доступный режим")
		return
	}
	var hash *string
	err := s.db.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE login = $1 AND disabled_at IS NULL`, req.Login).Scan(&hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.serverError(w, r, err)
		return
	}
	stored := dummyHash()
	if hash != nil {
		stored = []byte(*hash)
	}
	if bcrypt.CompareHashAndPassword(stored, []byte(req.Password)) != nil || hash == nil {
		httpError(w, http.StatusUnauthorized, badCredentials)
		return
	}
	u, err := s.userByLogin(r.Context(), req.Login, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	switch {
	case u.Viewer:
		mode = modeSaved
	case u.Login == demo.BankLogin:
		mode = modeLive
		u.RoleSelected = false
	default:
		// Company logins explicitly select their role after signing in.
		if c, ok := demo.CompanyByID(u.CompanyID); (ok && c.Login == u.Login) || u.Companies > 1 {
			u.RoleSelected = false
		}
	}
	if err := s.setUserMode(r.Context(), &u, mode); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.setSession(w, u)
	writeJSON(w, u)
}

func (s *Server) logout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, u User) { writeJSON(w, u) }

type exposureView struct {
	profile.Exposure
	Title string `json:"title"`
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request, u User) {
	f, text, err := s.companyFeatures(r.Context(), u.CompanyID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	exposures := make([]exposureView, len(f.Exposures))
	for i, e := range f.Exposures {
		exposures[i] = exposureView{Exposure: e, Title: taxonomy.FactorTitle[e.Factor]}
	}
	writeJSON(w, map[string]any{"company_id": u.CompanyID, "text": text, "features": f, "exposures": exposures})
}

func (s *Server) companyFeatures(ctx context.Context, companyID string) (profile.Features, string, error) {
	var (
		f    profile.Features
		raw  []byte
		text string
	)
	err := s.db.QueryRow(ctx, `SELECT features, profile_text FROM company_profiles WHERE company_id = $1`, companyID).
		Scan(&raw, &text)
	if err != nil {
		return f, "", err
	}
	return f, text, json.Unmarshal(raw, &f)
}

type feedItem struct {
	ProductClaim     *mlapi.Claim        `json:"product_claim,omitempty"`
	IsManual         bool                `json:"is_manual,omitempty"`
	StoryID          int64               `json:"story_id"`
	NewsID           int64               `json:"news_id"`
	Title            string              `json:"title"`
	Summary          string              `json:"summary"`
	Source           string              `json:"source"`
	SourceID         string              `json:"source_id"`
	URL              string              `json:"url"`
	PublishedAt      time.Time           `json:"published_at"`
	Score            float64             `json:"score"`
	Relevance        mlapi.ToolRelevance `json:"relevance"`
	Factors          []string            `json:"factors"`
	EventType        string              `json:"event_type"`
	Sources          int                 `json:"sources"` // сколько публикаций в сюжете
	InsightID        *int64              `json:"insight_id"`
	InsightUpdatedAt *time.Time          `json:"insight_updated_at,omitempty"`
	Signal           *companySignal      `json:"company_signal,omitempty"`
	Assessment       *assessmentView     `json:"assessment,omitempty"`
	// RunStatus — последний запуск разбора сюжета в этом контексте (компания и роль): running, done, failed,
	// cancelled; null — разбор не запускали. Вместе с insight_id даёт состояние «готовим / готов / ошибка».
	RunStatus *string `json:"run_status"`
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request, u User) {
	query := r.URL.Query()
	ids := query["story_id"]
	if len(ids) > 100 {
		httpError(w, 400, "За запрос доступны до 100 событий")
		return
	}
	var selection feedSelection
	for _, raw := range ids {
		id, ok := parseID(raw)
		if !ok {
			httpError(w, 400, "неверный идентификатор события")
			return
		}
		selection.storyIDs = append(selection.storyIDs, id)
	}
	period, view := query.Get("period"), query.Get("view")
	if period != "" && period != "week" && period != "all" {
		httpError(w, 400, "Неизвестный период публикаций")
		return
	}
	if view != "" && view != "report" {
		httpError(w, 400, "Неизвестный вид ленты")
		return
	}
	selection.archive = period == "all" || len(ids) > 0
	selection.report = view == "report"
	items, err := s.feedItems(r.Context(), u, queryInt(r, "limit", 20, 100), selection)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, items)
}

// Role priority of the underlying candidates, before editorial selection.
const feedPriorityOrder = `coalesce(
			CASE WHEN jsonb_typeof(f.score_breakdown->'priority') = 'number'
				THEN (f.score_breakdown->>'priority')::double precision END,
			f.score + CASE
			WHEN $2='chief_accountant' AND (e.factors[1]='tax_regulation' OR e.event_type IN ('tax','regulation')) THEN 0.15
			WHEN $2='treasurer' AND (e.factors[1] IN ('key_rate','fx','finance') OR e.event_type IN ('monetary_policy','fx','markets')) THEN 0.15
			WHEN $2='cfo' AND (e.factors[1] IN ('key_rate','fx','tax_regulation','inflation','finance') OR e.event_type IN ('monetary_policy','fx','tax','markets')) THEN 0.15
			WHEN $2='hr_director' AND (e.factors[1]='labor_market' OR e.event_type='labor') THEN 0.15
			WHEN $2='logistics_head' AND e.factors[1]='logistics' THEN 0.15
			WHEN $2='foreign_trade_head' AND (e.factors[1] IN ('trade_sanctions','fx') OR e.event_type IN ('trade','tariffs')) THEN 0.15
			WHEN $2='commercial_director' AND (e.factors[1]='consumer_demand' OR e.event_type='demand') THEN 0.15
			WHEN $2='procurement_head' AND (e.factors[1] IN ('logistics','trade_sanctions') OR e.event_type='commodity_prices') THEN 0.15
			ELSE 0 END) DESC, f.score DESC, coalesce(n.published_at, n.fetched_at) DESC, n.id DESC`

type feedSelection struct {
	archive  bool
	report   bool
	storyIDs []int64
}

type feedCandidate struct {
	feedItem
	confirmedFacts []mlapi.ConfirmedFact
	full           *mlapi.Insight
	hasAssessment  bool
}

func (s *Server) feedItems(ctx context.Context, u User, limit int, selection feedSelection) ([]feedItem, error) {
	var versions []string
	// The live prompt version controls regeneration, not visibility of an
	// already saved report. Saved readers cannot regenerate a report and
	// should see the same snapshot before and after any live ML request.
	if u.Mode != modeSaved {
		versions = s.insightVersions(ctx)
	}
	explicit := selection.report || len(selection.storyIDs) > 0
	batchSize := limit
	if !explicit {
		batchSize = max(16, limit)
	}
	items := make([]feedItem, 0, limit)
	seen := []int64{}
	for {
		page, err := s.feedCandidates(ctx, u, selection, versions, seen, batchSize)
		if err != nil {
			return nil, err
		}
		if err := s.prepareFeedSignals(ctx, u, page); err != nil {
			return nil, err
		}
		for _, c := range page {
			if explicit || c.IsManual || c.Signal != nil || (c.InsightID == nil && !c.hasAssessment && c.Assessment == nil) {
				items = append(items, c.feedItem)
				if len(items) == limit {
					return items, nil
				}
			}
			seen = append(seen, c.StoryID)
		}
		if len(page) < batchSize || explicit {
			return items, nil
		}
	}
}

func (s *Server) feedCandidates(ctx context.Context, u User, selection feedSelection, versions []string, seen []int64, limit int) ([]feedCandidate, error) {
	rows, err := s.db.Query(ctx, `
		SELECT f.story_id, n.id, n.title, coalesce(n.summary, ''), src.name, src.id, CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE `+publicationURLSQL+` END,
			coalesce(n.published_at, n.fetched_at), f.score::float8, f.score_breakdown,
			e.factors, coalesce(e.event_type, ''),
			(SELECT count(*) FROM news x WHERE x.story_id = f.story_id AND `+production.NewsSQL("x")+`), m.story_id IS NOT NULL,
			i.id, i.payload, i.created_at, i.applied_context, q.story_id IS NOT NULL,
			(SELECT ar.status FROM agent_runs ar WHERE ar.company_id = f.company_id AND ar.user_role = f.user_role
			 AND ar.story_id = f.story_id AND ar.kind = 'insight' ORDER BY ar.id DESC LIMIT 1)
		FROM feed_items f
		JOIN news n ON n.id = f.news_id
		JOIN sources src ON src.id = n.source_id
		JOIN news_enrichment e ON e.news_id = n.id
		LEFT JOIN manual_events m ON m.story_id=f.story_id
		LEFT JOIN company_profiles p ON p.company_id = f.company_id
		LEFT JOIN LATERAL (SELECT i.id, i.payload, i.created_at, i.applied_context FROM insights i
			 WHERE i.story_id = f.story_id AND i.company_id = f.company_id AND i.user_role = f.user_role AND coalesce(i.base_profile_hash,i.profile_hash) = p.profile_hash
			 AND ($4::boolean AND `+production.ModelSQL("i.model")+`)`+cachedInsightContentSQL(s, "n", u)+savedCreatedSQL("i", u)+` AND `+insightVersionSQL("6")+`
			 ORDER BY i.id DESC LIMIT 1) i ON true
		LEFT JOIN impact_assessments q ON q.company_id=f.company_id AND q.user_role=f.user_role
			AND q.story_id=f.story_id AND q.news_id=n.id AND q.profile_hash=p.profile_hash
			AND q.prompt_version=$9 AND q.news_hash=`+assessmentNewsHashSQL+` AND `+production.ModelSQL("q.model")+savedCreatedSQL("q", u)+`
		WHERE f.company_id = $1 AND f.user_role = $2 AND (m.story_id IS NULL OR (m.company_id=$1 AND m.user_role=$2))
			AND `+production.NewsSQL("n")+` AND coalesce(n.published_at, n.fetched_at) <= now()
			AND ($7::boolean OR (CASE WHEN m.story_id IS NULL THEN n.published_at ELSE n.fetched_at END)
				BETWEEN coalesce($8::timestamptz, now()) - interval '168 hours' AND coalesce($8::timestamptz, now()))
			AND (coalesce(cardinality($5::bigint[]),0)=0 OR f.story_id=ANY($5))
			AND ($11 OR m.story_id IS NOT NULL OR i.id IS NOT NULL OR q.story_id IS NOT NULL
				OR (n.content_scope<>'snippet' AND n.content_status NOT IN ('restricted','unavailable') AND n.content_reason<>'article_not_identified'))
			AND NOT (f.story_id=ANY($10::bigint[])) `+savedNewsSQL("n", u)+savedCreatedSQL("f", u)+`
		-- The historical rule is used for existing feed rows, manual selections and the standalone ML stub.
		ORDER BY `+savedReadyOrder(u)+` `+feedPriorityOrder+` LIMIT NULLIF($3::int, 0)`, u.CompanyID, u.Role, limit, s.cfg.IgnoreStubCache, selection.storyIDs,
		versions, selection.archive, u.SavedAt, assessmentVersion, seen, selection.report || len(selection.storyIDs) > 0)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (feedCandidate, error) {
		var c feedCandidate
		var relevance, payload []byte
		err := row.Scan(&c.StoryID, &c.NewsID, &c.Title, &c.Summary, &c.Source, &c.SourceID, &c.URL,
			&c.PublishedAt, &c.Score, &relevance, &c.Factors, &c.EventType, &c.Sources, &c.IsManual, &c.InsightID,
			&payload, &c.InsightUpdatedAt, &c.confirmedFacts, &c.hasAssessment, &c.RunStatus)
		if err != nil {
			return c, err
		}
		if len(payload) > 0 && !unsafeStoredPayload(payload) {
			var insight mlapi.Insight
			if json.Unmarshal(payload, &insight) == nil {
				c.full = &insight
			}
		}
		return c, json.Unmarshal(relevance, &c.Relevance)
	})
}

type storyNews struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
}

// story — публикации сюжета: переход к первоисточникам.
func (s *Server) story(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	rows, err := s.db.Query(r.Context(), `
		SELECT n.id, n.title, coalesce(n.summary, ''), src.name, CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE `+publicationURLSQL+` END, coalesce(n.published_at, n.fetched_at)
		FROM news n JOIN sources src ON src.id = n.source_id
		LEFT JOIN manual_events m ON m.story_id=n.story_id
		WHERE n.story_id = $1 AND `+production.NewsSQL("n")+` `+savedNewsSQL("n", u)+` AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3)) ORDER BY n.published_at`, id, u.CompanyID, u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (storyNews, error) {
		var n storyNews
		err := row.Scan(&n.ID, &n.Title, &n.Summary, &n.Source, &n.URL, &n.PublishedAt)
		return n, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(list) == 0 {
		httpError(w, http.StatusNotFound, "Событие недоступно")
		return
	}
	writeJSON(w, map[string]any{"story_id": id, "news": list})
}

// market — рыночные данные ЦБ и прогнозы банка: «другой разрез» для интерфейса.
func (s *Server) market(w http.ResponseWriter, r *http.Request, _ User) {
	indicator := r.URL.Query().Get("indicator")
	if indicator == "" {
		indicator = "key_rate"
	}
	days := queryInt(r, "days", 90, 365)
	m, err := s.marketData(r.Context(), indicator, days)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	forecasts, err := s.forecasts(r.Context(), indicator+"_eop")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"market": m, "forecasts": forecasts})
}

type analyticsDoc struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	PublishedOn string   `json:"published_on"`
	Topic       string   `json:"topic"`
	Factors     []string `json:"factors"`
	Stale       bool     `json:"stale"`
	Chunks      int      `json:"chunks"`
}

func (s *Server) analyticsDocs(w http.ResponseWriter, r *http.Request, _ User) {
	rows, err := s.db.Query(r.Context(), `
		SELECT d.id, d.title, d.published_on::text, d.topic, d.factors, d.stale,
			(SELECT count(*) FROM analytics_chunks c WHERE c.doc_id = d.id)
		FROM analytics_docs d ORDER BY d.published_on DESC`)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	docs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (analyticsDoc, error) {
		var d analyticsDoc
		err := row.Scan(&d.ID, &d.Title, &d.PublishedOn, &d.Topic, &d.Factors, &d.Stale, &d.Chunks)
		return d, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, docs)
}

// metrics — мониторинг качества: конвейер, обратная связь, обоснованность разборов, расход LLM.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request, _ User) {
	ctx := r.Context()
	out := map[string]any{}

	pipeline, err := s.countBy(ctx, `SELECT status, count(*) FROM news GROUP BY status`)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out["news_by_status"] = pipeline

	var (
		insights, runsFailed, likes, dislikes  int
		avgConfidence, spentToday, avgStepsRun float64
		claims, droppedClaims, bankViewEmpty   int
		sourcesErrors                          int
	)
	// bank_view может быть JSON null или отсутствовать: такие разборы тоже считаются без позиции банка.
	err = s.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM insights),
			(SELECT count(*) FROM agent_runs WHERE status = 'failed'),
			(SELECT count(*) FROM feedback WHERE rating = 1),
			(SELECT count(*) FROM feedback WHERE rating = -1),
			(SELECT coalesce(avg((payload->>'confidence')::float8), 0) FROM insights),
			(SELECT coalesce(sum(cost_rub), 0)::float8 FROM llm_usage
			 WHERE created_at >= date_trunc('day', now() AT TIME ZONE 'Europe/Moscow') AT TIME ZONE 'Europe/Moscow'),
			(SELECT coalesce(avg(c), 0) FROM (SELECT count(*) c FROM agent_steps GROUP BY run_id) x),
			(SELECT coalesce(sum((validation->>'claims')::int), 0) FROM insights),
			(SELECT coalesce(sum((validation->>'dropped')::int), 0) FROM insights),
			(SELECT count(*) FROM insights WHERE coalesce(jsonb_array_length(
				CASE WHEN jsonb_typeof(payload->'bank_view') = 'array' THEN payload->'bank_view' END), 0) = 0),
			(SELECT count(*) FROM sources WHERE enabled AND last_error IS NOT NULL)`).
		Scan(&insights, &runsFailed, &likes, &dislikes, &avgConfidence, &spentToday, &avgStepsRun,
			&claims, &droppedClaims, &bankViewEmpty, &sourcesErrors)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	grounded := 1.0
	if claims > 0 {
		grounded = float64(claims-droppedClaims) / float64(claims)
	}
	out["insights"] = map[string]any{
		"total": insights, "failed_runs": runsFailed, "avg_confidence": avgConfidence,
		"avg_agent_steps": avgStepsRun, "claims": claims, "dropped_claims": droppedClaims,
		"grounded_share": grounded, "without_bank_view": bankViewEmpty,
	}
	out["feedback"] = map[string]int{"likes": likes, "dislikes": dislikes}
	out["llm_spent_today_rub"] = spentToday
	out["sources_with_errors"] = sourcesErrors

	reasons, err := s.countBy(ctx, `SELECT coalesce(reason, ''), count(*) FROM feedback WHERE rating = -1 GROUP BY 1`)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out["dislike_reasons"] = reasons

	if out["latency"], err = s.latencyMetrics(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, out)
}

// runLatency — скорость успешных запусков одного типа. Процентили в мс; нет данных — null.
type runLatency struct {
	Count          int      `json:"count"`
	TotalP50Ms     *int64   `json:"total_p50_ms"`
	TotalP95Ms     *int64   `json:"total_p95_ms"`
	FirstStepP50Ms *int64   `json:"first_step_p50_ms"` // от старта до первого шага агента
	FirstStepP95Ms *int64   `json:"first_step_p95_ms"`
	AvgLLMCalls    *float64 `json:"avg_llm_calls"`
	AvgCostRub     *float64 `json:"avg_cost_rub"`
}

type stepLatency struct {
	Count int    `json:"count"`
	P50Ms *int64 `json:"p50_ms"`
	P95Ms *int64 `json:"p95_ms"`
}

type latencyView struct {
	Days  int                    `json:"days"`
	Runs  map[string]runLatency  `json:"runs"`  // insight, chat, research
	Steps map[string]stepLatency `json:"steps"` // по виду шага; только шаги с duration_ms
}

// latencyMetrics — p50 и p95 полного времени и времени до первого шага по завершённым за неделю запускам,
// число вызовов модели и стоимость на запуск; длительность этапов — из duration_ms шагов.
func (s *Server) latencyMetrics(ctx context.Context) (latencyView, error) {
	v := latencyView{Days: 7, Runs: map[string]runLatency{"insight": {}, "chat": {}, "research": {}}, Steps: map[string]stepLatency{}}
	rows, err := s.db.Query(ctx, `
		WITH r AS (
			SELECT ar.kind, ar.cost_rub, s.llm,
				extract(epoch FROM ar.finished_at - ar.started_at) * 1000 AS total_ms,
				extract(epoch FROM s.first_at - ar.started_at) * 1000 AS first_ms
			FROM agent_runs ar
			CROSS JOIN LATERAL (SELECT min(created_at) AS first_at, count(*) FILTER (WHERE kind = 'llm') AS llm
				FROM agent_steps WHERE run_id = ar.id) s
			WHERE ar.status = 'done' AND ar.finished_at IS NOT NULL AND ar.started_at > now() - interval '7 days')
		SELECT kind, count(*),
			round(percentile_cont(0.5) WITHIN GROUP (ORDER BY total_ms))::bigint,
			round(percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms))::bigint,
			round(percentile_cont(0.5) WITHIN GROUP (ORDER BY first_ms))::bigint,
			round(percentile_cont(0.95) WITHIN GROUP (ORDER BY first_ms))::bigint,
			avg(llm)::float8, avg(cost_rub)::float8
		FROM r GROUP BY kind`)
	if err != nil {
		return v, err
	}
	var (
		kind string
		l    runLatency
	)
	_, err = pgx.ForEachRow(rows, []any{&kind, &l.Count, &l.TotalP50Ms, &l.TotalP95Ms, &l.FirstStepP50Ms, &l.FirstStepP95Ms,
		&l.AvgLLMCalls, &l.AvgCostRub}, func() error {
		v.Runs[kind], l = l, runLatency{} // сброс: иначе pgx может переиспользовать указатели прошлой строки
		return nil
	})
	if err != nil {
		return v, err
	}

	rows, err = s.db.Query(ctx, `
		SELECT kind, count(*),
			round(percentile_cont(0.5) WITHIN GROUP (ORDER BY duration_ms))::bigint,
			round(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms))::bigint
		FROM agent_steps WHERE duration_ms IS NOT NULL AND created_at > now() - interval '7 days'
		GROUP BY kind`)
	if err != nil {
		return v, err
	}
	var st stepLatency
	_, err = pgx.ForEachRow(rows, []any{&kind, &st.Count, &st.P50Ms, &st.P95Ms}, func() error {
		v.Steps[kind], st = st, stepLatency{}
		return nil
	})
	return v, err
}

// countBy — запрос вида SELECT key, count(*) ... GROUP BY 1 в словарь.
func (s *Server) countBy(ctx context.Context, sql string) (map[string]int, error) {
	rows, err := s.db.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	var (
		key string
		n   int
	)
	_, err = pgx.ForEachRow(rows, []any{&key, &n}, func() error {
		out[key] = n
		return nil
	})
	return out, err
}
