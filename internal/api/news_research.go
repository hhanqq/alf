package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

type researchRequest struct {
	Query     string `json:"query"`
	Question  string `json:"question"`
	RequestID string `json:"request_id"`
}

type researchCandidate struct {
	Item  feedItem `json:"item"`
	Score float64  `json:"score"`
}
type researchView struct {
	ID          int64               `json:"research_id"`
	Query       string              `json:"query"`
	Question    string              `json:"question"`
	SearchScope string              `json:"search_scope"`
	Ambiguous   bool                `json:"ambiguous"`
	Matches     []researchCandidate `json:"matches"`
}

func validResearchText(text string, min, max int) bool {
	n := utf8.RuneCountInString(text)
	return utf8.ValidString(text) && n >= min && n <= max && strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) < 0
}
func validateResearch(req *researchRequest) string {
	req.Query = strings.TrimSpace(req.Query)
	req.Question = strings.TrimSpace(req.Question)
	if !validResearchText(req.Query, 10, 4000) {
		return "Опишите новость: от 10 до 4 000 символов."
	}
	if !validResearchText(req.Question, 0, 2000) {
		return "Вопрос должен быть не длиннее 2 000 символов."
	}
	if !manualRequestID.MatchString(req.RequestID) {
		return "Не удалось определить запрос. Обновите страницу и повторите."
	}
	return ""
}

// researchNews records a search query as context only. No news or feed rows are created here.
func (s *Server) researchNews(w http.ResponseWriter, r *http.Request, u User) {
	var req researchRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&req); err != nil {
		httpError(w, 400, "Не удалось прочитать описание новости.")
		return
	}
	if msg := validateResearch(&req); msg != "" {
		httpError(w, 400, msg)
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "research:"+u.CompanyID+":"+u.Role+":"+req.RequestID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var id, runID int64
	var oldQuery, oldQuestion, status string
	var updated time.Time
	err = tx.QueryRow(ctx, `SELECT id,query,question,status,updated_at FROM research_sessions WHERE company_id=$1 AND user_role=$2 AND request_id=$3`, u.CompanyID, u.Role, req.RequestID).Scan(&id, &oldQuery, &oldQuestion, &status, &updated)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.serverError(w, r, err)
		return
	}
	exists := err == nil
	if exists && (oldQuery != req.Query || oldQuestion != req.Question) {
		httpError(w, 409, "Этот запрос уже использован для другого поиска. Начните новый поиск.")
		return
	}
	if exists && status == "ready" {
		if err = tx.Commit(ctx); err != nil {
			s.serverError(w, r, err)
			return
		}
		view, err := s.researchView(ctx, u, id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		writeJSON(w, view)
		return
	}
	if exists && status == "searching" && time.Since(updated) < 4*time.Minute {
		httpError(w, 409, "Поиск уже выполняется. Дождитесь результата и повторите запрос.")
		return
	}
	if !exists {
		err = tx.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,created_by,request_id,query,question) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, u.CompanyID, u.Role, u.ID, req.RequestID, req.Query, req.Question).Scan(&id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_id,kind) VALUES($1,$2,'insight') RETURNING id`, u.CompanyID, u.ID).Scan(&runID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE research_sessions SET status='searching',run_id=$2,updated_at=now() WHERE id=$1`, id, runID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	response, err := s.ml.Research(ctx, mlapi.ResearchRequest{RunID: runID, Query: req.Query, Limit: 3, Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(runID)}})
	if err != nil {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		s.db.Exec(finishCtx, `UPDATE research_sessions SET status='error',updated_at=now() WHERE id=$1`, id) //nolint:errcheck
		s.finishRun(runID, err)
		s.log.Error("research failed", "run", runID, "err", err)
		httpError(w, http.StatusBadGateway, "Не удалось найти публикации. Повторите поиск.")
		return
	}
	// Treat ML IDs and scores as untrusted: only existing public RSS publications can be offered.
	matches := make([]mlapi.ResearchMatch, 0, 3)
	seen := map[int64]bool{}
	for _, match := range response.Matches {
		if len(matches) >= 3 {
			break
		}
		if match.NewsID <= 0 || match.StoryID <= 0 || seen[match.StoryID] || math.IsNaN(match.Score) || math.IsInf(match.Score, 0) || match.Score < 0 || match.Score > 1 {
			continue
		}
		_, err := s.researchItem(ctx, u, match.NewsID, match.StoryID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			s.failResearch(ctx, id, runID, err)
			s.serverError(w, r, err)
			return
		}
		seen[match.StoryID] = true
		matches = append(matches, match)
	}
	// Filtering an invalid primary result must not silently promote another candidate.
	ambiguous := len(matches) > 0 && (response.Ambiguous || matches[0].Score < .86 || len(response.Matches) == 0 || matches[0].NewsID != response.Matches[0].NewsID || matches[0].StoryID != response.Matches[0].StoryID)
	raw, _ := json.Marshal(matches)
	_, err = s.db.Exec(ctx, `UPDATE research_sessions SET matches=$2,ambiguous=$3,status='ready',updated_at=now() WHERE id=$1 AND run_id=$4`, id, raw, ambiguous, runID)
	if err != nil {
		s.failResearch(ctx, id, runID, err)
		s.serverError(w, r, err)
		return
	}
	s.finishRun(runID, nil)
	view, err := s.researchView(ctx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, view)
}

