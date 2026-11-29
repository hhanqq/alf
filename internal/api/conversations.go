package api

import (
	"alf/internal/production"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

// Диалоги хранятся на сервере за пользователем: список не зависит от текущей ленты, история доступна
// с другого устройства, принятый вопрос не теряется при уходе со страницы. Каждый запрос проверяет владельца
// и компанию сессии: пользователи одной компании чужих диалогов не видят.

type conversationView struct {
	ID          int64     `json:"id"`
	StoryID     *int64    `json:"story_id"`
	General     bool      `json:"general"`
	StoryTitle  string    `json:"story_title,omitzero"`
	InsightID   *int64    `json:"insight_id"`
	Role        string    `json:"user_role"`
	RoleTitle   string    `json:"role_title"`
	Title       string    `json:"title"`
	LastMessage string    `json:"last_message,omitzero"`
	Pending     bool      `json:"pending"`
	Unavailable bool      `json:"unavailable,omitempty"` // есть вопрос, ответ на который ещё готовится
	Messages    int       `json:"messages"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type messageView struct {
	ID        int64           `json:"id"`
	Author    string          `json:"author"` // user, assistant
	Text      string          `json:"text"`
	Status    string          `json:"status"` // pending, done, error
	ReplyTo   *int64          `json:"reply_to"`
	Answer    json.RawMessage `json:"answer,omitzero"` // chatResult проверенного ответа
	CreatedAt time.Time       `json:"created_at"`
}

const (
	maxQuestionLen = 4000
	historyForML   = 20 // реплик предыдущей переписки в контексте модели; в базе хранится вся
)

const selectConversation = `
	SELECT c.id, c.general, c.story_id, coalesce(st.title, ''), c.insight_id, c.user_role, c.title,
		coalesce((SELECT left(m.text, 200) FROM messages m WHERE m.conversation_id = c.id AND m.status <> 'pending' AND (m.author='user' OR coalesce(m.payload->'response'->>'model','') !~* '` + production.LegacyModelPattern + `')
			ORDER BY m.id DESC LIMIT 1), ''),
		EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.status = 'pending'),
		(SELECT count(*) FROM messages m WHERE m.conversation_id = c.id),
		c.created_at, c.updated_at
	FROM conversations c LEFT JOIN stories st ON st.id = c.story_id`

func scanConversation(row pgx.Row) (conversationView, error) {
	var v conversationView
	err := row.Scan(&v.ID, &v.General, &v.StoryID, &v.StoryTitle, &v.InsightID, &v.Role, &v.Title, &v.LastMessage, &v.Pending,
		&v.Messages, &v.CreatedAt, &v.UpdatedAt)
	v.RoleTitle = roleTitle(v.Role)
	return v, err
}

// listConversations — диалоги пользователя в компании сессии, свежие первыми. Фильтры: story_id, role.
func (s *Server) listConversations(w http.ResponseWriter, r *http.Request, u User) {
	q := r.URL.Query()
	var storyID int64
	if v := q.Get("story_id"); v != "" {
		var ok bool
		if storyID, ok = parseID(v); !ok {
			httpError(w, http.StatusBadRequest, "неверный story_id")
			return
		}
	}
	rows, err := s.db.Query(r.Context(), selectConversation+`
		WHERE c.user_id = $1 AND c.company_id = $2 AND ($3 = 0 OR c.story_id = $3) AND ($4 = '' OR c.user_role = $4)
			AND (NOT c.general OR (c.user_role = $7 AND EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id=c.id AND m.author='user')))
		ORDER BY c.updated_at DESC, c.id DESC LIMIT $5 OFFSET $6`,
		u.ID, u.CompanyID, storyID, q.Get("role"), queryInt(r, "limit", 20, 100), queryInt(r, "offset", 0, 1_000_000), u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (conversationView, error) { return scanConversation(row) })
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for i := range list {
		if err = s.guardConversation(r.Context(), u, &list[i]); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	writeJSON(w, list)
}

// createConversation — общий диалог или диалог о событии в текущей роли. client_id делает создание идемпотентным.
func (s *Server) createConversation(w http.ResponseWriter, r *http.Request, u User) {
	var req struct {
		General   bool   `json:"general"`
		StoryID   *int64 `json:"story_id"`
		InsightID *int64 `json:"insight_id"`
		Title     string `json:"title"`
		ClientID  string `json:"client_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil ||
		utf8.RuneCountInString(req.ClientID) > 100 {
		httpError(w, http.StatusBadRequest, "неверные параметры диалога")
		return
	}
	if req.General && (req.StoryID != nil || req.InsightID != nil) || !req.General && (req.StoryID == nil || *req.StoryID <= 0) {
		httpError(w, http.StatusBadRequest, "укажите событие или выберите общий чат")
		return
	}
	ctx := r.Context()
	// Событие должно быть доступно в этом контексте: в ленте компании и роли (включая выбранное в поиске
	// и добавленное вручную), разбор — этой же компании и роли.
	title := "Новый чат"
	if !req.General {
		err := s.db.QueryRow(ctx, `SELECT n.title FROM feed_items f JOIN news n ON n.id=f.news_id
		WHERE f.company_id = $1 AND f.user_role = $2 AND f.story_id = $3 AND `+production.NewsSQL("n")+savedNewsSQL("n", u)+savedCreatedSQL("f", u)+``, u.CompanyID, u.Role, req.StoryID).Scan(&title)
		if errors.Is(err, pgx.ErrNoRows) {
			httpError(w, http.StatusNotFound, "событие не найдено")
			return
		}
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if req.InsightID != nil {
		var ok bool
		err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM insights WHERE id = $1 AND company_id = $2 AND user_role = $3 AND story_id = $4 AND `+production.ModelSQL("model")+`)`,
			*req.InsightID, u.CompanyID, u.Role, req.StoryID).Scan(&ok)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if !ok {
			httpError(w, http.StatusNotFound, "разбор не найден")
			return
		}
	}
	title = truncate(cmp.Or(strings.TrimSpace(req.Title), title), 300)

	var id int64
	err := s.db.QueryRow(ctx, `
		INSERT INTO conversations (user_id, company_id, user_role, story_id, insight_id, title, client_id, general)
		VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''), $8)
		ON CONFLICT (user_id, client_id) DO UPDATE SET client_id = EXCLUDED.client_id
		WHERE conversations.company_id = EXCLUDED.company_id AND conversations.user_role = EXCLUDED.user_role
		  AND conversations.general = EXCLUDED.general AND conversations.story_id IS NOT DISTINCT FROM EXCLUDED.story_id
		  AND (EXCLUDED.insight_id IS NULL OR conversations.insight_id = EXCLUDED.insight_id)
		RETURNING id`, u.ID, u.CompanyID, u.Role, req.StoryID, req.InsightID, title, req.ClientID, req.General).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpError(w, http.StatusConflict, "идентификатор запроса уже использован для другого диалога")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v, err := s.conversation(ctx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) conversation(ctx context.Context, u User, id int64) (conversationView, error) {
	v, err := scanConversation(s.db.QueryRow(ctx, selectConversation+` WHERE c.id=$1 AND c.user_id=$2 AND c.company_id=$3 AND (NOT c.general OR c.user_role=$4)`, id, u.ID, u.CompanyID, u.Role))
	if err == nil {
		err = s.guardConversation(ctx, u, &v)
	}
	return v, err
}

// conversationMessages — сообщения диалога по возрастанию; before=<id сообщения> загружает более ранние частями.
func (s *Server) conversationMessages(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	ctx := r.Context()
	conv, err := s.conversation(ctx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	before, _ := parseID(r.URL.Query().Get("before"))
	limit := queryInt(r, "limit", 50, 200)
	rows, err := s.db.Query(ctx, `
		SELECT id, author, text, status, reply_to, payload, created_at FROM messages
		WHERE conversation_id = $1 AND ($2 = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, id, before, limit+1)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	msgs, err := pgx.CollectRows(rows, scanMessage)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if conv.Unavailable {
		for i := range msgs {
			if msgs[i].Author == "assistant" {
				msgs[i].Text = legacyUnavailable
				msgs[i].Status = "error"
				msgs[i].Answer = nil
			}
		}
	}
	more := len(msgs) > limit
	msgs = msgs[:min(len(msgs), limit)]
	slices.Reverse(msgs)
	writeJSON(w, map[string]any{"conversation": conv, "messages": msgs, "has_more": more})
}

