package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"alf/internal/production"
	"github.com/jackc/pgx/v5"
)

func viewerRouteAllowed(pattern string) bool {
	switch pattern {
	case "GET /api/me", "GET /api/session/roles", "POST /api/session/role",
		"GET /api/session/companies", "POST /api/session/company", "POST /api/public/chat":
		return true
	default:
		return false
	}
}

type publicChatExcerpt struct {
	Title string    `json:"title"`
	Text  string    `json:"text"`
	URL   string    `json:"url"`
	Date  time.Time `json:"date"`
}

func (s *Server) publicChat(w http.ResponseWriter, r *http.Request, u User) {
	if !u.Viewer {
		httpError(w, http.StatusForbidden, "Этот чат предназначен для участников показа")
		return
	}
	var input struct {
		Question string `json:"question"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		httpError(w, http.StatusBadRequest, "Введите вопрос")
		return
	}
	question := strings.TrimSpace(input.Question)
	if n := utf8.RuneCountInString(question); n == 0 || n > 500 {
		httpError(w, http.StatusBadRequest, "Введите вопрос длиной до 500 символов")
		return
	}
	select {
	case s.publicChatSlots <- struct{}{}:
		defer func() { <-s.publicChatSlots }()
	default:
		w.Header().Set("Retry-After", "2")
		httpError(w, http.StatusTooManyRequests, "Сейчас много запросов. Попробуйте через несколько секунд.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	cutoff, err := time.Parse(time.RFC3339Nano, s.cfg.PublicDemoSnapshotAt)
	if err != nil || cutoff.IsZero() || cutoff.After(time.Now()) {
		httpError(w, http.StatusServiceUnavailable, "Готовые материалы для показа ещё не опубликованы")
		return
	}
	windowStart := cutoff.Add(-7 * 24 * time.Hour)
	items, err := s.publicChatSearch(ctx, u, windowStart, cutoff, question)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		httpError(w, http.StatusServiceUnavailable, "Поиск занял слишком много времени. Попробуйте ещё раз.")
	case err != nil:
		s.serverError(w, r, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, map[string]any{"excerpts": items, "captured_at": cutoff})
	}
}

// Search only the dated, prepared reports. Limit the candidate set before doing
// text search so a question cannot start model work or scan the whole corpus.
func (s *Server) publicChatSearch(ctx context.Context, u User, windowStart, cutoff time.Time, question string) ([]publicChatExcerpt, error) {
	rows, err := s.db.Query(ctx, `
		WITH query AS (
			SELECT string_agg(quote_literal(word), ' | ')::tsquery AS terms
			FROM (SELECT unnest(tsvector_to_array(to_tsvector('russian',$5))) AS word LIMIT 24) words
		), prepared AS MATERIALIZED (
			SELECT i.id, i.story_id, i.payload, n.title, n.summary, n.url, coalesce(n.published_at,n.fetched_at) AS date
			FROM insights i
			LEFT JOIN agent_runs ar ON ar.id=i.agent_run_id
			LEFT JOIN feed_items f ON f.company_id=i.company_id AND f.user_role=i.user_role AND f.story_id=i.story_id
			JOIN news n ON n.id=coalesce(ar.news_id,f.news_id)
			WHERE i.company_id=$1 AND i.user_role=$2 AND i.created_at BETWEEN $3 AND $4 AND i.context_key=''
			  AND n.fetched_at<=$4 AND coalesce(n.published_at,n.fetched_at) BETWEEN $3 AND $4
			  AND `+production.NewsSQL("n")+` AND `+production.ModelSQL("i.model")+`
			  AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=i.story_id)
			ORDER BY i.created_at DESC,i.id DESC LIMIT 200
		)
		SELECT p.title,left(coalesce(excerpt.text,nullif(p.summary,''),p.payload->>'headline',p.title),500),p.url,p.date
		FROM (SELECT DISTINCT ON (story_id) * FROM prepared ORDER BY story_id,id DESC) p CROSS JOIN query q
		LEFT JOIN LATERAL (
			SELECT item #>> '{}' AS text
			FROM jsonb_path_query(p.payload,'$.what_happened[*].text') item
			WHERE to_tsvector('russian', item #>> '{}') @@ q.terms
			UNION ALL
			SELECT item #>> '{}' AS text
			FROM jsonb_path_query(p.payload,'$.risks[*].text') item
			WHERE to_tsvector('russian', item #>> '{}') @@ q.terms
			UNION ALL
			SELECT item #>> '{}' AS text
			FROM jsonb_path_query(p.payload,'$.opportunities[*].text') item
			WHERE to_tsvector('russian', item #>> '{}') @@ q.terms
			LIMIT 1
		) excerpt ON true
		WHERE excerpt.text IS NOT NULL OR to_tsvector('russian',concat_ws(' ',p.title,p.summary,p.payload->>'headline')) @@ q.terms
		ORDER BY ts_rank(to_tsvector('russian',concat_ws(' ',p.title,p.summary,excerpt.text)),q.terms) DESC,
			p.date DESC,p.id DESC LIMIT 3`, u.CompanyID, u.Role, windowStart, cutoff, question)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (publicChatExcerpt, error) {
		var item publicChatExcerpt
		err := row.Scan(&item.Title, &item.Text, &item.URL, &item.Date)
		return item, err
	})
}
