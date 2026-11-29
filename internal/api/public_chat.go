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
	Kind  string    `json:"kind"`

	matched bool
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
		writeJSON(w, map[string]any{
			"excerpts": items, "captured_at": cutoff, "matched": len(items) > 0 && items[0].matched,
		})
	}
}

// Both public selections use only the connected sources. In particular, a
// web result saved by an individual workspace may not enter the public corpus.
var publicChatCandidatesSQL = `
	WITH weekly_news AS NOT MATERIALIZED (
		SELECT n.*, coalesce(n.published_at,n.fetched_at) AS date, ` + publicationURLSQL + ` AS source_url
		FROM subscription_news n
		WHERE n.fetched_at<=$4 AND coalesce(n.published_at,n.fetched_at) BETWEEN $3 AND $4
		  AND n.content_origin<>'user'
		  AND ` + publicationURLSQL + ` ~* '^https?://'
		  AND NOT EXISTS (SELECT 1 FROM manual_events m WHERE m.story_id=n.story_id)
	), report_candidates AS MATERIALIZED (
		SELECT i.id AS report_id, i.story_id, n.id AS news_id, i.payload, n.title, n.summary, n.source_url, n.date
		FROM insights i
		LEFT JOIN agent_runs ar ON ar.id=i.agent_run_id
		LEFT JOIN feed_items f ON f.company_id=i.company_id AND f.user_role=i.user_role AND f.story_id=i.story_id
		JOIN weekly_news n ON n.id=coalesce(ar.news_id,f.news_id)
		WHERE i.company_id=$1 AND i.user_role=$2 AND i.created_at BETWEEN $3 AND $4 AND i.context_key=''
		  AND ` + production.ModelSQL("i.model") + `
		ORDER BY i.created_at DESC,i.id DESC LIMIT 200
	), feed_candidates AS MATERIALIZED (
		SELECT f.story_id, n.id AS news_id, q.payload, n.title, n.summary, n.source_url, n.date, f.score::real
		FROM feed_items f
		JOIN weekly_news n ON n.id=f.news_id
		LEFT JOIN company_profiles p ON p.company_id=f.company_id
		LEFT JOIN impact_assessments q ON q.company_id=f.company_id AND q.user_role=f.user_role
			AND q.story_id=f.story_id AND q.news_id=n.id AND q.profile_hash=p.profile_hash
			AND q.prompt_version=$5 AND q.created_at BETWEEN $3 AND $4
			AND q.payload->>'relation_status'='confirmed' AND ` + production.ModelSQL("q.model") + `
			AND q.news_hash=` + assessmentNewsHashSQL + `
		WHERE f.company_id=$1 AND f.user_role=$2 AND f.created_at<=$4
		ORDER BY f.score DESC,n.date DESC,n.id DESC LIMIT 200
	)
`

func publicChatSafePayloadIDs(ctx context.Context, tx pgx.Tx, u User, windowStart, cutoff time.Time) (reportIDs, assessmentStoryIDs []int64, err error) {
	rows, err := tx.Query(ctx, publicChatCandidatesSQL+`
		SELECT report_id,true,payload FROM report_candidates
		UNION ALL
		SELECT story_id,false,payload FROM feed_candidates WHERE payload IS NOT NULL`,
		u.CompanyID, u.Role, windowStart, cutoff, assessmentVersion)
	if err != nil {
		return nil, nil, err
	}

	var id int64
	var report bool
	var raw []byte
	_, err = pgx.ForEachRow(rows, []any{&id, &report, &raw}, func() error {
		if unsafeStoredPayload(raw) {
			return nil
		}
		if report {
			reportIDs = append(reportIDs, id)
		} else {
			assessmentStoryIDs = append(assessmentStoryIDs, id)
		}
		return nil
	})
	return reportIDs, assessmentStoryIDs, err
}