func (s *Server) failResearch(ctx context.Context, id, runID int64, cause error) {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.db.Exec(finish, `UPDATE research_sessions SET status='error',updated_at=now() WHERE id=$1 AND run_id=$2`, id, runID) //nolint:errcheck
	s.finishRun(runID, cause)
}

func (s *Server) researchView(ctx context.Context, u User, id int64) (researchView, error) {
	view := researchView{ID: id, SearchScope: "connected_sources", Matches: []researchCandidate{}}
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT query,question,ambiguous,matches FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND status='ready'`, id, u.CompanyID, u.Role).Scan(&view.Query, &view.Question, &view.Ambiguous, &raw)
	if err != nil {
		return view, err
	}
	var matches []mlapi.ResearchMatch
	if err = json.Unmarshal(raw, &matches); err != nil {
		return view, err
	}
	for _, match := range matches {
		item, err := s.researchItem(ctx, u, match.NewsID, match.StoryID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return view, err
		}
		view.Matches = append(view.Matches, researchCandidate{Item: item, Score: match.Score})
	}
	return view, nil
}

func (s *Server) researchItem(ctx context.Context, u User, newsID, storyID int64) (feedItem, error) {
	it := feedItem{Factors: []string{}}
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT n.story_id,n.id,n.title,coalesce(n.summary,''),src.name,src.id,n.url,coalesce(n.published_at,n.fetched_at),coalesce(f.score,0)::float8,f.score_breakdown,
        coalesce(e.factors,'{}'),coalesce(e.event_type,'other'),
        (SELECT count(*) FROM news nx JOIN sources sx ON sx.id=nx.source_id WHERE nx.story_id=n.story_id AND sx.kind='rss'),
        (SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id=i.company_id WHERE i.story_id=n.story_id AND i.company_id=$3 AND i.user_role=$4 AND i.profile_hash=p.profile_hash AND (NOT $5::boolean OR i.model <> 'rules-stub') ORDER BY i.id DESC LIMIT 1)
        FROM news n JOIN sources src ON src.id=n.source_id LEFT JOIN news_enrichment e ON e.news_id=n.id
        LEFT JOIN feed_items f ON f.story_id=n.story_id AND f.company_id=$3 AND f.user_role=$4
        WHERE n.id=$1 AND n.story_id=$2 AND src.kind='rss' AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id)`, newsID, storyID, u.CompanyID, u.Role, s.cfg.IgnoreStubCache).
		Scan(&it.StoryID, &it.NewsID, &it.Title, &it.Summary, &it.Source, &it.SourceID, &it.URL, &it.PublishedAt, &it.Score, &raw, &it.Factors, &it.EventType, &it.Sources, &it.InsightID)
	if err != nil {
		return it, err
	}
	if len(raw) > 0 {
		err = json.Unmarshal(raw, &it.Relevance)
	} else {
		it.Relevance = mlapi.ToolRelevance{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{"Найдено по описанию пользователя. Значимость для компании ещё не оценена."}}
	}
	return it, err
}

