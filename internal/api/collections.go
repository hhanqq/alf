package api

import (
	"alf/contracts"
	"alf/internal/production"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

const collectionContextLimit = 120000
const collectionSnapshotLimit = 112000

type collectionSummary struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	StoryIDs  []int64   `json:"story_ids"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type collectionView struct {
	collectionSummary
	Items []feedItem       `json:"items"`
	Turns []collectionTurn `json:"turns"`
}

type collectionTurn struct {
	ID        int64                             `json:"id"`
	Question  string                            `json:"question"`
	Status    string                            `json:"status"`
	CreatedAt time.Time                         `json:"created_at"`
	Response  *mlapi.CollectionResponse         `json:"response,omitempty"`
	Sources   map[string]mlapi.CollectionSource `json:"sources,omitempty"`
	Error     string                            `json:"error,omitempty"`
}

// The snapshot is immutable: feed churn, new insights, profile changes and navigation cannot
// silently change the evidence of a conversation. No per-story generation is started here.
type collectionSnapshot struct {
	Items   []feedItem                        `json:"items"`
	MLItems []mlapi.CollectionItem            `json:"ml_items"`
	Sources map[string]mlapi.CollectionSource `json:"sources"`
	Profile mlapi.CollectionProfile           `json:"profile"`
}

var collectionRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)
var errCollectionPayload = errors.New("request_id already used for different payload")
var errCollectionLarge = errors.New("collection context exceeds limit")

const collectionColumns = `id,title,story_ids,created_at,updated_at`

func scanCollection(row pgx.Row) (collectionSummary, error) {
	var v collectionSummary
	err := row.Scan(&v.ID, &v.Title, &v.StoryIDs, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}

func (s *Server) listCollections(w http.ResponseWriter, r *http.Request, u User) {
	rows, err := s.db.Query(r.Context(), `SELECT `+collectionColumns+` FROM news_collections WHERE user_id=$1 AND company_id=$2 AND user_role=$3 ORDER BY updated_at DESC,id DESC LIMIT 100`, u.ID, u.CompanyID, u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (collectionSummary, error) { return scanCollection(row) })
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, list)
}

type collectionReader interface {
	contextReader
	rowQuerier
}

func readCollection(ctx context.Context, db collectionReader, u User, id int64) (collectionView, collectionSnapshot, error) {
	var v collectionView
	var snap collectionSnapshot
	var raw []byte
	err := db.QueryRow(ctx, `SELECT `+collectionColumns+`,snapshot FROM news_collections WHERE id=$1 AND user_id=$2 AND company_id=$3 AND user_role=$4`, id, u.ID, u.CompanyID, u.Role).Scan(&v.ID, &v.Title, &v.StoryIDs, &v.CreatedAt, &v.UpdatedAt, &raw)
	if err != nil {
		return v, snap, err
	}
	if err = json.Unmarshal(raw, &snap); err != nil {
		return v, snap, err
	}
	if unsafeStoredPayload(raw) {
		return v, snap, errLegacyOutput
	}
	v.Items = snap.Items
	rows, err := db.Query(ctx, `SELECT id,question,status,created_at,response,sources,coalesce(error,'') FROM collection_turns WHERE collection_id=$1 ORDER BY id`, id)
	if err != nil {
		return v, snap, err
	}
	v.Turns, err = pgx.CollectRows(rows, scanCollectionTurn)
	return v, snap, err
}

func scanCollectionTurn(row pgx.CollectableRow) (collectionTurn, error) {
	var v collectionTurn
	var response, sources []byte
	err := row.Scan(&v.ID, &v.Question, &v.Status, &v.CreatedAt, &response, &sources, &v.Error)
	if err == nil && len(response) > 0 {
		err = json.Unmarshal(response, &v.Response)
	}
	if err == nil && len(sources) > 0 {
		err = json.Unmarshal(sources, &v.Sources)
	}
	if unsafeStoredPayload(response) || unsafeStoredPayload(sources) {
		v.Status = "error"
		v.Error = legacyUnavailable
		v.Response = nil
		v.Sources = nil
	}
	return v, err
}

func (s *Server) getCollection(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "неверный id")
		return
	}
	v, _, err := readCollection(r.Context(), s.db, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) createCollection(w http.ResponseWriter, r *http.Request, u User) {
	var req struct {
		StoryIDs  []int64 `json:"story_ids"`
		Title     string  `json:"title"`
		RequestID string  `json:"request_id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpError(w, 400, "неверный запрос")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	seen := map[int64]bool{}
	for _, id := range req.StoryIDs {
		if id <= 0 || seen[id] {
			httpError(w, 422, "нужны разные идентификаторы событий")
			return
		}
		seen[id] = true
	}
	if len(req.StoryIDs) < 1 || len(req.StoryIDs) > 100 || utf8.RuneCountInString(req.Title) > 300 || collectionControlText(req.Title) || !collectionRequestID.MatchString(req.RequestID) {
		httpError(w, 422, "выберите от 1 до 100 разных событий; нужен request_id, заголовок до 300 символов")
		return
	}
	payload, _ := json.Marshal(req)
	hash := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(hash[:])
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	// Serialize concurrent retries before reading snapshots, including the absent-row case.
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("collection:%d:%s:%s:%s", u.ID, u.CompanyID, u.Role, req.RequestID))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var id int64
	var previous string
	err = tx.QueryRow(ctx, `SELECT id,request_hash FROM news_collections WHERE user_id=$1 AND company_id=$2 AND user_role=$3 AND request_id=$4`, u.ID, u.CompanyID, u.Role, req.RequestID).Scan(&id, &previous)
	created := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !created {
		s.serverError(w, r, err)
		return
	}
	if !created && previous != fingerprint {
		httpError(w, 409, "request_id уже использован для другой подборки")
		return
	}
	if created {
		snap, e := s.snapshotCollection(ctx, tx, u, req.StoryIDs)
		if errors.Is(e, errCollectionLarge) {
			httpError(w, 422, "Материалы слишком велики для общего анализа. Уменьшите подборку.")
			return
		}
		if e != nil {
			s.serverError(w, r, e)
			return
		}
		if req.Title == "" {
			req.Title = "Подборка · " + strconv.Itoa(len(req.StoryIDs)) + " событий"
		}
		raw, _ := json.Marshal(snap)
		err = tx.QueryRow(ctx, `INSERT INTO news_collections(user_id,company_id,user_role,title,story_ids,snapshot,request_id,request_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, u.ID, u.CompanyID, u.Role, req.Title, req.StoryIDs, raw, req.RequestID, fingerprint).Scan(&id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		s.serverError(w, r, err)
		return
	}
	v, _, err := readCollection(ctx, s.db, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if created {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func (s *Server) snapshotCollection(ctx context.Context, tx pgx.Tx, u User, ids []int64) (collectionSnapshot, error) {
	snap := collectionSnapshot{Items: []feedItem{}, MLItems: []mlapi.CollectionItem{}, Sources: map[string]mlapi.CollectionSource{}}
	err := tx.QueryRow(ctx, `SELECT profile_text,features FROM company_profiles WHERE company_id=$1`, u.CompanyID).Scan(&snap.Profile.Text, &snap.Profile.Features)
	if err != nil {
		return snap, err
	}
	var f profile.Features
	if err = json.Unmarshal(snap.Profile.Features, &f); err != nil {
		return snap, err
	}
	refs := []string{"feature:profile", "feature:okved", "feature:products", "feature:fts_countries"}
	for _, e := range f.Exposures {
		refs = append(refs, "feature:exposure."+e.Factor)
	}
	for _, id := range ids {
		var it feedItem
		var body string
		var relevance []byte
		err = tx.QueryRow(ctx, `SELECT f.story_id,n.id,n.title,coalesce(n.summary,''),src.name,src.id,
		 CASE WHEN m.story_id IS NOT NULL THEN m.source_url ELSE `+publicationURLSQL+` END,coalesce(n.published_at,n.fetched_at),f.score::float8,f.score_breakdown,
		 e.factors,coalesce(e.event_type,''),(SELECT count(*) FROM news x WHERE x.story_id=f.story_id AND `+production.NewsSQL("x")+`),m.story_id IS NOT NULL,coalesce(n.body,''),
		 (SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id=i.company_id AND p.profile_hash=coalesce(i.base_profile_hash,i.profile_hash)
		 WHERE i.story_id=f.story_id AND i.company_id=f.company_id AND i.user_role=f.user_role AND ($5::boolean AND `+production.ModelSQL("i.model")+`)`+cachedInsightContentSQL(s, "n", u)+` AND `+insightVersionSQL("6")+` ORDER BY i.id DESC LIMIT 1)
		 FROM feed_items f JOIN news n ON n.id=f.news_id JOIN sources src ON src.id=n.source_id JOIN news_enrichment e ON e.news_id=n.id
		 LEFT JOIN manual_events m ON m.story_id=f.story_id
		 WHERE f.company_id=$1 AND f.user_role=$2 AND f.story_id=$3 AND `+production.NewsSQL("n")+` AND coalesce(n.published_at,n.fetched_at)<=now()
		 AND (m.story_id IS NULL OR (m.company_id=$1 AND m.user_role=$2 AND m.created_by=$4)) `+savedNewsSQL("n", u)+savedCreatedSQL("f", u), u.CompanyID, u.Role, id, u.ID, s.cfg.IgnoreStubCache, s.insightVersions(ctx)).Scan(
			&it.StoryID, &it.NewsID, &it.Title, &it.Summary, &it.Source, &it.SourceID, &it.URL, &it.PublishedAt, &it.Score, &relevance, &it.Factors, &it.EventType, &it.Sources, &it.IsManual, &body, &it.InsightID)
		if err != nil {
			return snap, err
		}
		if err = json.Unmarshal(relevance, &it.Relevance); err != nil {
			return snap, err
		}
		ref := fmt.Sprintf("news:%d", it.NewsID)
		text := strings.Join([]string{it.Title, it.Summary, body}, "\n")
		if it.IsManual {
			text = "Материал добавлен пользователем; внешняя проверка не выполнена.\n" + text
		}
		snap.Sources[ref] = mlapi.CollectionSource{Ref: ref, Kind: "news", Title: it.Title, Text: text, URL: it.URL, Date: it.PublishedAt.Format(time.DateOnly), SourceID: it.SourceID, NewsID: it.NewsID, StoryID: it.StoryID}
		n, contentErr := readToolNews(ctx, tx, it.NewsID, run{CompanyID: u.CompanyID, Role: u.Role})
		if contentErr != nil {
			return snap, contentErr
		}
		source := snap.Sources[ref]
		source.NewsContent = n.NewsContent
		snap.Sources[ref] = source
		mi := mlapi.CollectionItem{StoryID: it.StoryID, Title: it.Title}
		if it.InsightID != nil {
			var raw []byte
			var ins mlapi.Insight
			var applied []mlapi.ConfirmedFact
			if err = tx.QueryRow(ctx, `SELECT payload,created_at,applied_context FROM insights WHERE id=$1 AND company_id=$2 AND user_role=$3`, *it.InsightID, u.CompanyID, u.Role).Scan(&raw, &it.InsightUpdatedAt, &applied); err != nil {
				return snap, err
			}
			if err = json.Unmarshal(raw, &ins); err != nil {
				return snap, err
			}
			for _, fact := range applied {
				snap.Sources[fact.Ref] = mlapi.CollectionSource{Ref: fact.Ref, Kind: "feature", Text: fact.Statement, Title: "Уточнение пользователя · " + fact.Subject, Date: fact.ConfirmedOn, StoryID: id}
			}
			ins.Headline = it.Title

			for _, block := range claimBlocks(&ins) {
				for _, c := range *block {
					for _, ref := range c.Sources {
						// Related unselected news never becomes collection evidence.
						if !strings.HasPrefix(ref, "news:") {
							refs = append(refs, ref)
						}
					}
				}
			}
			mi.Insight = &ins
		}
		snap.Items = append(snap.Items, it)
		snap.MLItems = append(snap.MLItems, mi)
	}
	resolved, err := resolveSourceRefs(ctx, tx, refs, f, u.Role)
	if err != nil {
		return snap, err
	}
	for ref, src := range resolved {
		raw, _ := json.Marshal(src)
		var dst mlapi.CollectionSource
		json.Unmarshal(raw, &dst) //nolint:errcheck
		if dst.Kind == "analytics" {
			dst.Kind = "chunk"
		}
		if dst.Kind == "market" {
			dst.Text = fmt.Sprintf("%s: %s (%s)", dst.Title, strconv.FormatFloat(dst.Value, 'f', -1, 64), dst.Date)
		}
		if dst.Kind == "counterparty" {
			if cp, ok := findCounterparty(f, strings.TrimPrefix(ref, "counterparty:")); ok {
				raw, _ := json.Marshal(cp)
				dst.Text = string(raw)
			}
		}
		if ref == "feature:profile" {
			dst.Text = snap.Profile.Text + "\n" + string(snap.Profile.Features)
		}
		if (dst.Kind == "chunk" || dst.Kind == "forecast" || dst.Kind == "counterparty") && strings.TrimSpace(dst.Text) == "" {
			continue
		}
		snap.Sources[ref] = dst
	}
	for i := range snap.MLItems {
		if ins := snap.MLItems[i].Insight; ins != nil {
			for _, b := range claimBlocks(ins) {
				*b = collectionClaims(*b, snap.Sources)
			}
		}
	}
	if collectionContextBytes(snap, "", []mlapi.ChatMessage{}) > collectionSnapshotLimit {
		return snap, errCollectionLarge
	}
	return snap, nil
}

func collectionContextBytes(snap collectionSnapshot, question string, history []mlapi.ChatMessage) int {
	// Same compact UTF-8 envelope as ML; Go's JSON escaping is conservative (never undercounts).
	raw, _ := json.Marshal(struct {
		Items    []mlapi.CollectionItem            `json:"items"`
		Sources  map[string]mlapi.CollectionSource `json:"sources"`
		Profile  mlapi.CollectionProfile           `json:"profile"`
		Question string                            `json:"question"`
		History  []mlapi.ChatMessage               `json:"history"`
	}{snap.MLItems, snap.Sources, snap.Profile, question, history})
	return len(raw)
}

func collectionHistory(turns []collectionTurn) []mlapi.ChatMessage {
	history := []mlapi.ChatMessage{}
	for _, t := range turns[max(0, len(turns)-10):] {
		if t.Status == "done" && t.Response != nil {
			history = append(history, mlapi.ChatMessage{Role: "user", Content: t.Question}, mlapi.ChatMessage{Role: "assistant", Content: t.Response.Answer})
		}
	}
	return history
}

func (s *Server) postCollectionMessage(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "неверный id")
		return
	}
	var req struct {
		Question  string `json:"question"`
		RequestID string `json:"request_id"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpError(w, 400, "неверный запрос")
		return
	}
	req.Question = strings.TrimSpace(req.Question)
	if req.Question == "" || utf8.RuneCountInString(req.Question) > maxQuestionLen || collectionControlText(req.Question) || !collectionRequestID.MatchString(req.RequestID) {
		httpError(w, 422, "нужен вопрос до 4000 символов и request_id")
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	var locked int64
	err = tx.QueryRow(ctx, `SELECT id FROM news_collections WHERE id=$1 AND user_id=$2 AND company_id=$3 AND user_role=$4 FOR UPDATE`, id, u.ID, u.CompanyID, u.Role).Scan(&locked)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	rows, err := tx.Query(ctx, `SELECT id,question,status,created_at,response,sources,coalesce(error,'') FROM collection_turns WHERE collection_id=$1 AND request_id=$2`, id, req.RequestID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	previous, err := pgx.CollectRows(rows, scanCollectionTurn)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(previous) > 0 {
		if previous[0].Question != req.Question {
			httpError(w, 409, "request_id уже использован для другого вопроса")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(previous[0])
		return //nolint:errcheck
	}
	v, snap, err := readCollection(ctx, tx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if slices.ContainsFunc(v.Turns, func(t collectionTurn) bool { return t.Status == "pending" }) {
		httpError(w, 409, "дождитесь ответа на предыдущий вопрос")
		return
	}
	history := collectionHistory(v.Turns)
	if collectionContextBytes(snap, req.Question, history) > collectionContextLimit {
		httpError(w, 422, "Материалы и история слишком велики для общего анализа. Создайте меньшую подборку.")
		return
	}
	var turn collectionTurn
	err = tx.QueryRow(ctx, `INSERT INTO collection_turns(collection_id,question,request_id) VALUES($1,$2,$3) RETURNING id,question,status,created_at`, id, req.Question, req.RequestID).Scan(&turn.ID, &turn.Question, &turn.Status, &turn.CreatedAt)
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE news_collections SET updated_at=now() WHERE id=$1`, id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !s.runs.spawn(func() { s.replyCollection(u, id, turn, snap, history) }) {
		s.saveCollectionFailure(turn.ID, "Ответ прерван перезапуском сервиса. Задайте вопрос ещё раз.")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(202)
	json.NewEncoder(w).Encode(turn) //nolint:errcheck
}

func (s *Server) replyCollection(u User, id int64, turn collectionTurn, snap collectionSnapshot, history []mlapi.ChatMessage) {
	ctx, cancel := context.WithTimeout(s.bg, 4*time.Minute)
	defer cancel()
	var runID int64
	err := s.db.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_id,user_role,kind) VALUES($1,$2,$3,'chat') RETURNING id`, u.CompanyID, u.ID, u.Role).Scan(&runID)
	var resp mlapi.CollectionResponse
	if err == nil {
		_, err = s.db.Exec(ctx, `UPDATE collection_turns SET run_id=$2 WHERE id=$1 AND status='pending'`, turn.ID, runID)
	}
	if err == nil {
		err = s.hydrateCollection(ctx, u, &snap)
	}
	if err == nil && collectionContextBytes(snap, turn.Question, history) > collectionContextLimit {
		err = errCollectionLarge
	}
	if err == nil {
		if s.ml == nil {
			err = errChatML
		} else {
			resp, err = s.ml.Collection(ctx, mlapi.CollectionRequest{ProductRules: contracts.PaidProductRules, RunID: runID, CompanyID: u.CompanyID, UserRole: u.Role, Question: turn.Question, History: history, Items: snap.MLItems, Sources: snap.Sources, Profile: snap.Profile, Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(runID)}})
		}
	}
	var sources map[string]mlapi.CollectionSource
	if err == nil {
		resp, sources, err = verifyCollectionResponse(resp, snap)
	}
	if runID != 0 {
		s.finishRun(runID, err)
	}
	if err != nil {
		s.log.Error("collection reply", "collection", id, "turn", turn.ID, "err", err)
		msg := "Не удалось подготовить проверенный ответ. Задайте вопрос ещё раз."
		if errors.Is(err, errCollectionLarge) {
			msg = "Полные тексты не помещаются в один разбор. Создайте подборку из меньшего числа материалов."
		}
		if s.bg.Err() != nil {
			msg = "Ответ прерван перезапуском сервиса. Задайте вопрос ещё раз."
		}
		s.saveCollectionFailure(turn.ID, msg)
		return
	}
	saveCtx, done := context.WithTimeout(context.WithoutCancel(s.bg), 10*time.Second)
	defer done()
	raw, _ := json.Marshal(resp)
	evidence, _ := json.Marshal(sources)
	_, err = s.db.Exec(saveCtx, `UPDATE collection_turns SET status='done',response=$2,sources=$3,error=NULL WHERE id=$1 AND status='pending'`, turn.ID, raw, evidence)
	if err == nil {
		_, err = s.db.Exec(saveCtx, `UPDATE news_collections SET updated_at=now() WHERE id=$1`, id)
	}
	if err != nil {
		s.log.Error("save collection reply", "turn", turn.ID, "err", err)
	}
}

func (s *Server) saveCollectionFailure(id int64, msg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := s.db.Exec(ctx, `UPDATE collection_turns SET status='error',error=$2 WHERE id=$1 AND status='pending'`, id, msg); err != nil {
		s.log.Error("save collection failure", "turn", id, "err", err)
	}
}

func (s *Server) recoverCollectionTurns(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `UPDATE collection_turns SET status='error',error='Ответ прерван перезапуском сервиса. Задайте вопрос ещё раз.' WHERE status='pending'`)
	return err
}

var collectionNumbers = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)

