package api

import (
	"alf/internal/production"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
	"alf/internal/news"
	"alf/internal/websearch"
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

// webCandidateView — публикация из веб-выдачи. Заголовок, источник, дата и фрагмент — из выдачи провайдера
// или загруженной страницы, вердикт и причина — от ML. StoryID — публикация уже есть в корпусе.
type webCandidateView struct {
	URL          string    `json:"url"`
	Title        string    `json:"title"`
	Source       string    `json:"source"`
	Snippet      string    `json:"snippet"`
	PublishedAt  time.Time `json:"published_at,omitzero"`
	ContentScope string    `json:"content_scope"`
	Verdict      string    `json:"verdict"`
	Reason       string    `json:"reason"`
	StoryID      int64     `json:"story_id,omitzero"`
}

// researchView — состояние поиска. status: searching, checking, ready, ambiguous, not_confirmed, error;
// search_scope: corpus — искали только в подключённых публикациях, web — выполнен веб-поиск.
type researchView struct {
	ID              int64               `json:"research_id"`
	Query           string              `json:"query"`
	Question        string              `json:"question"`
	Status          string              `json:"status"`
	SearchScope     string              `json:"search_scope"`
	Outcome         string              `json:"outcome,omitzero"`
	Ambiguous       bool                `json:"ambiguous"`
	Matches         []researchCandidate `json:"matches"`
	WebCandidates   []webCandidateView  `json:"web_candidates"`
	ErrorReason     string              `json:"error_reason,omitzero"`
	ErrorMessage    string              `json:"error_message,omitzero"`
	SelectedStoryID int64               `json:"selected_story_id,omitzero"`
}

// researchErrors — причины ошибки поиска. Ошибка провайдера и лимит не выдаются за «ничего не найдено».
var researchErrors = map[string]string{
	"ml_unavailable":     "Сервис поиска не ответил. Повторите поиск.",
	"search_unavailable": "Веб-поиск сейчас недоступен. Повторите позже или укажите ссылку на публикацию.",
	"search_limit":       "Исчерпан лимит запросов к веб-поиску. Повторите позже.",
	"timeout":            "Поиск не завершился. Повторите поиск.",
	"interrupted":        "Поиск прерван перезапуском сервиса. Повторите поиск.",
	"internal":           "Не удалось сохранить результат поиска. Повторите поиск.",
}

// researchStale — поиск без результата дольше этого считается прерванным: «Ищем» не висит бесконечно.
const researchStale = 4 * time.Minute

// Завершённые стадии, из которых можно выбрать публикацию.
var researchFinished = []string{"ready", "ambiguous", "not_confirmed"}

const researchFinishedSQL = `('ready','ambiguous','not_confirmed')`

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
	err = tx.QueryRow(ctx, `SELECT id,query,question,status,updated_at FROM research_sessions WHERE company_id=$1 AND user_role=$2 AND request_id=$3 AND created_by=$4`, u.CompanyID, u.Role, req.RequestID, u.ID).Scan(&id, &oldQuery, &oldQuestion, &status, &updated)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.serverError(w, r, err)
		return
	}
	exists := err == nil
	if exists && (oldQuery != req.Query || oldQuestion != req.Question) {
		httpError(w, 409, "Этот запрос уже использован для другого поиска. Начните новый поиск.")
		return
	}
	inProgress := (status == "searching" || status == "checking") && time.Since(updated) < researchStale
	if exists && (slices.Contains(researchFinished, status) || inProgress) {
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
	if !exists {
		err = tx.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,created_by,request_id,query,question) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, u.CompanyID, u.Role, u.ID, req.RequestID, req.Query, req.Question).Scan(&id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_id,user_role,kind) VALUES($1,$2,$3,'research') RETURNING id`, u.CompanyID, u.ID, u.Role).Scan(&runID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE research_sessions SET status='searching',run_id=$2,error_reason=NULL,updated_at=now() WHERE id=$1`, id, runID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	// Принятый запрос не зависит от соединения: уход со страницы не прерывает поиск, результат сохранится.
	ctx = context.WithoutCancel(ctx)
	webSearch := s.cfg.Web.Enabled()
	response, err := s.ml.Research(ctx, mlapi.ResearchRequest{RunID: runID, Query: req.Query, Limit: 3, WebSearch: webSearch, Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(runID)}})
	if err == nil && !production.ModelAllowed(response.Model) {
		err = errLegacyOutput
	}
	if err != nil {
		reason := "ml_unavailable"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "timeout"
		}
		s.failResearch(ctx, id, runID, reason, err)
		s.log.Error("research failed", "request_id", req.RequestID, "research_id", id, "run_id", runID, "reason", reason, "err", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		writeJSON(w, map[string]any{"research_id": id, "status": "error", "error_reason": reason, "error": researchErrors[reason]})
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
			s.failResearch(ctx, id, runID, "internal", err)
			s.serverError(w, r, err)
			return
		}
		seen[match.StoryID] = true
		matches = append(matches, match)
	}
	// Filtering an invalid primary result must not silently promote another candidate. The cosine threshold applies
	// only to the corpus-only answer: when ML returns an outcome, a model compared the texts, and a retelling of
	// the event in the user's own words is a match even at a cosine of 0.6.
	lowScore := response.Outcome == "" && len(matches) > 0 && matches[0].Score < .86
	ambiguous := len(matches) > 0 && (response.Ambiguous || lowScore || len(response.Matches) == 0 || matches[0].NewsID != response.Matches[0].NewsID || matches[0].StoryID != response.Matches[0].StoryID)
	res, err := s.researchResult(ctx, runID, response, matches, ambiguous)
	if err != nil {
		s.failResearch(ctx, id, runID, "internal", err)
		s.serverError(w, r, err)
		return
	}
	raw, _ := json.Marshal(matches)
	webRaw, _ := json.Marshal(res.candidates)
	_, err = s.db.Exec(ctx, `UPDATE research_sessions SET matches=$2,ambiguous=$3,status=$5,search_scope=$6,outcome=nullif($7,''),web_candidates=$8,error_reason=nullif($9,''),updated_at=now()
        WHERE id=$1 AND run_id=$4`, id, raw, res.ambiguous, runID, res.status, res.scope, res.outcome, webRaw, res.errorReason)
	if err != nil {
		s.failResearch(ctx, id, runID, "internal", err)
		s.serverError(w, r, err)
		return
	}
	var runErr error
	if res.status == "error" {
		runErr = errors.New(res.errorReason)
	}
	s.finishRun(runID, runErr)
	s.log.Info("research completed", "request_id", req.RequestID, "research_id", id, "run_id", runID,
		"ml_outcome", response.Outcome, "status", res.status, "ml_matches", len(response.Matches), "matches", len(matches),
		"ml_web_candidates", len(response.WebCandidates), "web_candidates", len(res.candidates))
	view, err := s.researchView(ctx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, view)
}

