package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"alf/internal/production"
	"github.com/jackc/pgx/v5"
)

// Notification items describe existing work only. Reading this endpoint never
// starts a model, retrieves a source, changes role, or creates a report.
type notificationItem struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Status      string    `json:"status"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	OccurredAt  time.Time `json:"occurred_at"`
	Href        string    `json:"href"`
}

type notificationCandidate struct {
	ID, Destination int64
	State, Subject  string
	OccurredAt      time.Time
	Payload         json.RawMessage
	Snapshot        json.RawMessage
	Verified        bool
}

func notificationWindow(u User, now time.Time) (time.Time, time.Time) {
	end := now.UTC()
	if u.Mode == modeSaved && u.SavedAt != nil {
		end = u.SavedAt.UTC()
	}
	return end.Add(-7 * 24 * time.Hour), end
}

func notificationStatus(state string) string {
	switch state {
	case "running", "pending":
		return "preparing"
	case "done":
		return "ready"
	case "failed", "cancelled", "error":
		return "error"
	}
	return ""
}

func notificationFromCandidate(kind string, c notificationCandidate, u User) (notificationItem, bool) {
	status := notificationStatus(c.State)
	if c.ID <= 0 || c.Destination <= 0 || status == "" || (u.Mode == modeSaved && status != "ready") {
		return notificationItem{}, false
	}
	if unsafeStoredPayload(c.Payload) || unsafeStoredPayload(c.Snapshot) || (status == "ready" && (!c.Verified || len(c.Payload) == 0)) {
		return notificationItem{}, false
	}
	// State is part of the read version: reading preparation does not mark the
	// later completed result as read. At most one state per job is returned.
	v := notificationItem{ID: fmt.Sprintf("%s:%d:%s", kind, c.ID, status), Kind: kind, Status: status,
		Description: strings.TrimSpace(c.Subject), OccurredAt: c.OccurredAt,
		Href: fmt.Sprintf("#/assistant/%d", c.Destination)}
	switch kind {
	case "insight":
		v.Title = map[string]string{"preparing": "Готовим разбор", "ready": "Разбор готов", "error": "Не удалось подготовить разбор"}[status]
	case "answer":
		v.Title = map[string]string{"preparing": "Готовим ответ", "ready": "Ответ помощника готов", "error": "Не удалось подготовить ответ"}[status]
	case "collection":
		v.Title = map[string]string{"preparing": "Готовим общий обзор", "ready": "Общий обзор готов", "error": "Не удалось подготовить общий обзор"}[status]
		v.Href = fmt.Sprintf("#/assistant?collection=%d", c.Destination)
	default:
		return notificationItem{}, false
	}
	return v, true
}

func scanNotificationCandidate(row pgx.CollectableRow) (notificationCandidate, error) {
	var c notificationCandidate
	err := row.Scan(&c.ID, &c.Destination, &c.State, &c.Subject, &c.OccurredAt, &c.Payload, &c.Snapshot, &c.Verified)
	return c, err
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request, u User) {
	w.Header().Set("Cache-Control", "no-store")
	from, to := notificationWindow(u, time.Now())
	// Each source has a bounded recent slice. Scope comes from the checked session,
	// never query parameters; joins also reject foreign or obsolete destinations.
	queries := []struct{ kind, sql string }{
		{"insight", `SELECT ar.id,ar.story_id,ar.status,n.title,
 coalesce(ar.finished_at,ar.started_at),i.payload,NULL::jsonb,
 (i.id IS NOT NULL AND ar.status='done' AND ar.finished_at IS NOT NULL AND ` + production.ModelSQL("i.model") + ` AND i.created_at<=$5)
 FROM agent_runs ar
 JOIN feed_items f ON f.company_id=ar.company_id AND f.user_role=ar.user_role AND f.story_id=ar.story_id
 JOIN news n ON n.id=coalesce(ar.news_id,f.news_id) AND n.story_id=ar.story_id
 LEFT JOIN manual_events m ON m.story_id=n.story_id
 LEFT JOIN insights i ON i.agent_run_id=ar.id AND i.company_id=ar.company_id AND i.user_role=ar.user_role AND i.story_id=ar.story_id
 WHERE ar.user_id=$1 AND ar.company_id=$2 AND ar.user_role=$3 AND ar.kind='insight'
 AND coalesce(ar.finished_at,ar.started_at)>=$4 AND coalesce(ar.finished_at,ar.started_at)<=$5
 AND ` + production.NewsSQL("n") + savedNewsSQL("n", u) + savedCreatedSQL("f", u) + `
 AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3))
 ORDER BY coalesce(ar.finished_at,ar.started_at) DESC,ar.id DESC LIMIT 30`},
		{"answer", `SELECT * FROM (
 SELECT DISTINCT ON (c.story_id) m.id,c.story_id,m.status,n.title,
 coalesce(ar.finished_at,m.created_at) AS occurred_at,m.payload,NULL::jsonb AS snapshot,
 coalesce((m.status='done' AND ar.status='done' AND ar.finished_at IS NOT NULL AND trim(m.text)<>'' AND ` + production.ModelSQL("m.payload->'response'->>'model'") + `),false) AS verified
 FROM conversations c
 JOIN messages m ON m.conversation_id=c.id AND m.author='assistant'
 JOIN feed_items f ON f.company_id=c.company_id AND f.user_role=c.user_role AND f.story_id=c.story_id
 JOIN news n ON n.id=f.news_id
 LEFT JOIN manual_events manual ON manual.story_id=n.story_id
 LEFT JOIN agent_runs ar ON ar.id=m.run_id AND ar.user_id=c.user_id AND ar.company_id=c.company_id AND ar.user_role=c.user_role AND ar.kind='chat'
 WHERE c.user_id=$1 AND c.company_id=$2 AND c.user_role=$3
 AND c.id=(SELECT newest.id FROM conversations newest WHERE newest.user_id=$1 AND newest.company_id=$2 AND newest.user_role=$3 AND newest.story_id=c.story_id AND newest.created_at<=$5 ORDER BY newest.updated_at DESC,newest.id DESC LIMIT 1)
 AND NOT EXISTS(SELECT 1 FROM insights blocked WHERE blocked.id=c.insight_id AND NOT ` + production.ModelSQL("blocked.model") + `)
 AND coalesce(ar.finished_at,m.created_at)>=$4 AND coalesce(ar.finished_at,m.created_at)<=$5
 AND ` + production.NewsSQL("n") + savedNewsSQL("n", u) + savedCreatedSQL("f", u) + savedCreatedSQL("c", u) + `
 AND (manual.story_id IS NULL OR (manual.company_id=$2 AND manual.user_role=$3))
 ORDER BY c.story_id,m.id DESC) latest ORDER BY occurred_at DESC,id DESC LIMIT 30`},
		{"collection", `SELECT * FROM (
 SELECT DISTINCT ON (c.id) t.id,c.id AS destination,t.status,c.title,
 coalesce(ar.finished_at,t.created_at) AS occurred_at,t.response AS payload,c.snapshot,
 coalesce((t.status='done' AND ar.status='done' AND ar.finished_at IS NOT NULL AND ` + production.ModelSQL("t.response->>'model'") + `),false) AS verified
 FROM news_collections c JOIN collection_turns t ON t.collection_id=c.id
 LEFT JOIN agent_runs ar ON ar.id=t.run_id AND ar.user_id=c.user_id AND ar.company_id=c.company_id AND ar.user_role=c.user_role AND ar.kind='chat'
 WHERE c.user_id=$1 AND c.company_id=$2 AND c.user_role=$3
 AND coalesce(ar.finished_at,t.created_at)>=$4 AND coalesce(ar.finished_at,t.created_at)<=$5` + savedCreatedSQL("c", u) + `
 ORDER BY c.id,t.id DESC) latest ORDER BY occurred_at DESC,id DESC LIMIT 30`},
	}
	items := []notificationItem{}
	seen := map[string]bool{}
	for _, source := range queries {
		rows, err := s.db.Query(r.Context(), source.sql, u.ID, u.CompanyID, u.Role, from, to)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		candidates, err := pgx.CollectRows(rows, scanNotificationCandidate)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		for _, c := range candidates {
			if item, ok := notificationFromCandidate(source.kind, c, u); ok && !seen[item.ID] {
				seen[item.ID] = true
				items = append(items, item)
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].OccurredAt.Equal(items[j].OccurredAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].OccurredAt.After(items[j].OccurredAt)
	})
	if len(items) > 30 {
		items = items[:30]
	}
	writeJSON(w, struct {
		Items []notificationItem `json:"items"`
	}{items})
}