func collectionControlText(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' })
}

// Scope is checked against the exact persisted map, rather than resolving model refs against
// the whole database. Claims with even one foreign ref are discarded in their entirety.
func collectionClaims(in []mlapi.Claim, sources map[string]mlapi.CollectionSource) []mlapi.Claim {
	out := []mlapi.Claim{}
	for _, c := range in {
		c.Text = strings.TrimSpace(c.Text)
		if c.Text == "" || len(c.Text) > 8000 || collectionControlText(c.Text) || len(c.Sources) == 0 || len(c.Sources) > 30 {
			continue
		}
		var evidence strings.Builder
		valid := true
		news, fact, bank := false, false, false
		for _, ref := range c.Sources {
			src, ok := sources[ref]
			if !ok || src.Ref != ref {
				valid = false
				break
			}
			evidence.WriteString(src.Title + " " + src.Text + " " + src.Date + " ")
			news = news || strings.HasPrefix(ref, "news:")
			bank = bank || strings.HasPrefix(ref, "chunk:") || strings.HasPrefix(ref, "forecast:")
			fact = fact || strings.HasPrefix(ref, "news:") || strings.HasPrefix(ref, "market:") || strings.HasPrefix(ref, "counterparty:")
		}
		if !valid || (c.Kind == mlapi.KindFact && !fact) || (c.Kind == mlapi.KindAnalytics && !bank) || (c.Kind == mlapi.KindModel && !news) || !slices.Contains([]string{mlapi.KindFact, mlapi.KindAnalytics, mlapi.KindModel}, c.Kind) {
			continue
		}
		text := strings.ToLower(evidence.String())
		for _, n := range collectionNumbers.FindAllString(c.Text, -1) {
			if !slices.Contains(collectionNumbers.FindAllString(text, -1), n) {
				valid = false
				break
			}
		}
		// ML's semantic verifier checks support; word overlap is not evidence and would
		// incorrectly discard valid paraphrases and cross-news causal reasoning.
		if !valid {
			continue
		}
		c.Sources = slices.Compact(slices.Clone(c.Sources))
		// Product is free model text too; the collection does not make unsourced product claims.
		c.Product = ""
		out = append(out, c)
	}
	return out
}