type researchResult struct {
	status, scope, outcome, errorReason string
	ambiguous                           bool
	candidates                          []webCandidateView
}

// researchResult сводит ответ ML с тем, что запуск действительно получил из веба. Кандидаты ML принимаются
// только по ссылкам из выдачи или загруженных страниц этого запуска; описание пользователя фактом не считается.
func (s *Server) researchResult(ctx context.Context, runID int64, response mlapi.ResearchResponse, matches []mlapi.ResearchMatch, corpusAmbiguous bool) (researchResult, error) {
	res := researchResult{status: "ready", scope: "corpus", ambiguous: corpusAmbiguous, candidates: []webCandidateView{}}
	searched, limited, failed, err := s.webSearchStats(ctx, runID)
	if err != nil {
		return res, err
	}
	if searched > 0 {
		res.scope = "web"
	}
	// ML без веб-поиска (нет web_candidates и outcome) — прежний поиск по корпусу.
	if response.Outcome != "" || len(response.WebCandidates) > 0 {
		found, err := s.runWebResults(ctx, runID)
		if err != nil {
			return res, err
		}
		seen := map[string]bool{}
		primaryKept := false
		for i, c := range response.WebCandidates {
			if len(res.candidates) >= 3 {
				break
			}
			key := news.NormalizeURL(c.URL)
			view, ok := found[key]
			if !ok || seen[key] || !slices.Contains([]string{"match", "related", "unrelated"}, c.Verdict) {
				continue
			}
			seen[key] = true
			view.Verdict, view.Reason = c.Verdict, cleanReason(c.Reason)
			primaryKept = primaryKept || i == 0
			res.candidates = append(res.candidates, view)
		}
		// Отброшенный первый кандидат не подменяется следующим без подтверждения пользователя.
		webConfirmed := primaryKept && res.candidates[0].Verdict == "match"
		// ML не сообщает отдельный вердикт для каждой RSS-карточки. При потере
		// подтверждённой веб-ссылки оставшаяся RSS-карточка может быть лишь связанной.
		lostWebMatch := !primaryKept && len(response.WebCandidates) > 0 && response.WebCandidates[0].Verdict == "match"
		corpusConfirmed := len(matches) > 0 && !corpusAmbiguous && !lostWebMatch
		switch {
		case response.Outcome == mlapi.OutcomeConfirmed && (webConfirmed || corpusConfirmed):
			res.status, res.outcome, res.ambiguous = "ready", mlapi.OutcomeConfirmed, false
		case response.Outcome != mlapi.OutcomeNotConfirmed && len(res.candidates)+len(matches) > 0:
			res.status, res.outcome, res.ambiguous = "ambiguous", mlapi.OutcomeAmbiguous, true
		default:
			res.status, res.outcome, res.ambiguous = "not_confirmed", mlapi.OutcomeNotConfirmed, false
		}
	} else if len(matches) == 0 {
		res.status = "not_confirmed"
	} else if corpusAmbiguous {
		res.status = "ambiguous"
	}
	// Веб-поиск не выполнился ни разу: ошибка провайдера не выдаётся за «ничего не найдено».
	if searched == 0 && limited+failed > 0 {
		res.errorReason = "search_unavailable"
		if limited > 0 {
			res.errorReason = "search_limit"
		}
		if len(matches) == 0 && len(res.candidates) == 0 {
			res.status, res.outcome = "error", ""
		}
	}
	return res, nil
}