func scanMessage(row pgx.CollectableRow) (messageView, error) {
	var (
		m       messageView
		payload []byte
	)
	err := row.Scan(&m.ID, &m.Author, &m.Text, &m.Status, &m.ReplyTo, &payload, &m.CreatedAt)
	m.Answer = payload
	redactLegacyMessage(&m)
	return m, err
}

var errConversationBusy = errors.New("conversation has a pending question")

// questionText ограничивает сохранённый вопрос и его копию в истории одним числом рун.
func questionText(text string) string {
	runes := []rune(text)
	return string(runes[:min(len(runes), maxQuestionLen)])
}

// postMessage принимает вопрос: сохраняет его и заготовку ответа (pending) и готовит ответ в фоне.
// Отвечает сразу 202; результат читается через GET сообщений. Повтор с тем же client_id возвращает
// уже принятую пару и второй запуск не создаёт.
func (s *Server) postMessage(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	var req struct {
		Text     string `json:"text"`
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil ||
		strings.TrimSpace(req.Text) == "" || utf8.RuneCountInString(req.ClientID) > 100 {
		httpError(w, http.StatusBadRequest, "пустой вопрос")
		return
	}
	text := questionText(strings.TrimSpace(req.Text))
	ctx := r.Context()
	conv, err := s.conversation(ctx, u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Диалог продолжается в своей роли: смена роли в сессии не переносит его в другой контекст.
	if !u.allows(conv.Role) {
		httpError(w, http.StatusForbidden, "роль этого диалога вам больше недоступна")
		return
	}
	cu := u
	cu.Role, cu.RoleTitle = conv.Role, roleTitle(conv.Role)
	if !conv.General {
		insightID, err := s.conversationInsight(ctx, cu, conv)
		if errors.Is(err, pgx.ErrNoRows) {
			httpError(w, http.StatusConflict, "разбор события ещё не готов: вопросы по нему можно задать после разбора")
			return
		}
		if err != nil {
			s.serverError(w, r, err)
			return
		}

		conv.InsightID = &insightID
	}
	question, answer, created, err := s.acceptQuestion(ctx, conv.ID, text, req.ClientID)
	if errors.Is(err, errConversationBusy) {
		httpError(w, http.StatusConflict, "дождитесь ответа на предыдущий вопрос")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Пара уже сохранена: дальше ответ не должен зависеть от запроса. Историю читает фоновая задача с контекстом
	// сервера, иначе ушедший пользователь или сбой чтения оставили бы заготовку ответа pending навсегда.
	if created {
		if !s.runs.spawn(func() { s.reply(cu, conv, question.ID, answer.ID, text) }) {
			failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			s.failReply(failCtx, answer.ID, "Сервис перезапускается. Задайте вопрос ещё раз.")
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]any{"question": question, "answer": answer}) //nolint:errcheck
}

// conversationInsight — разбор, по которому идёт диалог. Если диалог начат до готовности разбора,
// берётся последний разбор события для профиля и роли и закрепляется за диалогом.
func (s *Server) conversationInsight(ctx context.Context, u User, conv conversationView) (int64, error) {
	if conv.InsightID != nil {
		return *conv.InsightID, nil
	}
	if conv.StoryID == nil {
		return 0, pgx.ErrNoRows
	}
	var id int64
	err := s.db.QueryRow(ctx, `
		SELECT i.id FROM insights i JOIN company_profiles p ON p.company_id = i.company_id AND p.profile_hash = coalesce(i.base_profile_hash,i.profile_hash)
		WHERE i.story_id = $1 AND i.company_id = $2 AND i.user_role = $3 AND ($4::boolean AND `+production.ModelSQL("i.model")+`)
			AND `+insightVersionSQL("5")+`
		ORDER BY i.id DESC LIMIT 1`, *conv.StoryID, u.CompanyID, u.Role, s.cfg.IgnoreStubCache, s.insightVersions(ctx)).Scan(&id)
	if err != nil {
		return 0, err
	}
	_, err = s.db.Exec(ctx, `UPDATE conversations SET insight_id = $2 WHERE id = $1 AND insight_id IS NULL`, conv.ID, id)
	return id, err
}

// acceptQuestion сохраняет вопрос и заготовку ответа в одной транзакции. created=false — вопрос с этим
// client_id уже принят: возвращается существующая пара.
func (s *Server) acceptQuestion(ctx context.Context, convID int64, text, clientID string) (q, a messageView, created bool, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return q, a, false, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if _, err = tx.Exec(ctx, `SELECT id FROM conversations WHERE id = $1 FOR UPDATE`, convID); err != nil {
		return q, a, false, err
	}
	const cols = `id, author, text, status, reply_to, payload, created_at`
	if clientID != "" {
		rows, err := tx.Query(ctx, `SELECT `+cols+` FROM messages WHERE conversation_id = $1 AND
			(client_id = $2 OR reply_to = (SELECT id FROM messages WHERE conversation_id = $1 AND client_id = $2)) ORDER BY id`,
			convID, clientID)
		if err != nil {
			return q, a, false, err
		}
		pair, err := pgx.CollectRows(rows, scanMessage)
		if err != nil {
			return q, a, false, err
		}
		if len(pair) == 2 {
			return pair[0], pair[1], false, nil
		}
	}
	var busy bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM messages WHERE conversation_id = $1 AND status = 'pending')`, convID).Scan(&busy); err != nil {
		return q, a, false, err
	}
	if busy {
		return q, a, false, errConversationBusy
	}
	rows, err := tx.Query(ctx, `INSERT INTO messages (conversation_id, author, text, client_id) VALUES ($1, 'user', $2, nullif($3, ''))
		RETURNING `+cols, convID, text, clientID)
	if err == nil {
		q, err = pgx.CollectExactlyOneRow(rows, scanMessage)
	}
	if err != nil {
		return q, a, false, err
	}
	rows, err = tx.Query(ctx, `INSERT INTO messages (conversation_id, author, status, reply_to) VALUES ($1, 'assistant', 'pending', $2)
		RETURNING `+cols, convID, q.ID)
	if err == nil {
		a, err = pgx.CollectExactlyOneRow(rows, scanMessage)
	}
	if err != nil {
		return q, a, false, err
	}
	if _, err = tx.Exec(ctx, `UPDATE conversations SET updated_at = now(),
		title = CASE WHEN general AND NOT EXISTS (
			SELECT 1 FROM messages WHERE conversation_id=$1 AND author='user' AND id < $2
		) THEN left($3, 300) ELSE title END WHERE id = $1`, convID, q.ID, text); err != nil {
		return q, a, false, err
	}
	return q, a, true, tx.Commit(ctx)
}

// conversationChatRequest загружает до historyForML завершённых реплик до текущего вопроса. Историю для модели
// собирает сервер, а не клиент: в контекст не попадают чужие или подделанные реплики.
func (s *Server) conversationChatRequest(ctx context.Context, convID, upTo int64, question string) (mlapi.ChatRequest, error) {
	req := mlapi.ChatRequest{Question: question}
	rows, err := s.db.Query(ctx, `
		SELECT author, text, suggestions FROM (
			SELECT id, author, text, CASE WHEN author='assistant' THEN payload->'response'->'suggested_questions' END AS suggestions
			FROM messages WHERE conversation_id = $1 AND id < $2 AND status = 'done' AND text <> '' AND (author='user' OR coalesce(payload->'response'->>'model','') !~* '`+production.LegacyModelPattern+`')
			ORDER BY id DESC LIMIT $3) last
		ORDER BY id`, convID, upTo, historyForML)
	if err != nil {
		return req, err
	}
	var lastSuggestions []byte
	history, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mlapi.ChatMessage, error) {
		var m mlapi.ChatMessage
		return m, row.Scan(&m.Role, &m.Content, &lastSuggestions)
	})
	if err != nil {
		return req, err
	}
	req.History = sanitizeHistory(history)
	var suggestions []string
	if len(lastSuggestions) != 0 && json.Unmarshal(lastSuggestions, &suggestions) == nil {
		req.SuggestedFollowup = slices.ContainsFunc(suggestions, func(s string) bool { return strings.TrimSpace(s) == question })
	}
	return req, nil
}

// reply готовит ответ на вопрос questionID в фоне с контекстом сервера и записывает его в заготовку answerID.
func (s *Server) reply(u User, conv conversationView, questionID, answerID int64, question string) {
	req, err := s.conversationChatRequest(s.bg, conv.ID, questionID, question)
	var res chatResult
	if err == nil {
		if conv.General {
			req.General = true
			res, err = s.runChat(s.bg, u, nil, req)
		} else {
			res, err = s.answerChat(s.bg, u, *conv.InsightID, req)
		}
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(s.bg), 10*time.Second)
	defer cancel()
	if err != nil {
		msg := "Не удалось подготовить ответ. Задайте вопрос ещё раз."
		switch {
		case s.bg.Err() != nil:
			msg = replyInterrupted
		case errors.Is(err, errChatContext), errors.Is(err, errGeneralBudget), errors.Is(err, errGeneralModel):
			msg = err.Error()
		case errors.Is(err, errChatML):
			msg = "ML-сервис не ответил. Задайте вопрос ещё раз позже."
		default:
			s.log.Error("conversation reply", "message", answerID, "err", err)
		}
		s.failReply(saveCtx, answerID, msg)
		return
	}
	payload, _ := json.Marshal(res)
	if _, err := s.db.Exec(saveCtx, `UPDATE messages SET status = 'done', text = $2, payload = $3, run_id = $4
		WHERE id = $1 AND status = 'pending'`,
		answerID, res.Response.Answer, payload, res.RunID); err != nil {
		s.log.Error("save conversation reply", "message", answerID, "err", err)
	}
}

// replyInterrupted — текст ответа, прерванного остановкой сервиса (в том числе закрытого RecoverRuns после сбоя).
const replyInterrupted = "Ответ прерван перезапуском сервиса. Задайте вопрос ещё раз."

// failReply записывает в заготовку ответа answerID ошибку msg, если ответ ещё готовится.
func (s *Server) failReply(ctx context.Context, answerID int64, msg string) {
	if _, err := s.db.Exec(ctx, `UPDATE messages SET status = 'error', text = $2 WHERE id = $1 AND status = 'pending'`, answerID, msg); err != nil {
		s.log.Error("save conversation reply", "message", answerID, "err", err)
	}
}
