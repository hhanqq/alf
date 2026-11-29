package api

import (
	"alf/internal/production"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

const manualEventSource = "manual"

var manualRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,80}$`)

type manualEventRequest struct {
	Text      string `json:"text"`
	SourceURL string `json:"source_url"`
	RequestID string `json:"request_id"`
}

func validateManualEvent(req *manualEventRequest) string {
	req.Text = strings.TrimSpace(req.Text)
	req.SourceURL = strings.TrimSpace(req.SourceURL)
	if !utf8.ValidString(req.Text) || utf8.RuneCountInString(req.Text) < 10 || utf8.RuneCountInString(req.Text) > 12000 {
		return "Опишите событие: от 10 до 12 000 символов."
	}
	if strings.IndexFunc(req.Text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) >= 0 {
		return "В описании есть недопустимые символы."
	}
	if !manualRequestID.MatchString(req.RequestID) {
		return "Не удалось определить запрос. Обновите страницу и повторите."
	}
	if req.SourceURL != "" {
		parsed, err := url.Parse(req.SourceURL)
		if err != nil || len(req.SourceURL) > 2048 || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return "Укажите ссылку, начинающуюся с http:// или https://."
		}
	}
	return ""
}

func manualEventTitle(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	runes := []rune(strings.TrimSpace(line))
	if len(runes) > 160 {
		return string(runes[:159]) + "…"
	}
	return string(runes)
}

// createManualEvent only records the supplied text. It neither fetches the URL nor starts ML.
func (s *Server) createManualEvent(w http.ResponseWriter, r *http.Request, u User) {
	var req manualEventRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 80<<10))
	if err := decoder.Decode(&req); err != nil {
		httpError(w, http.StatusBadRequest, "Не удалось прочитать описание события.")
		return
	}
	if message := validateManualEvent(&req); message != "" {
		httpError(w, http.StatusBadRequest, message)
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	// Serialise retries before creating any source rows; different requests remain independent.
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, u.CompanyID+":"+u.Role+":"+req.RequestID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var storyID int64
	var originalText, originalURL string
	err = tx.QueryRow(ctx, `SELECT m.story_id,n.body,m.source_url FROM manual_events m JOIN news n ON n.id=m.news_id
        WHERE m.company_id=$1 AND m.user_role=$2 AND m.request_id=$3`, u.CompanyID, u.Role, req.RequestID).Scan(&storyID, &originalText, &originalURL)
	created := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !created {
		s.serverError(w, r, err)
		return
	}
	if !created && (originalText != req.Text || originalURL != req.SourceURL) {
		httpError(w, http.StatusConflict, "Этот запрос уже использован для другого события. Добавьте событие заново.")
		return
	}
	if created {
		if err = tx.QueryRow(ctx, `INSERT INTO stories(title) VALUES($1) RETURNING id`, manualEventTitle(req.Text)).Scan(&storyID); err != nil {
			s.serverError(w, r, err)
			return
		}
		var newsID int64
		// 'enriched' is not claimed by the new-news queue or rematched by matched-news replay.
		err = tx.QueryRow(ctx, `INSERT INTO news(source_id,url,title,summary,body,story_id,status)
            VALUES('manual',$1,$2,$3,$3,$4,'enriched') RETURNING id`, "urn:manual-event:"+rand.Text(), manualEventTitle(req.Text), req.Text, storyID).Scan(&newsID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO manual_events(story_id,news_id,company_id,user_role,created_by,request_id,source_url)
            VALUES($1,$2,$3,$4,$5,$6,$7)`, storyID, newsID, u.CompanyID, u.Role, u.ID, req.RequestID, req.SourceURL)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other','manual-input')`, newsID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		reason := mlapi.ToolRelevance{Score: 0, Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{"Событие добавлено пользователем. Значимость для компании ещё не оценена; внешняя проверка не выполнена."}}
		raw, _ := json.Marshal(reason)
		_, err = tx.Exec(ctx, `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown,selected) VALUES($1,$2,$3,$4,0,$5,true)`, u.CompanyID, u.Role, storyID, newsID, raw)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	item, err := s.manualEventItem(ctx, u, storyID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(item) //nolint:errcheck
}

func (s *Server) manualEventItem(ctx context.Context, u User, storyID int64) (feedItem, error) {
	var item feedItem
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT m.story_id,m.news_id,n.title,n.body,m.source_url,m.created_at,f.score_breakdown,
        (SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id=i.company_id WHERE i.story_id=m.story_id
        AND i.company_id=m.company_id AND i.user_role=m.user_role AND coalesce(i.base_profile_hash,i.profile_hash)=p.profile_hash
        AND ($4::boolean AND `+production.ModelSQL("i.model")+`)`+cachedInsightContentSQL(s, "n", u)+` AND `+insightVersionSQL("5")+` ORDER BY i.id DESC LIMIT 1)
        FROM manual_events m JOIN news n ON n.id=m.news_id JOIN feed_items f ON f.story_id=m.story_id AND f.company_id=m.company_id AND f.user_role=m.user_role
        WHERE m.company_id=$1 AND m.user_role=$2 AND m.story_id=$3`, u.CompanyID, u.Role, storyID, s.cfg.IgnoreStubCache,
		s.insightVersions(ctx)).
		Scan(&item.StoryID, &item.NewsID, &item.Title, &item.Summary, &item.URL, &item.PublishedAt, &raw, &item.InsightID)
	item.Source = "Добавлено вами"
	item.SourceID = manualEventSource
	item.IsManual = true
	item.EventType = "other"
	item.Sources = 1
	item.Factors = []string{}
	if err == nil {
		err = json.Unmarshal(raw, &item.Relevance)
	}
	return item, err
}

func (s *Server) manualEvents(w http.ResponseWriter, r *http.Request, u User) {
	rows, err := s.db.Query(r.Context(), `SELECT story_id FROM manual_events WHERE company_id=$1 AND user_role=$2 ORDER BY created_at DESC LIMIT 100`, u.CompanyID, u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	items := make([]feedItem, 0, len(ids))
	for _, id := range ids {
		item, err := s.manualEventItem(r.Context(), u, id)
		if err != nil {
			s.serverError(w, r, fmt.Errorf("manual event %d: %w", id, err))
			return
		}
		items = append(items, item)
	}
	writeJSON(w, items)
}