// cleanReason — пояснение ML к кандидату: одна строка без управляющих символов, до 500 символов.
func cleanReason(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return truncate(strings.Join(strings.Fields(s), " "), 500)
}

func (s *Server) failResearch(ctx context.Context, id, runID int64, reason string, cause error) {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.Exec(finish, `UPDATE research_sessions SET status='error',error_reason=$3,updated_at=now() WHERE id=$1 AND run_id=$2`, id, runID, reason); err != nil {
		s.log.Error("save research failure", "research_id", id, "run_id", runID, "reason", reason, "err", err)
	}
	s.finishRun(runID, cause)
}

// getResearch — восстановление поиска при возвращении: стадия, варианты, выбранная публикация.
func (s *Server) getResearch(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "Неверный поиск.")
		return
	}
	view, err := s.researchView(r.Context(), u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, view)
}

func (s *Server) researchView(ctx context.Context, u User, id int64) (researchView, error) {
	view := researchView{ID: id, Matches: []researchCandidate{}, WebCandidates: []webCandidateView{}}
	var raw, webRaw []byte
	var updated time.Time
	err := s.db.QueryRow(ctx, `SELECT query,question,status,search_scope,coalesce(outcome,''),ambiguous,matches,web_candidates,coalesce(error_reason,''),coalesce(selected_story_id,0),updated_at
        FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND created_by=$4`, id, u.CompanyID, u.Role, u.ID).
		Scan(&view.Query, &view.Question, &view.Status, &view.SearchScope, &view.Outcome, &view.Ambiguous, &raw, &webRaw, &view.ErrorReason, &view.SelectedStoryID, &updated)
	if err != nil {
		return view, err
	}
	if (view.Status == "searching" || view.Status == "checking") && time.Since(updated) >= researchStale {
		view.Status, view.ErrorReason = "error", "timeout"
	}
	view.ErrorMessage = researchErrors[view.ErrorReason]
	if !slices.Contains(researchFinished, view.Status) {
		return view, nil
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
	if err = json.Unmarshal(webRaw, &view.WebCandidates); err != nil {
		return view, err
	}
	for i, c := range view.WebCandidates {
		_, storyID, err := s.corpusPublication(ctx, news.NormalizeURL(c.URL))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return view, err
		}
		view.WebCandidates[i].StoryID = storyID
	}
	// Между POST и опросом публикация могла исчезнуть из публичного корпуса.
	// Не переносим подтверждение на следующую по счёту карточку.
	missingPrimary := len(matches) > 0 && (len(view.Matches) == 0 || view.Matches[0].Item.NewsID != matches[0].NewsID)
	webMatch := len(view.WebCandidates) > 0 && view.WebCandidates[0].Verdict == "match" && view.Outcome == mlapi.OutcomeConfirmed
	if missingPrimary && !webMatch && (view.Status == "ready" || view.Status == "ambiguous") {
		if len(view.Matches)+len(view.WebCandidates) == 0 {
			view.Status, view.Outcome, view.Ambiguous = "not_confirmed", mlapi.OutcomeNotConfirmed, false
		} else {
			view.Status, view.Outcome, view.Ambiguous = "ambiguous", mlapi.OutcomeAmbiguous, true
		}
	}
	return view, nil
}

