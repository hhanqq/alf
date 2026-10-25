package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"alf/internal/mlapi"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

func roleTitle(role string) string { return taxonomy.RoleTitle[role] }

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), `
		SELECT u.id, u.login, u.display_name, u.role, u.company_id, coalesce(c.okved_name, ''), coalesce(c.region, '')
		FROM users u JOIN companies c ON c.id = u.company_id ORDER BY u.company_id, u.id`)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	users, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		err := row.Scan(&u.ID, &u.Login, &u.DisplayName, &u.Role, &u.CompanyID, &u.Company, &u.Region)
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
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, "неверный запрос")
		return
	}
	var hash *string
	err := s.db.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE login = $1`, req.Login).Scan(&hash)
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
	u, err := s.userByLogin(r.Context(), req.Login)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.seal(purposeSession, u.Login), Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600,
	})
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
	IsManual    bool                `json:"is_manual,omitempty"`
	StoryID     int64               `json:"story_id"`
	NewsID      int64               `json:"news_id"`
	Title       string              `json:"title"`
	Summary     string              `json:"summary"`
	Source      string              `json:"source"`
	SourceID    string              `json:"source_id"`
	URL         string              `json:"url"`
	PublishedAt time.Time           `json:"published_at"`
	Score       float64             `json:"score"`
	Relevance   mlapi.ToolRelevance `json:"relevance"`
	Factors     []string            `json:"factors"`
	EventType   string              `json:"event_type"`
	Sources     int                 `json:"sources"` // сколько публикаций в сюжете
	InsightID   *int64              `json:"insight_id"`
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request, u User) {
	limit := queryInt(r, "limit", 20, 100)
	rows, err := s.db.Query(r.Context(), `
		SELECT f.story_id, n.id, n.title, coalesce(n.summary, ''), src.name, src.id, CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE n.url END,
			coalesce(n.published_at, n.fetched_at), f.score::float8, f.score_breakdown,
			e.factors, coalesce(e.event_type, ''),
			(SELECT count(*) FROM news x WHERE x.story_id = f.story_id), m.story_id IS NOT NULL,
			(SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id = f.company_id
			 WHERE i.story_id = f.story_id AND i.user_role = f.user_role AND i.profile_hash = p.profile_hash
			 AND (NOT $4::boolean OR i.model <> 'rules-stub')
			 ORDER BY i.id DESC LIMIT 1)
		FROM feed_items f
		JOIN news n ON n.id = f.news_id
		JOIN sources src ON src.id = n.source_id
		JOIN news_enrichment e ON e.news_id = n.id
		LEFT JOIN manual_events m ON m.story_id=f.story_id
		WHERE f.company_id = $1 AND f.user_role = $2 AND (m.story_id IS NULL OR (m.company_id=$1 AND m.user_role=$2))
		ORDER BY f.score DESC LIMIT $3`, u.CompanyID, u.Role, limit, s.cfg.IgnoreStubCache)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (feedItem, error) {
		var (
			it  feedItem
			raw []byte
		)
		err := row.Scan(&it.StoryID, &it.NewsID, &it.Title, &it.Summary, &it.Source, &it.SourceID, &it.URL,
			&it.PublishedAt, &it.Score, &raw, &it.Factors, &it.EventType, &it.Sources, &it.IsManual, &it.InsightID)
		if err == nil {
			err = json.Unmarshal(raw, &it.Relevance)
		}
		return it, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, items)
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
		SELECT n.id, n.title, coalesce(n.summary, ''), src.name, CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE n.url END, coalesce(n.published_at, n.fetched_at)
		FROM news n JOIN sources src ON src.id = n.source_id
		LEFT JOIN manual_events m ON m.story_id=n.story_id
		WHERE n.story_id = $1 AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3)) ORDER BY n.published_at`, id, u.CompanyID, u.Role)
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
	writeJSON(w, out)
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