func verifyCollectionResponse(resp mlapi.CollectionResponse, snap collectionSnapshot) (mlapi.CollectionResponse, map[string]mlapi.CollectionSource, error) {
	if !production.ModelAllowed(resp.Model) {
		return resp, nil, errLegacyOutput
	}
	known := make(map[string]Source, len(snap.Sources))
	for ref, src := range snap.Sources {
		known[ref] = Source{Ref: ref, Kind: src.Kind, Title: src.Title, Text: src.Text}
	}
	sources := map[string]mlapi.CollectionSource{}
	blocks := []*[]mlapi.Claim{&resp.Claims, &resp.Summary, &resp.Connections, &resp.Risks, &resp.Opportunities, &resp.Actions}
	dropped := false
	for _, b := range blocks {
		before := len(*b)
		*b = collectionClaims(*b, snap.Sources)
		for i := range *b {
			c := &(*b)[i]
			if m := c.PaidSolution; m != nil {
				event := snap.Sources[m.Event.Ref]
				if event.Kind != "news" || event.SourceID == "manual" || !verifiedProduct(*c, m.Event.Ref, known) ||
					slices.ContainsFunc(m.Company, func(p mlapi.ProductProof) bool {
						story := snap.Sources[p.Ref].StoryID
						return story != 0 && story != event.StoryID
					}) {
					c.PaidSolution = nil
				}
			}
		}
		dropped = dropped || len(*b) != before
	}
	all := []mlapi.Claim{}
	seen := map[string]bool{}
	for _, b := range blocks {
		for _, c := range *b {
			if !seen[c.Text] {
				all = append(all, c)
				seen[c.Text] = true
			}
			for _, ref := range c.Sources {
				src := snap.Sources[ref]
				if src.Kind == "chunk" {
					src.Kind = "analytics"
				}
				sources[ref] = src
			}
		}
	}
	if len(all) == 0 {
		return resp, nil, errors.New("collection has no supported claims")
	}
	// Free-form prose, limitations and suggested questions are not an independent evidence channel.
	// Build the answer only from validated claims; unsupported raw ML text is never persisted.
	resp.Claims = all
	answerClaims := slices.Concat(resp.Summary, resp.Connections, resp.Actions[:min(1, len(resp.Actions))])
	if len(answerClaims) == 0 {
		answerClaims = all
	}
	paragraphs := []string{}
	answerSeen := map[string]bool{}
	for _, c := range answerClaims {
		if !answerSeen[c.Text] {
			paragraphs = append(paragraphs, c.Text)
			answerSeen[c.Text] = true
		}
	}
	resp.Answer = strings.Join(paragraphs, "\n\n")
	resp.SuggestedQuestions = []string{"Какие условия стоит уточнить для компании?", "Какие действия приоритетны?"}
	resp.Limitations = []string{"Основания зафиксированы на дату создания подборки; актуальные условия договоров, планы и ограничения компании следует уточнить перед решением."}
	if dropped {
		resp.Limitations = append(resp.Limitations, "Часть утверждений исключена при проверке источников.")
	}
	if slices.ContainsFunc(snap.MLItems, func(it mlapi.CollectionItem) bool { return it.Insight == nil }) {
		resp.Limitations = append(resp.Limitations, "Для части событий готовых отдельных разборов нет; они автоматически не запускались.")
	}
	return resp, sources, nil
}