// Validate the payloads before ranking and choosing the fallback. The
// read-only snapshot keeps the ranked payload identical to the one checked.
func (s *Server) publicChatSearch(ctx context.Context, u User, windowStart, cutoff time.Time, question string) ([]publicChatExcerpt, error) {
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	reportIDs, assessmentStoryIDs, err := publicChatSafePayloadIDs(ctx, tx, u, windowStart, cutoff)
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, publicChatCandidatesSQL+`, query AS (
			SELECT string_agg(quote_literal(word), ' | ')::tsquery AS terms
			FROM (SELECT unnest(tsvector_to_array(to_tsvector('russian',$6))) AS word LIMIT 24) words
		), reports AS MATERIALIZED (
			SELECT story_id,news_id,payload,title,summary,source_url,date,'insight'::text AS kind,3 AS detail,0::real AS score
			FROM report_candidates WHERE report_id=ANY($7::bigint[])
		), company_feed AS MATERIALIZED (
			SELECT f.story_id,f.news_id,CASE WHEN a.allowed THEN f.payload END AS payload,f.title,f.summary,f.source_url,f.date,
				CASE WHEN a.allowed THEN 'assessment' ELSE 'publication' END,
				CASE WHEN a.allowed THEN 2 ELSE 1 END,f.score
			FROM feed_candidates f
			CROSS JOIN LATERAL (SELECT f.story_id=ANY($8::bigint[]) AS allowed) a
		), general_feed AS (
			SELECT n.story_id, n.id, NULL::jsonb, n.title, n.summary, n.source_url, n.date,
				'general_publication', 0, 0::real
			FROM weekly_news n
			WHERE NOT EXISTS (SELECT 1 FROM reports) AND NOT EXISTS (SELECT 1 FROM company_feed)
			ORDER BY n.date DESC,n.id DESC LIMIT 200
		), materials AS (
			SELECT * FROM reports UNION ALL SELECT * FROM company_feed UNION ALL SELECT * FROM general_feed
		), scored AS (
			SELECT p.*, excerpt.text AS claim,
				excerpt.text IS NOT NULL OR coalesce(vector.ts @@ q.terms,false) AS matched,
				ts_rank(vector.ts,q.terms) AS relevance
			FROM materials p CROSS JOIN query q
			LEFT JOIN LATERAL (
				SELECT item #>> '{}' AS text
				FROM jsonb_path_query(p.payload,'$.keyvalue() ? (@.key == "what_happened" || @.key == "risks" || @.key == "opportunities").value[*].text') item
				WHERE to_tsvector('russian',item #>> '{}') @@ q.terms
				LIMIT 1
			) excerpt ON true
			CROSS JOIN LATERAL (
				SELECT to_tsvector('russian',concat_ws(' ',p.title,p.summary,p.payload->>'headline',p.payload->>'reason',excerpt.text)) AS ts
			) vector
		), unique_materials AS MATERIALIZED (
			SELECT DISTINCT ON (story_id,CASE WHEN story_id IS NULL THEN news_id END) *
			FROM scored
			ORDER BY story_id,CASE WHEN story_id IS NULL THEN news_id END,matched DESC,detail DESC,date DESC,news_id DESC
		)
		SELECT title,left(coalesce(nullif(claim,''),nullif(payload->>'reason',''),nullif(summary,''),payload->>'headline',title),500),
			source_url,date,kind,matched
		FROM unique_materials
		WHERE matched OR NOT EXISTS (SELECT 1 FROM unique_materials WHERE matched)
		ORDER BY detail DESC,relevance DESC NULLS LAST,score DESC,date DESC,news_id DESC LIMIT 3`,
		u.CompanyID, u.Role, windowStart, cutoff, assessmentVersion, question, reportIDs, assessmentStoryIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (publicChatExcerpt, error) {
		var item publicChatExcerpt
		err := row.Scan(&item.Title, &item.Text, &item.URL, &item.Date, &item.Kind, &item.matched)
		return item, err
	})
}
