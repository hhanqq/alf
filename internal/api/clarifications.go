package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"alf/internal/mlapi"
	"alf/internal/taxonomy"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type contextReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type clarificationSnapshot struct {
	Facts []mlapi.ConfirmedFact
	Key   string
}

// A replacement has the same subject and scope. Expiring it must not revive the previous version.
func currentClarifications(ctx context.Context, db contextReader, u User, storyID, newsID int64) (clarificationSnapshot, error) {
	rows, err := db.Query(ctx, `
		SELECT 'feature:clarification.' || id, topic, subject, statement, coalesce(valid_until::text,''), created_at::date::text, (valid_until IS NULL OR valid_until >= CURRENT_DATE)
		FROM (
			SELECT DISTINCT ON (topic,lower(subject)) * FROM insight_clarifications
			WHERE company_id=$1 AND (topic<>'' OR (user_role=$2 AND story_id=$3))
			ORDER BY topic, lower(subject), id DESC
		) active WHERE (topic='' OR topic=ANY(SELECT unnest(factors) FROM news_enrichment WHERE news_id=$4)
		  OR EXISTS(SELECT 1 FROM insight_clarifications origin WHERE origin.company_id=$1 AND origin.story_id=$3
		    AND origin.user_role=$2 AND origin.topic=active.topic AND lower(origin.subject)=lower(active.subject)))
		ORDER BY id`, u.CompanyID, u.Role, storyID, newsID)
	if err != nil {
		return clarificationSnapshot{}, err
	}
	defer rows.Close()
	snapshot := clarificationSnapshot{Facts: []mlapi.ConfirmedFact{}}
	var versions []string
	for rows.Next() {
		var fact mlapi.ConfirmedFact
		var active bool
		if err := rows.Scan(&fact.Ref, &fact.Topic, &fact.Subject, &fact.Statement, &fact.ValidUntil, &fact.ConfirmedOn, &active); err != nil {
			return clarificationSnapshot{}, err
		}
		// Expiry creates a new revision even when the active set becomes empty.
		versions = append(versions, fmt.Sprintf("%s:%t", fact.Ref, active))
		if active {
			snapshot.Facts = append(snapshot.Facts, fact)
		}
	}
	if len(versions) > 0 {
		snapshot.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(versions, ","))))
	}
	return snapshot, rows.Err()
}

func addClarificationSources(sources map[string]Source, facts []mlapi.ConfirmedFact) {
	for _, fact := range facts {
		sources[fact.Ref] = Source{Ref: fact.Ref, Kind: "feature", Title: "Уточнение пользователя · " + fact.Subject, Text: fact.Statement, Date: fact.ConfirmedOn}
	}
}

func (s *Server) saveClarification(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "Неверный номер разбора")
		return
	}
	var req struct {
		RequestID  string `json:"request_id"`
		Replaces   string `json:"replaces"`
		Subject    string `json:"subject"`
		Statement  string `json:"statement"`
		Topic      string `json:"topic"`
		ValidUntil string `json:"valid_until"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil {
		httpError(w, 400, "Не удалось прочитать уточнение")
		return
	}
	req.Subject = strings.TrimSpace(req.Subject)
	req.Statement = strings.TrimSpace(req.Statement)
	var uuid pgtype.UUID
	if uuid.Scan(req.RequestID) != nil || req.Subject == "" || req.Statement == "" || utf8.RuneCountInString(req.Subject) > 160 || utf8.RuneCountInString(req.Statement) > 2000 {
		httpError(w, 400, "Укажите область и текст уточнения")
		return
	}
	if req.Topic != "" && taxonomy.FactorTitle[req.Topic] == "" {
		httpError(w, 400, "Неверная тема уточнения")
		return
	}
	if req.ValidUntil != "" {
		if _, err := time.Parse(time.DateOnly, req.ValidUntil); err != nil {
			httpError(w, 400, "Неверная дата окончания")
			return
		}
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", u.CompanyID); err != nil {
		s.serverError(w, r, err)
		return
	}
	var storyID, newsID int64
	err = tx.QueryRow(ctx, `SELECT i.story_id,coalesce(ar.news_id,f.news_id) FROM insights i
		LEFT JOIN agent_runs ar ON ar.id=i.agent_run_id
		LEFT JOIN feed_items f ON f.company_id=i.company_id AND f.user_role=i.user_role AND f.story_id=i.story_id
		WHERE i.id=$1 AND i.company_id=$2 AND i.user_role=$3 `+savedCreatedSQL("i", u), id, u.CompanyID, u.Role).Scan(&storyID, &newsID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	tag, err := tx.Exec(ctx, `INSERT INTO insight_clarifications(company_id,user_id,user_role,story_id,insight_id,request_id,topic,subject,statement,valid_until)
		SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,'')::date
		WHERE (nullif($10,'')::date IS NULL OR nullif($10,'')::date >= CURRENT_DATE)
		AND coalesce((SELECT CASE WHEN valid_until IS NULL OR valid_until>=CURRENT_DATE THEN 'feature:clarification.'||id END
			FROM insight_clarifications WHERE company_id=$1 AND topic=$7 AND lower(subject)=lower($8)
			AND (topic<>'' OR (story_id=$4 AND user_role=$3)) ORDER BY id DESC LIMIT 1),'')=$11
		ON CONFLICT(user_id,request_id) DO NOTHING`, u.CompanyID, u.ID, u.Role, storyID, id, uuid, req.Topic, req.Subject, req.Statement, req.ValidUntil, req.Replaces)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if tag.RowsAffected() == 0 {
		var match bool
		err = tx.QueryRow(ctx, `SELECT insight_id=$3 AND topic=$4 AND subject=$5 AND statement=$6 AND coalesce(valid_until::text,'')=$7 FROM insight_clarifications WHERE user_id=$1 AND request_id=$2`, u.ID, uuid, id, req.Topic, req.Subject, req.Statement, req.ValidUntil).Scan(&match)
		if errors.Is(err, pgx.ErrNoRows) {
			httpError(w, 409, "Проверьте срок действия. Если такое условие уже сохранено, откройте его последнюю версию и уточните формулировку.")
			return
		}
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if !match {
			httpError(w, 409, "Это уточнение уже отправлено с другими данными")
			return
		}
	}
	facts, err := currentClarifications(ctx, tx, u, storyID, newsID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, facts.Facts)
}