func (s *Server) selectResearchNews(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "Неверный поиск.")
		return
	}
	var req struct {
		StoryID int64 `json:"story_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil || req.StoryID <= 0 {
		httpError(w, 400, "Выберите публикацию из результатов поиска.")
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	var raw []byte
	var query, question string
	err = tx.QueryRow(ctx, `SELECT matches,query,question FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND status='ready' FOR UPDATE`, id, u.CompanyID, u.Role).Scan(&raw, &query, &question)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var matches []mlapi.ResearchMatch
	if err = json.Unmarshal(raw, &matches); err != nil {
		s.serverError(w, r, err)
		return
	}
	var chosen *mlapi.ResearchMatch
	for i := range matches {
		if matches[i].StoryID == req.StoryID {
			chosen = &matches[i]
			break
		}
	}
	if chosen == nil {
		httpError(w, 400, "Этой публикации нет в результатах поиска.")
		return
	}
	item, err := s.researchItem(ctx, u, chosen.NewsID, chosen.StoryID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	reason, _ := json.Marshal(mlapi.ToolRelevance{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{"Выбрано по запросу пользователя. Значимость для компании ещё не оценена."}})
	_, err = tx.Exec(ctx, `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES($1,$2,$3,$4,0,$5) ON CONFLICT(company_id,user_role,story_id) DO NOTHING`, u.CompanyID, u.Role, chosen.StoryID, chosen.NewsID, reason)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// A public publication can be searchable before enrichment; the existing detail/feed path needs its row.
	_, err = tx.Exec(ctx, `INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other','user-search-selection') ON CONFLICT(news_id) DO NOTHING`, chosen.NewsID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE research_sessions SET selected_story_id=$2,updated_at=now() WHERE id=$1`, id, chosen.StoryID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	item, err = s.researchItem(ctx, u, chosen.NewsID, chosen.StoryID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"research_id": id, "item": item, "question": question, "query": query})
}

func (s *Server) toolNewsCorpus(r *http.Request, _ run) (any, error) {
	rows, err := s.db.Query(r.Context(), `SELECT n.id,n.story_id,n.title,left(coalesce(n.summary,''),3000),src.name,n.url,coalesce(n.published_at,n.fetched_at)
        FROM news n JOIN sources src ON src.id=n.source_id WHERE src.kind='rss' AND n.story_id IS NOT NULL
        AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id) ORDER BY coalesce(n.published_at,n.fetched_at) DESC,n.id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.ResearchNews, error) {
		var n mlapi.ResearchNews
		err := row.Scan(&n.ID, &n.StoryID, &n.Title, &n.Summary, &n.Source, &n.URL, &n.PublishedAt)
		return n, err
	})
	if err != nil {
		return nil, err
	}
	version := fmt.Sprintf("%d", len(items))
	if len(items) > 0 {
		version = fmt.Sprintf("%d:%d:%s", len(items), items[0].ID, items[0].PublishedAt.UTC().Format(time.RFC3339Nano))
	}
	return mlapi.NewsCorpus{Version: version, Items: items}, nil
}

func (s *Server) toolRelatedNews(r *http.Request, rn run) (any, error) {
	out := []mlapi.ToolNews{}
	if rn.StoryID == 0 {
		return out, nil
	}
	var raw []byte
	err := s.db.QueryRow(r.Context(), `SELECT matches FROM research_sessions WHERE company_id=$1 AND user_role=$2 AND selected_story_id=$3 AND status='ready' ORDER BY updated_at DESC,id DESC LIMIT 1`, rn.CompanyID, rn.Role, rn.StoryID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var matches []mlapi.ResearchMatch
	if err = json.Unmarshal(raw, &matches); err != nil {
		return nil, err
	}
	for _, match := range matches {
		if match.StoryID == rn.StoryID {
			continue
		}
		if len(out) >= 4 {
			break
		}
		_, err := s.researchItem(r.Context(), User{CompanyID: rn.CompanyID, Role: rn.Role}, match.NewsID, match.StoryID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		news, err := s.toolNews(r.Context(), match.NewsID, rn)
		if err != nil {
			return nil, err
		}
		out = append(out, news)
	}
	return out, nil
}
