package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type competitorPublication struct {
	subscriptionArticle
	NamedCompany bool `json:"named_company"`
}

type competitorCoverage struct {
	Name            string                  `json:"name"`
	Since           time.Time               `json:"since"`
	Publications    int                     `json:"publications"`
	Sources         int                     `json:"sources"`
	PersonalNewsIDs []int64                 `json:"personal_news_ids"`
	Latest          []competitorPublication `json:"latest"`
}

func (s *Server) competitorOverview(w http.ResponseWriter, r *http.Request, u User) {
	var end time.Time
	if err := s.db.QueryRow(r.Context(), "SELECT coalesce($1::timestamptz, now())", u.SavedAt).Scan(&end); err != nil {
		s.serverError(w, r, err)
		return
	}
	start := end.Add(-7 * 24 * time.Hour)
	// Keep the competitor match (text or classified entity) attached to its subscription.
	// The delivery view intentionally merges these pairs with market-wide notifications.
	rows, err := s.db.Query(r.Context(), `
SELECT s.name, s.since, coverage.publications, coverage.sources, coalesce(coverage.personal_news_ids, ARRAY[]::bigint[]), coverage.latest
FROM competitor_subscriptions s
CROSS JOIN LATERAL (
    SELECT count(*) AS publications, count(DISTINCT source_id) AS sources,
           ARRAY_AGG(id) FILTER (WHERE named_company AND personal) AS personal_news_ids,
           coalesce(jsonb_agg(jsonb_build_object(
               'id',id,'title',title,'source',source,'summary',summary,'url',url,'published',published,'named_company',named_company
           ) ORDER BY position) FILTER (WHERE position <= 3),'[]'::jsonb) AS latest
    FROM (
        SELECT n.id,n.title,`+publicationURLSQL+` AS url,coalesce(n.summary,'') AS summary,n.source_id,src.name AS source,
               coalesce(n.published_at,n.fetched_at) AS published,
               matches.named_company,
               EXISTS (SELECT 1 FROM feed_items f WHERE f.news_id=n.id AND f.company_id=$4 AND f.user_role=$5) AS personal,
               row_number() OVER (ORDER BY coalesce(n.published_at,n.fetched_at) DESC,n.id DESC) AS position
        FROM subscription_news n JOIN sources src ON src.id=n.source_id
        CROSS JOIN LATERAL (SELECT EXISTS (
            SELECT 1 FROM subscription_enrichment e CROSS JOIN LATERAL jsonb_array_elements(e.entities) ent
            WHERE e.news_id=n.id AND e.created_at <= $3 AND ent->>'type'='company' AND lower(ent->>'name')=s.name_key
        ) AS named_company) matches
        WHERE n.fetched_at BETWEEN s.since AND $3
          AND coalesce(n.published_at,n.fetched_at) BETWEEN $2 AND $3
          AND (to_tsvector('russian',n.title || ' ' || coalesce(n.summary,'') || ' ' || coalesce(n.body,''))
               @@ (phraseto_tsquery('russian',s.name) || phraseto_tsquery('simple',s.name))
               OR matches.named_company)
    ) articles
) coverage
WHERE s.user_id=$1
ORDER BY coverage.publications DESC, s.name_key`, u.ID, start, end, u.CompanyID, u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	companies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[competitorCoverage])
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"from": start, "to": end, "companies": companies})
}