func (s *Server) researchItem(ctx context.Context, u User, newsID, storyID int64) (feedItem, error) {
	it := feedItem{Factors: []string{}}
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT n.story_id,n.id,n.title,coalesce(n.summary,''),coalesce(n.site,src.name),src.id,`+publicationURLSQL+`,coalesce(n.published_at,n.fetched_at),coalesce(f.score,0)::float8,f.score_breakdown,
        coalesce(e.factors,'{}'),coalesce(e.event_type,'other'),
        (SELECT count(*) FROM news nx JOIN sources sx ON sx.id=nx.source_id WHERE nx.story_id=n.story_id AND sx.kind IN ('rss','web','html','govuk')),
        (SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id=i.company_id WHERE i.story_id=n.story_id AND i.company_id=$3 AND i.user_role=$4 AND coalesce(i.base_profile_hash,i.profile_hash)=p.profile_hash AND ($5::boolean AND `+production.ModelSQL("i.model")+`)`+cachedInsightContentSQL(s, "n", u)+` AND `+insightVersionSQL("6")+` ORDER BY i.id DESC LIMIT 1)
        FROM news n JOIN sources src ON src.id=n.source_id LEFT JOIN news_enrichment e ON e.news_id=n.id
        LEFT JOIN feed_items f ON f.story_id=n.story_id AND f.company_id=$3 AND f.user_role=$4
        WHERE n.id=$1 AND n.story_id=$2 AND `+production.NewsSQL("n")+` AND src.kind IN ('rss','web','html','govuk') AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id)`, newsID, storyID, u.CompanyID, u.Role, s.cfg.IgnoreStubCache,
		s.insightVersions(ctx)).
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

type researchSelection struct {
	StoryID   int64  `json:"story_id"`
	Candidate *int   `json:"candidate"` // номер веб-кандидата в web_candidates, с нуля
	URL       string `json:"url"`       // или его ссылка; принимается только сохранённый кандидат этого поиска
}

func (s *Server) selectResearchNews(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "Неверный поиск.")
		return
	}
	var req researchSelection
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || (req.StoryID <= 0 && req.Candidate == nil && req.URL == "") {
		httpError(w, 400, "Выберите публикацию из результатов поиска.")
		return
	}
	if req.StoryID <= 0 {
		s.selectWebCandidate(w, r, u, id, req)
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
	err = tx.QueryRow(ctx, `SELECT matches,query,question FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND created_by=$4 AND status IN `+researchFinishedSQL+` FOR UPDATE`, id, u.CompanyID, u.Role, u.ID).Scan(&raw, &query, &question)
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
	if _, err = s.researchItem(ctx, u, chosen.NewsID, chosen.StoryID); err != nil {
		s.serverError(w, r, err)
		return
	}
	reason := "Выбрано по запросу пользователя. Значимость для компании ещё не оценена."
	if err = s.attachResearchSelection(ctx, tx, u, id, chosen.NewsID, chosen.StoryID, "", reason, "user-search-selection"); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writeSelection(w, r, u, id, chosen.NewsID, chosen.StoryID, query, question)
}

// selectWebCandidate сохраняет выбранную веб-публикацию в корпус и открывает её для разбора. Ссылка берётся
// только из сохранённых кандидатов поиска: произвольный адрес от клиента сервер не загружает.
func (s *Server) selectWebCandidate(w http.ResponseWriter, r *http.Request, u User, id int64, req researchSelection) {
	// Загрузка выбранной страницы не прерывается уходом со страницы: иначе сохранился бы только фрагмент.
	ctx := context.WithoutCancel(r.Context())
	var raw []byte
	var status string
	err := s.db.QueryRow(ctx, `SELECT web_candidates,status FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND created_by=$4`, id, u.CompanyID, u.Role, u.ID).Scan(&raw, &status)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !slices.Contains(researchFinished, status) {
		httpError(w, 409, "Поиск ещё не завершён.")
		return
	}
	var candidates []webCandidateView
	if err = json.Unmarshal(raw, &candidates); err != nil {
		s.serverError(w, r, err)
		return
	}
	var chosen *webCandidateView
	for i := range candidates {
		if (req.Candidate != nil && *req.Candidate == i) || (req.Candidate == nil && news.NormalizeURL(req.URL) == news.NormalizeURL(candidates[i].URL)) {
			chosen = &candidates[i]
			break
		}
	}
	if chosen == nil {
		httpError(w, 400, "Этой публикации нет в результатах поиска.")
		return
	}
	key := news.NormalizeURL(chosen.URL)
	// Совпадение с уже сохранённой публикацией не создаёт дубль: используется её сюжет.
	newsID, storyID, err := s.corpusPublication(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		newsID, storyID, err = s.storeWebPublication(ctx, key, *chosen, s.fetchCandidate(ctx, *chosen))
	}
	if errors.Is(err, errPublicationPending) {
		httpError(w, 409, "Публикация уже загружена и ещё обрабатывается. Повторите через минуту.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	var query, question string
	err = tx.QueryRow(ctx, `SELECT query,question FROM research_sessions WHERE id=$1 AND company_id=$2 AND user_role=$3 AND created_by=$4 FOR UPDATE`, id, u.CompanyID, u.Role, u.ID).Scan(&query, &question)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	reason := "Найдено веб-поиском по запросу пользователя. Значимость для компании ещё не оценена."
	if err = s.attachResearchSelection(ctx, tx, u, id, newsID, storyID, chosen.URL, reason, "web-search-selection"); err != nil {
		s.serverError(w, r, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writeSelection(w, r, u, id, newsID, storyID, query, question)
}

var errPublicationPending = errors.New("publication is not clustered yet")

// corpusPublication — публичная публикация корпуса с этой нормализованной ссылкой (RSS или ранее принятая из веба).
func (s *Server) corpusPublication(ctx context.Context, key string) (newsID, storyID int64, err error) {
	err = s.db.QueryRow(ctx, `SELECT n.id,n.story_id FROM news n JOIN sources src ON src.id=n.source_id
        WHERE n.url=$1 AND n.story_id IS NOT NULL AND src.kind IN ('rss','web','html','govuk') AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id)`, key).Scan(&newsID, &storyID)
	return newsID, storyID, err
}

// fetchCandidate загружает выбранную страницу на сервере. Недоступная или закрытая страница не мешает выбору:
// сохраняется поисковый фрагмент с content_scope = snippet.
func (s *Server) fetchCandidate(ctx context.Context, c webCandidateView) websearch.Page {
	fallback := websearch.Page{URL: c.URL, FetchedAt: time.Now().UTC(), ContentScope: "snippet", ContentReason: "source_unavailable"}
	if s.cfg.Web.Fetch == nil {
		return fallback
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	page, err := s.cfg.Web.Fetch.Fetch(ctx, c.URL)
	if err != nil {
		s.log.Warn("fetch selected page", "url", c.URL, "err", err)
		if errors.Is(err, websearch.ErrRestricted) {
			fallback.Restricted = true
			fallback.ContentReason = "access_restricted"
		}
		return fallback
	}
	return page
}

// storeWebPublication добавляет публикацию из веба отдельным сюжетом. Статус enriched: очередь разметки и
// ранжирование её не берут, в ленты других компаний она не попадает, пока та же ссылка не придёт из RSS
// (тогда сборщик переводит строку в очередь разметки). Гонка по одной ссылке решается уникальностью news.url.
func (s *Server) storeWebPublication(ctx context.Context, key string, c webCandidateView, page websearch.Page) (newsID, storyID int64, err error) {
	title := truncate(cmp.Or(strings.TrimSpace(page.Title), strings.TrimSpace(c.Title), c.Source, key), 500)
	summary := truncate(cmp.Or(strings.TrimSpace(c.Snippet), page.Text), 1000)
	published := page.PublishedAt
	if published.IsZero() {
		published = c.PublishedAt
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	err = tx.QueryRow(ctx, `INSERT INTO news(source_id,url,title,summary,body,published_at,fetched_at,title_simhash,status,content_scope,site,
 content_origin,content_status,content_reason,content_url,content_fetched_at,content_truncated,content_retry_after)
        VALUES('web',$1,$2,$3,nullif($4,''),$5,$6,$7,'enriched',$8,nullif($9,''),'web',$10,$11,$12,$6,$13,$14) ON CONFLICT(url) DO NOTHING RETURNING id`,
		key, title, summary, page.Text, nullTime(published), page.FetchedAt, news.SimHash(title), page.ContentScope, c.Source, contentPageStatus(page), page.ContentReason, page.URL, page.Truncated, contentPageRetry(page)).Scan(&newsID)
	if errors.Is(err, pgx.ErrNoRows) {
		tx.Rollback(ctx) //nolint:errcheck
		return s.existingPublication(ctx, key)
	}
	if err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRow(ctx, `INSERT INTO stories(title) VALUES($1) RETURNING id`, title).Scan(&storyID); err != nil {
		return 0, 0, err
	}
	if _, err = tx.Exec(ctx, `UPDATE news SET story_id=$2 WHERE id=$1`, newsID, storyID); err != nil {
		return 0, 0, err
	}
	return newsID, storyID, tx.Commit(ctx)
}

// existingPublication — ссылка уже есть в news: её успели сохранить параллельно или она пришла из RSS.
// В очереди разметки (new) сюжет назначит pipeline — ждём его. Отсеянная или не размеченная (skipped, failed)
// публикация сюжета уже не получит: открываем ей отдельный сюжет, как публикации из веба.
func (s *Server) existingPublication(ctx context.Context, key string) (newsID, storyID int64, err error) {
	var story *int64
	var status, title string
	if err = s.db.QueryRow(ctx, `SELECT id,story_id,status,title FROM news WHERE url=$1`, key).Scan(&newsID, &story, &status, &title); err != nil {
		return 0, 0, err
	}
	if story != nil {
		return s.corpusPublication(ctx, key)
	}
	if status == "new" {
		return 0, 0, errPublicationPending
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if err = tx.QueryRow(ctx, `INSERT INTO stories(title) VALUES($1) RETURNING id`, title).Scan(&storyID); err != nil {
		return 0, 0, err
	}
	tag, err := tx.Exec(ctx, `UPDATE news SET story_id=$2 WHERE id=$1 AND story_id IS NULL`, newsID, storyID)
	if err != nil {
		return 0, 0, err
	}
	if tag.RowsAffected() == 0 {
		// Сюжет успели назначить параллельно: используется он, лишний сюжет откатывается.
		tx.Rollback(ctx) //nolint:errcheck
		return s.corpusPublication(ctx, key)
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return s.corpusPublication(ctx, key)
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// attachResearchSelection открывает выбранную публикацию для разбора в контексте компании и роли:
// строка ленты без выдуманного балла и заглушка разметки, если публикация ещё не размечена.
func (s *Server) attachResearchSelection(ctx context.Context, tx pgx.Tx, u User, id, newsID, storyID int64, selectedURL, reason, model string) error {
	raw, _ := json.Marshal(mlapi.ToolRelevance{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{reason}})
	// selected: пересбор ленты в pipeline строку не удаляет; уже ранжированная строка сохраняет балл ML.
	_, err := tx.Exec(ctx, `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown,selected) VALUES($1,$2,$3,$4,0,$5,true) ON CONFLICT(company_id,user_role,story_id) DO UPDATE SET selected=true`, u.CompanyID, u.Role, storyID, newsID, raw)
	if err != nil {
		return err
	}
	// A public publication can be searchable before enrichment; the existing detail/feed path needs its row.
	_, err = tx.Exec(ctx, `INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other',$2) ON CONFLICT(news_id) DO NOTHING`, newsID, model)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE research_sessions SET selected_story_id=$2,selected_url=nullif($3,''),updated_at=now() WHERE id=$1`, id, storyID, selectedURL)
	return err
}

func (s *Server) writeSelection(w http.ResponseWriter, r *http.Request, u User, id, newsID, storyID int64, query, question string) {
	item, err := s.researchItem(r.Context(), u, newsID, storyID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, map[string]any{"research_id": id, "item": item, "question": question, "query": query})
}

// Оба инструмента работают с одним окном публичных публикаций от подключённых источников.
var researchCorpusRowsSQL = `
        FROM news n JOIN sources src ON src.id=n.source_id WHERE src.kind IN ('rss','html','govuk') AND ` + production.NewsSQL("n") + ` AND n.story_id IS NOT NULL
        AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id) ORDER BY coalesce(n.published_at,n.fetched_at) DESC,n.id DESC LIMIT 500`

func (s *Server) toolNewsCorpus(r *http.Request, _ run) (any, error) {
	rows, err := s.db.Query(r.Context(), `SELECT n.id,n.story_id,n.title,left(coalesce(n.summary,''),3000),src.name,`+publicationURLSQL+`,coalesce(n.published_at,n.fetched_at)`+researchCorpusRowsSQL)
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

type researchArticle struct {
	ID           int64  `json:"id"`
	StoryID      int64  `json:"story_id"`
	Text         string `json:"text"`
	ContentScope string `json:"content_scope"`
	Truncated    bool   `json:"truncated"`
}

// toolResearchArticles читает сохранённые тексты только для финального сравнения кандидатов.
func (s *Server) toolResearchArticles(r *http.Request, _ run) (any, error) {
	rawIDs := r.URL.Query()["id"]
	if len(rawIDs) == 0 || len(rawIDs) > 5 {
		return nil, webToolError{http.StatusBadRequest, "укажите от 1 до 5 идентификаторов публикаций"}
	}
	ids := make([]int64, 0, len(rawIDs))
	for _, raw := range rawIDs {
		id, ok := parseID(raw)
		if !ok {
			return nil, webToolError{http.StatusBadRequest, "некорректный идентификатор публикации"}
		}
		ids = append(ids, id)
	}
	const maxArticleChars = 6000
	rows, err := s.db.Query(r.Context(), `SELECT n.id,n.story_id,left(n.body,$2),n.content_scope,
	    n.content_truncated OR length(n.body)>$2 FROM news n
	    WHERE n.id=ANY($1::bigint[]) AND n.id IN (SELECT n.id`+researchCorpusRowsSQL+`)
	      AND coalesce(n.body,'')<>''`, ids, maxArticleChars)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (researchArticle, error) {
		var a researchArticle
		err := row.Scan(&a.ID, &a.StoryID, &a.Text, &a.ContentScope, &a.Truncated)
		return a, err
	})
}

func (s *Server) toolRelatedNews(r *http.Request, rn run) (any, error) {
	out := []mlapi.ToolNews{}
	if rn.StoryID == 0 {
		return out, nil
	}
	var raw []byte
	err := s.db.QueryRow(r.Context(), `SELECT matches FROM research_sessions WHERE company_id=$1 AND user_role=$2 AND selected_story_id=$3 AND status IN `+researchFinishedSQL+` ORDER BY updated_at DESC,id DESC LIMIT 1`, rn.CompanyID, rn.Role, rn.StoryID).Scan(&raw)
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
		doc, err := s.toolNews(r.Context(), match.NewsID, rn)
		if err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, nil
}
