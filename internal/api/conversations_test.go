package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

// fakeChatML отвечает на вопрос и запоминает запросы backend. release задерживает ответ, пока тест его не закроет
// (или backend не оборвёт запрос); started получает сигнал о каждом принятом вызове; status — ответ ошибкой.
type fakeChatML struct {
	mu        sync.Mutex
	histories [][]mlapi.ChatMessage
	requests  []mlapi.ChatRequest
	release   chan struct{}
	started   chan struct{}
	status    int
	response  string
}

func (m *fakeChatML) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req mlapi.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.histories = append(m.histories, req.History)
	m.requests = append(m.requests, req)
	release, started, status, response := m.release, m.started, m.status, m.response
	m.mu.Unlock()
	if started != nil {
		started <- struct{}{}
	}
	if release != nil {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
	}
	if status != 0 {
		http.Error(w, "ML недоступен", status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if response != "" {
		fmt.Fprint(w, response)
		return
	}
	fmt.Fprintf(w, `{"model":"test-model","answer": "Ответ на: %s", "claims": [], "suggested_questions": []}`, req.Question)
}

// hold задерживает следующие ответы ML до закрытия возвращённого канала; started сигналит о каждом вызове.
func (m *fakeChatML) hold() (release, started chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.release, m.started = make(chan struct{}), make(chan struct{}, 32)
	return m.release, m.started
}

func (m *fakeChatML) setStatus(status int) {
	m.mu.Lock()
	m.status = status
	m.mu.Unlock()
}

func (m *fakeChatML) calls() []mlapi.ChatRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

type conversationFixture struct {
	srv       *Server
	ml        *fakeChatML
	cfo, ceo  *http.Cookie
	insightID int64
}

func newConversationFixture(t *testing.T) conversationFixture {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash) VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h1');
		INSERT INTO users (login, display_name, role, roles, company_id) VALUES
			('c1_cfo', 'Финдиректор', 'cfo', '{cfo,treasurer}', 'C1'), ('c1_ceo', 'Гендиректор', 'ceo', '{}', 'C1');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (1, 'Ставка');
		INSERT INTO news (id, source_id, url, title, story_id, status) OVERRIDING SYSTEM VALUE
			VALUES (7, 'rbc', 'https://test.invalid/7', 'новость', 1, 'matched');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES
			('C1', 'cfo', 1, 7, 0.5, '{}'), ('C1', 'ceo', 1, 7, 0.5, '{}')`)
	if err != nil {
		t.Fatal(err)
	}
	f := conversationFixture{ml: &fakeChatML{}}
	err = pool.QueryRow(ctx, `INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version)
		VALUES ('C1', 'cfo', 1, 'h1', '{"headline": "Итог"}', 'm', 'v') RETURNING id`).Scan(&f.insightID)
	if err != nil {
		t.Fatal(err)
	}
	mlSrv := newMLTestServer(f.ml)
	t.Cleanup(mlSrv.Close)
	f.srv = New(Config{Secret: "test", IgnoreStubCache: true}, pool, mlapi.NewClient(mlSrv.URL, mlapi.DefaultTimeouts()), nil, slog.New(slog.DiscardHandler))
	t.Cleanup(func() { f.srv.runs.wg.Wait() })
	f.cfo = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	f.ceo = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_ceo")}
	return f
}

type messagesPage struct {
	Conversation conversationView `json:"conversation"`
	Messages     []messageView    `json:"messages"`
	HasMore      bool             `json:"has_more"`
}

// waitAnswered ждёт, пока фоновый ответ на последний вопрос будет записан.
func (f conversationFixture) waitAnswered(t *testing.T, id int64) messagesPage {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		code, body := call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/conversations/%d/messages", id), "", "", f.cfo)
		var page messagesPage
		if code != http.StatusOK || json.Unmarshal([]byte(body), &page) != nil {
			t.Fatalf("messages: status %d, body %s", code, body)
		}
		if !page.Conversation.Pending {
			return page
		}
		if time.Now().After(deadline) {
			t.Fatalf("answer still pending: %s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestConversationHistory(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()

	code, body := call(t, h, "POST", "/api/conversations", "", `{"story_id": 1, "client_id": "c-1"}`, f.cfo)
	var conv conversationView
	if code != http.StatusOK || json.Unmarshal([]byte(body), &conv) != nil || conv.Title != "новость" || conv.Role != "cfo" {
		t.Fatalf("create: status %d, body %s", code, body)
	}
	// Повторная отправка формы — тот же диалог.
	if _, again := call(t, h, "POST", "/api/conversations", "", `{"story_id": 1, "client_id": "c-1"}`, f.cfo); !jsonHasID(again, conv.ID) {
		t.Errorf("repeated create: %s", again)
	}

	ask := func(text, clientID string) int {
		t.Helper()
		code, _ := call(t, h, "POST", fmt.Sprintf("/api/conversations/%d/messages", conv.ID), "",
			fmt.Sprintf(`{"text": %q, "client_id": %q}`, text, clientID), f.cfo)
		return code
	}
	firstQuestion := strings.Repeat("я", 3950) + " Учитывай только платежи в юанях."
	if code := ask(firstQuestion, "q-1"); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	page := f.waitAnswered(t, conv.ID)
	if len(page.Messages) != 2 || page.Messages[1].Status != "done" || page.Messages[1].Text != "Ответ на: "+firstQuestion ||
		page.Conversation.InsightID == nil || *page.Conversation.InsightID != f.insightID {
		t.Fatalf("after first answer: %+v", page)
	}
	// Тот же client_id — уже принятая пара, без второго запуска.
	if code := ask(firstQuestion, "q-1"); code != http.StatusAccepted {
		t.Errorf("repeated ask: status %d", code)
	}
	if code := ask("А курс?", "q-2"); code != http.StatusAccepted {
		t.Fatalf("second ask: status %d", code)
	}
	page = f.waitAnswered(t, conv.ID)
	if len(page.Messages) != 4 {
		t.Fatalf("messages = %+v", page.Messages)
	}
	f.ml.mu.Lock()
	histories := f.ml.histories
	f.ml.mu.Unlock()
	if len(histories) != 2 || len(histories[0]) != 0 || len(histories[1]) != 2 || histories[1][0].Content != firstQuestion ||
		histories[1][1].Role != "assistant" {
		t.Errorf("histories sent to ML = %+v", histories)
	}

	// Список — из сохранённой истории; другой пользователь компании чужой диалог не видит и не открывает.
	code, body = call(t, h, "GET", "/api/conversations", "", "", f.cfo)
	var list []conversationView
	if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list) != 1 || list[0].Messages != 4 {
		t.Errorf("list: status %d, body %s", code, body)
	}
	if _, body := call(t, h, "GET", "/api/conversations", "", "", f.ceo); body != "[]\n" {
		t.Errorf("other user's list: %s", body)
	}
	if code, _ := call(t, h, "GET", fmt.Sprintf("/api/conversations/%d/messages", conv.ID), "", "", f.ceo); code != http.StatusNotFound {
		t.Errorf("other user's messages: status %d", code)
	}
	if code := askAs(t, h, conv.ID, f.ceo); code != http.StatusNotFound {
		t.Errorf("other user's ask: status %d", code)
	}

	// Частями: before отдаёт более ранние сообщения.
	code, body = call(t, h, "GET", fmt.Sprintf("/api/conversations/%d/messages?limit=2", conv.ID), "", "", f.cfo)
	if json.Unmarshal([]byte(body), &page) != nil || !page.HasMore || len(page.Messages) != 2 || page.Messages[0].Text != "А курс?" {
		t.Errorf("last page: status %d, body %s", code, body)
	}
}

// Пока ответ готовится, второй вопрос не принимается; после рестарта api незавершённый ответ — ошибка, а не вечное ожидание.
func TestConversationPendingAndRecovery(t *testing.T) {
	f := newConversationFixture(t)
	f.ml.release = make(chan struct{})
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)

	if code := askAs(t, h, conv.ID, f.cfo); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	if code := askAs(t, h, conv.ID, f.cfo); code != http.StatusConflict {
		t.Errorf("ask while pending: status %d", code)
	}
	if _, err := f.srv.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	answer := func() messagesPage {
		t.Helper()
		_, body := call(t, h, "GET", fmt.Sprintf("/api/conversations/%d/messages", conv.ID), "", "", f.cfo)
		var page messagesPage
		if err := json.Unmarshal([]byte(body), &page); err != nil || len(page.Messages) != 2 {
			t.Fatalf("messages: %s", body)
		}
		return page
	}
	// После восстановления заготовка — ошибка с текстом, диалог не заблокирован.
	if page := answer(); page.Messages[1].Status != "error" || page.Messages[1].Text == "" || page.Conversation.Pending {
		t.Errorf("after recovery: %+v", page)
	}
	// Поздний ответ того же запуска не перезаписывает итог восстановления.
	close(f.ml.release)
	f.srv.runs.wg.Wait()
	if page := answer(); page.Messages[1].Status != "error" {
		t.Errorf("late reply overwrote recovered answer: %+v", page.Messages[1])
	}
	if code := askAs(t, h, conv.ID, f.cfo); code != http.StatusAccepted {
		t.Errorf("ask after recovery: status %d", code)
	}

	// Диалог без готового разбора: вопрос не принимается, пока разбора нет.
	conv = newConversation(t, h, f.ceo, `{"story_id": 1}`)
	if code := askAs(t, h, conv.ID, f.ceo); code != http.StatusConflict {
		t.Errorf("ask without insight: status %d", code)
	}
}

func askAs(t *testing.T, h http.Handler, convID int64, cookie *http.Cookie) int {
	t.Helper()
	code, _ := call(t, h, "POST", fmt.Sprintf("/api/conversations/%d/messages", convID), "", `{"text": "Вопрос"}`, cookie)
	return code
}

func jsonHasID(body string, id int64) bool {
	var v struct {
		ID int64 `json:"id"`
	}
	return json.Unmarshal([]byte(body), &v) == nil && v.ID == id
}

// newConversation создаёт диалог и проверяет ответ.
func newConversation(t *testing.T, h http.Handler, cookie *http.Cookie, body string) conversationView {
	t.Helper()
	code, raw := call(t, h, "POST", "/api/conversations", "", body, cookie)
	var conv conversationView
	if code != http.StatusOK || json.Unmarshal([]byte(raw), &conv) != nil || conv.ID == 0 {
		t.Fatalf("create conversation %s: status %d, body %s", body, code, raw)
	}
	return conv
}

// acceptedPair — ответ 202 на вопрос: сохранённый вопрос и заготовка ответа.
type acceptedPair struct {
	Question messageView `json:"question"`
	Answer   messageView `json:"answer"`
}

// postQuestion задаёт вопрос; пара разбирается только из ответа 202. Можно вызывать из нескольких горутин.
func postQuestion(t *testing.T, h http.Handler, convID int64, cookie *http.Cookie, body string) (int, acceptedPair) {
	t.Helper()
	code, raw := call(t, h, "POST", fmt.Sprintf("/api/conversations/%d/messages", convID), "", body, cookie)
	var pair acceptedPair
	if code == http.StatusAccepted {
		if err := json.Unmarshal([]byte(raw), &pair); err != nil {
			t.Errorf("accepted question: %v, body %s", err, raw)
		}
	}
	return code, pair
}

// receive ждёт сигнала фоновой стороны; таймаут — только защита от зависания теста, а не способ упорядочить события.
func receive(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatalf("timeout waiting for %s", what)
	}
}

// Диалог продолжается в своей роли: вопрос из сессии другой роли уходит в ML с ролью и компанией диалога,
// а после отзыва роли диалога вопросы в нём не принимаются.
func TestConversationRoleSwitch(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)
	treasurer := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, sessionValue("c1_cfo", "treasurer"))}

	if code, _ := postQuestion(t, h, conv.ID, treasurer, `{"text": "Что со ставкой?"}`); code != http.StatusAccepted {
		t.Fatalf("ask from treasurer session: status %d", code)
	}
	if page := f.waitAnswered(t, conv.ID); len(page.Messages) != 2 || page.Messages[1].Status != "done" {
		t.Fatalf("answer: %+v", page.Messages)
	}
	if calls := f.ml.calls(); len(calls) != 1 || calls[0].UserRole != "cfo" || calls[0].CompanyID != "C1" {
		t.Fatalf("ML requests = %+v", calls)
	}

	// Фильтр списка по роли: диалог финдиректора не попадает в список казначея.
	if code, body := call(t, h, "GET", "/api/conversations?role=treasurer", "", "", treasurer); code != http.StatusOK || body != "[]\n" {
		t.Errorf("treasurer list: status %d, body %s", code, body)
	}
	code, body := call(t, h, "GET", "/api/conversations?role=cfo", "", "", treasurer)
	var list []conversationView
	if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list) != 1 || list[0].ID != conv.ID {
		t.Errorf("cfo list: status %d, body %s", code, body)
	}

	// Роль cfo отозвана: ни сессия казначея, ни сессия по умолчанию вопрос в диалоге финдиректора не задают.
	if _, err := f.srv.db.Exec(t.Context(), `UPDATE users SET role = 'treasurer', roles = '{treasurer}' WHERE login = 'c1_cfo'`); err != nil {
		t.Fatal(err)
	}
	for name, cookie := range map[string]*http.Cookie{"treasurer session": treasurer, "default session": f.cfo} {
		if code, _ := postQuestion(t, h, conv.ID, cookie, `{"text": "А курс?"}`); code != http.StatusForbidden {
			t.Errorf("%s after revoke: status %d", name, code)
		}
	}
	if n := len(f.ml.calls()); n != 1 {
		t.Errorf("ML called %d times after revoke", n)
	}
}

// Принятый вопрос не зависит от запроса: пользователь ушёл со страницы, пока ML готовил ответ, — ответ всё равно записан.
func TestConversationQuestionSurvivesLeaving(t *testing.T) {
	f := newConversationFixture(t)
	release, started := f.ml.hold()
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)

	ctx, leave := context.WithCancel(t.Context())
	req := httptest.NewRequestWithContext(ctx, "POST", fmt.Sprintf("/api/conversations/%d/messages", conv.ID),
		strings.NewReader(`{"text": "Что со ставкой?"}`))
	req.AddCookie(f.cfo)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	leave()
	if rec.Code != http.StatusAccepted {
		t.Fatalf("ask: status %d, body %s", rec.Code, rec.Body)
	}
	receive(t, started, "ML call")
	close(release)

	page := f.waitAnswered(t, conv.ID)
	if len(page.Messages) != 2 || page.Messages[1].Status != "done" || page.Messages[1].Text != "Ответ на: Что со ставкой?" {
		t.Fatalf("answer after leaving: %+v", page.Messages)
	}
}

// Сбой ML — ошибка с текстом, диалог не заблокирован. Остановка сервиса прерывает готовящийся ответ, а вопрос,
// принятый после остановки, сразу получает ошибку вместо вечного ожидания.
func TestConversationMLErrorAndShutdown(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	ctx := t.Context()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)

	f.ml.setStatus(http.StatusServiceUnavailable)
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text": "Первый"}`); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	page := f.waitAnswered(t, conv.ID)
	if a := page.Messages[len(page.Messages)-1]; len(page.Messages) != 2 || a.Status != "error" || !strings.Contains(a.Text, "ML-сервис") {
		t.Fatalf("after ML error: %+v", page)
	}
	var failed int
	if err := f.srv.db.QueryRow(ctx, `SELECT count(*) FROM agent_runs WHERE kind = 'chat' AND status = 'failed'`).Scan(&failed); err != nil || failed != 1 {
		t.Errorf("failed chat runs = %d, err %v", failed, err)
	}

	f.ml.setStatus(0)
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text": "Второй"}`); code != http.StatusAccepted {
		t.Fatalf("ask after ML error: status %d", code)
	}
	if page := f.waitAnswered(t, conv.ID); len(page.Messages) != 4 || page.Messages[3].Status != "done" {
		t.Fatalf("after retry: %+v", page.Messages)
	}

	release, started := f.ml.hold()
	defer close(release)
	code, pair := postQuestion(t, h, conv.ID, f.cfo, `{"text": "Третий"}`)
	if code != http.StatusAccepted {
		t.Fatalf("ask before shutdown: status %d", code)
	}
	receive(t, started, "ML call")
	f.srv.Close(ctx)
	page = f.waitAnswered(t, conv.ID)
	if a := page.Messages[len(page.Messages)-1]; a.ID != pair.Answer.ID || a.Status != "error" || !strings.Contains(a.Text, "перезапуск") {
		t.Fatalf("answer interrupted by shutdown: %+v", page.Messages)
	}
	var cancelled int
	if err := f.srv.db.QueryRow(ctx, `SELECT count(*) FROM agent_runs WHERE kind = 'chat' AND status = 'cancelled'`).Scan(&cancelled); err != nil || cancelled != 1 {
		t.Errorf("cancelled chat runs = %d, err %v", cancelled, err)
	}

	// После остановки фоновая задача не запускается: заготовка сразу становится ошибкой.
	code, pair = postQuestion(t, h, conv.ID, f.cfo, `{"text": "Четвёртый"}`)
	if code != http.StatusAccepted {
		t.Fatalf("ask after shutdown: status %d", code)
	}
	page = f.waitAnswered(t, conv.ID)
	if a := page.Messages[len(page.Messages)-1]; len(page.Messages) != 8 || a.ID != pair.Answer.ID || a.Status != "error" ||
		!strings.Contains(a.Text, "перезапуск") {
		t.Fatalf("answer after shutdown: %+v", page.Messages)
	}
	if n := len(f.ml.calls()); n != 3 {
		t.Errorf("ML called %d times, want 3", n)
	}
}

// Параллельные повторы одного вопроса (тот же client_id) — одна пара и один вызов ML. Разные вопросы параллельно:
// принимается один, остальные получают 409.
func TestConversationConcurrentQuestions(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)

	const n = 10
	codes := make([]int, n)
	pairs := make([]acceptedPair, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			codes[i], pairs[i] = postQuestion(t, h, conv.ID, f.cfo, `{"text": "Что со ставкой?", "client_id": "q-same"}`)
		})
	}
	wg.Wait()
	for i := range n {
		if codes[i] != http.StatusAccepted || pairs[i].Question.ID == 0 || pairs[i].Question.ID != pairs[0].Question.ID ||
			pairs[i].Answer.ID != pairs[0].Answer.ID {
			t.Fatalf("same client_id, request %d: status %d, pair %+v, first %+v", i, codes[i], pairs[i], pairs[0])
		}
	}
	if page := f.waitAnswered(t, conv.ID); len(page.Messages) != 2 {
		t.Fatalf("messages after retries: %+v", page.Messages)
	}
	if calls := len(f.ml.calls()); calls != 1 {
		t.Fatalf("ML called %d times, want 1", calls)
	}

	release, _ := f.ml.hold()
	for i := range n {
		wg.Go(func() {
			codes[i], _ = postQuestion(t, h, conv.ID, f.cfo, fmt.Sprintf(`{"text": "Вопрос %d"}`, i))
		})
	}
	wg.Wait()
	accepted, busy := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusAccepted:
			accepted++
		case http.StatusConflict:
			busy++
		}
	}
	if accepted != 1 || busy != n-1 {
		t.Fatalf("different questions: accepted %d, conflicts %d, codes %v", accepted, busy, codes)
	}
	close(release)
	if page := f.waitAnswered(t, conv.ID); len(page.Messages) != 4 || page.Messages[3].Status != "done" {
		t.Fatalf("messages after concurrent questions: %+v", page.Messages)
	}
	if calls := len(f.ml.calls()); calls != 2 {
		t.Errorf("ML called %d times, want 2", calls)
	}
}

// Длинный диалог: модель получает только последние historyForML завершённых реплик по порядку, а пользователь
// читает историю частями целиком (before=<первый id страницы>).
func TestConversationLongHistoryAndPaging(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	ctx := t.Context()
	conv := newConversation(t, h, f.cfo, `{"story_id": 1}`)
	const done = 30
	for i := range done {
		author := "user"
		if i%2 == 1 {
			author = "assistant"
		}
		if _, err := f.srv.db.Exec(ctx, `INSERT INTO messages (conversation_id, author, text) VALUES ($1, $2, $3)`,
			conv.ID, author, fmt.Sprintf("реплика %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	// Ошибочный ответ в историю модели не попадает.
	if _, err := f.srv.db.Exec(ctx, `INSERT INTO messages (conversation_id, author, text, status) VALUES ($1, 'assistant', 'сбой', 'error')`, conv.ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text": "Итог?"}`); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	f.waitAnswered(t, conv.ID)
	calls := f.ml.calls()
	if len(calls) != 1 || len(calls[0].History) != historyForML {
		t.Fatalf("ML requests = %+v", calls)
	}
	for i, m := range calls[0].History {
		n := done - historyForML + i
		role := "user"
		if n%2 == 1 {
			role = "assistant"
		}
		if m.Content != fmt.Sprintf("реплика %d", n) || m.Role != role {
			t.Errorf("history[%d] = %+v, want реплика %d от %s", i, m, n, role)
		}
	}

	var all []messageView
	path := fmt.Sprintf("/api/conversations/%d/messages?limit=2", conv.ID)
	for pages := 0; ; pages++ {
		if pages > 50 {
			t.Fatal("paging does not end")
		}
		code, body := call(t, h, "GET", path, "", "", f.cfo)
		var page messagesPage
		if code != http.StatusOK || json.Unmarshal([]byte(body), &page) != nil || len(page.Messages) == 0 || len(page.Messages) > 2 {
			t.Fatalf("page %s: status %d, body %s", path, code, body)
		}
		all = append(slices.Clone(page.Messages), all...)
		if !page.HasMore {
			break
		}
		path = fmt.Sprintf("/api/conversations/%d/messages?before=%d&limit=2", conv.ID, page.Messages[0].ID)
	}
	if len(all) != done+3 || all[0].Text != "реплика 0" || all[len(all)-1].Text != "Ответ на: Итог?" {
		t.Fatalf("paged history: %d messages, first %+v, last %+v", len(all), all[0], all[len(all)-1])
	}
	for i := 1; i < len(all); i++ {
		if all[i].ID <= all[i-1].ID {
			t.Fatalf("paged history out of order at %d: %d after %d", i, all[i].ID, all[i-1].ID)
		}
	}
}

// Два client_id по одному событию — два диалога. Диалог открывается только по событию из ленты роли и по разбору
// этой роли; слишком длинный client_id отклоняется.
func TestCreateConversationValidation(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	ctx := t.Context()
	a := newConversation(t, h, f.cfo, `{"story_id": 1, "client_id": "c-a"}`)
	b := newConversation(t, h, f.cfo, `{"story_id": 1, "client_id": "c-b"}`)
	if a.ID == b.ID {
		t.Fatalf("different client_id reused dialog %d", a.ID)
	}
	code, body := call(t, h, "GET", "/api/conversations?story_id=1", "", "", f.cfo)
	var list []conversationView
	if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list) != 2 {
		t.Fatalf("list by story: status %d, body %s", code, body)
	}

	_, err := f.srv.db.Exec(ctx, `
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (2, 'Курс');
		INSERT INTO news (id, source_id, url, title, story_id, status) OVERRIDING SYSTEM VALUE
			VALUES (8, 'rbc', 'https://test.invalid/8', 'курс', 2, 'matched');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES ('C1', 'ceo', 2, 8, 0.5, '{}')`)
	if err != nil {
		t.Fatal(err)
	}
	var ceoInsight int64
	err = f.srv.db.QueryRow(ctx, `INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version)
		VALUES ('C1', 'ceo', 1, 'h1', '{"headline": "Итог"}', 'm', 'v') RETURNING id`).Scan(&ceoInsight)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"story outside role feed": {`{"story_id": 2}`, http.StatusNotFound},
		"unknown story":           {`{"story_id": 999}`, http.StatusNotFound},
		"insight of another role": {fmt.Sprintf(`{"story_id": 1, "insight_id": %d}`, ceoInsight), http.StatusNotFound},
		"long client_id":          {fmt.Sprintf(`{"story_id": 1, "client_id": %q}`, strings.Repeat("я", 101)), http.StatusBadRequest},
		"no story":                {`{}`, http.StatusBadRequest},
	} {
		if code, body := call(t, h, "POST", "/api/conversations", "", tc.body, f.cfo); code != tc.want {
			t.Errorf("%s: status %d, want %d, body %s", name, code, tc.want, body)
		}
	}
	c := newConversation(t, h, f.cfo, fmt.Sprintf(`{"story_id": 1, "insight_id": %d, "client_id": %q}`, f.insightID, strings.Repeat("я", 100)))
	if c.InsightID == nil || *c.InsightID != f.insightID {
		t.Errorf("own insight: %+v", c)
	}
}

func TestGeneralConversation(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	const create = `{"general": true, "client_id": "general-first", "title": "Первый черновик"}`
	conv := newConversation(t, h, f.cfo, create)
	if conv.StoryID != nil || conv.InsightID != nil || conv.Title != "Первый черновик" || conv.Role != "cfo" {
		t.Fatalf("general conversation: %+v", conv)
	}
	if code, raw := call(t, h, "POST", "/api/conversations", "", create, f.cfo); code != 200 || !jsonHasID(raw, conv.ID) || !strings.Contains(raw, `"general":true`) {
		t.Fatalf("retry: %d %s", code, raw)
	}
	for _, invalid := range []string{`{"general":true,"story_id":1}`, `{"general":true,"insight_id":1}`} {
		if code, body := call(t, h, "POST", "/api/conversations", "", invalid, f.cfo); code != http.StatusBadRequest {
			t.Fatalf("ambiguous context accepted: %d %s", code, body)
		}
	}
	if code, _ := call(t, h, "POST", "/api/conversations", "", `{"story_id":1,"client_id":"general-first"}`, f.cfo); code != http.StatusConflict {
		t.Fatalf("reused id across contexts: %d", code)
	}
	treasurer := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, sessionValue("c1_cfo", "treasurer"))}
	if code, _ := call(t, h, "GET", fmt.Sprintf("/api/conversations/%d/messages", conv.ID), "", "", treasurer); code != http.StatusNotFound {
		t.Fatalf("general history in another role: %d", code)
	}
	if code, _ := postQuestion(t, h, conv.ID, f.ceo, `{"text":"Чужой чат"}`); code != http.StatusNotFound {
		t.Fatalf("foreign user: %d", code)
	}
	if code, raw := call(t, h, "GET", "/api/conversations?role=cfo&limit=1", "", "", f.cfo); code != http.StatusOK || strings.TrimSpace(raw) != "[]" {
		t.Fatalf("unsent conversation appeared in history: %d %s", code, raw)
	}
	const message = `{"text":"Обзор отрасли","client_id":"first"}`
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, message); code != http.StatusAccepted {
		t.Fatalf("first question: %d", code)
	}
	page := f.waitAnswered(t, conv.ID)
	if len(page.Messages) != 2 || page.Messages[1].Status != "done" {
		t.Fatalf("first answer: %+v", page)
	}
	if code, pair := postQuestion(t, h, conv.ID, f.cfo, message); code != http.StatusAccepted || pair.Question.ID != page.Messages[0].ID {
		t.Fatalf("message retry: %d %+v", code, pair)
	}
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text":"Подробнее"}`); code != http.StatusAccepted {
		t.Fatalf("second question: %d", code)
	}
	page = f.waitAnswered(t, conv.ID)
	if page.Conversation.Title != "Обзор отрасли" {
		t.Errorf("history title after second message: %q", page.Conversation.Title)
	}
	newConversation(t, h, f.cfo, `{"general":true,"client_id":"empty-newer"}`)
	code, rawList := call(t, h, "GET", "/api/conversations?role=cfo&limit=1", "", "", f.cfo)
	var list []conversationView
	if code != 200 || json.Unmarshal([]byte(rawList), &list) != nil || len(list) != 1 || list[0].ID != conv.ID {
		t.Fatalf("empty conversation hid nonempty result: %d %s", code, rawList)
	}
	calls := f.ml.calls()
	if len(page.Messages) != 4 || len(calls) != 2 || len(calls[1].History) != 2 || calls[1].History[0].Content != "Обзор отрасли" || calls[1].CompanyID != "C1" || calls[1].UserRole != "cfo" || calls[1].NewsID != 0 {
		t.Fatalf("history/context: %+v, %+v", page, calls)
	}
	raw, err := json.Marshal(calls[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"general":true`) || strings.Contains(string(raw), `"news_id":`) || strings.Contains(string(raw), `"insight":`) {
		t.Fatalf("general ML payload: %s", raw)
	}
	var orphan int64
	if err := f.srv.db.QueryRow(t.Context(), `INSERT INTO conversations(user_id,company_id,user_role,title)
		SELECT id, company_id, role, 'legacy' FROM users WHERE login='c1_cfo' RETURNING id`).Scan(&orphan); err != nil {
		t.Fatal(err)
	}
	if code, _ := postQuestion(t, h, orphan, f.cfo, `{"text":"Вопрос без события"}`); code != http.StatusConflict {
		t.Errorf("orphan event treated as general: %d", code)
	}

}

func TestGeneralNewsIsScopedToRun(t *testing.T) {
	f := newConversationFixture(t)
	ctx := t.Context()
	_, err := f.srv.db.Exec(ctx, `
INSERT INTO companies (id) VALUES ('C2');
INSERT INTO stories (id,title) OVERRIDING SYSTEM VALUE SELECT n, 'Событие '||n FROM generate_series(2,7) n;
INSERT INTO news (id, source_id, title, url, summary, published_at, story_id, status) OVERRIDING SYSTEM VALUE
 SELECT 10+n, CASE n WHEN 5 THEN 'manual' WHEN 7 THEN 'demo' ELSE 'rbc' END,
 'Новость '||n, 'https://test.invalid/new-'||n, 'Описание', now() + CASE n WHEN 4 THEN interval '-31 days' WHEN 6 THEN interval '2 days' ELSE interval '0 days' END, n, 'matched'
 FROM generate_series(2,7) n;
INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 SELECT CASE n WHEN 3 THEN 'C2' ELSE 'C1' END, CASE n WHEN 2 THEN 'ceo' ELSE 'cfo' END, n, 10+n, 1, '{}' FROM generate_series(2,7) n;
INSERT INTO manual_events(story_id,news_id,company_id,user_role,request_id) VALUES(5,15,'C1','cfo','manual');
`)
	if err != nil {
		t.Fatal(err)
	}
	var runID int64
	if err := f.srv.db.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_role,kind) VALUES('C1','cfo','chat') RETURNING id`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	h := f.srv.ToolsHandler()
	const path = "/internal/tools/general_news"
	if code, _ := call(t, h, "GET", path, "", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous access: %d", code)
	}
	code, body := call(t, h, "GET", path+"?company_id=C2&role=ceo", f.srv.runToken(runID), "", nil)
	var news []mlapi.ToolNews
	if code != http.StatusOK || json.Unmarshal([]byte(body), &news) != nil || len(news) != 1 || news[0].ID != 7 || news[0].ContentScope != "snippet" || news[0].Ref != "news:7" {
		t.Fatalf("scoped news: %d %s", code, body)
	}
}

func TestGeneralConversationRejectsUnverifiedAnswerText(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"general":true}`)
	for _, tc := range []struct{ raw, status, want string }{
		{`{"model":"real-model","answer":"Чужой факт и верный факт","claims":[{"kind":"fact","text":"Чужой факт","sources":["news:8","feature:profile"]},{"kind":"model","text":"Верный факт","sources":["feature:profile"]}],"limitations":["Недостаточно истории"],"suggested_questions":["Чужой факт?"]}`, "done", "Верный факт\n\nНедостаточно истории"},
		{`{"model":"real-model","answer":"Чужой факт","claims":[{"kind":"fact","text":"Чужой факт","sources":["news:8"]}]}`, "done", "Недостаточно подтверждённых данных для ответа."},
		{`{"unavailable_reason":"budget_exhausted","answer":"Чужой факт","claims":[],"suggested_questions":[]}`, "error", "Дневной лимит модели исчерпан. Попробуйте позже."},
		{`{"unavailable_reason":"model_not_configured","claims":[],"suggested_questions":[]}`, "error", "Модель для общего чата не настроена."},
		{`{"model":"stub","unavailable_reason":"budget_exhausted","claims":[]}`, "error", "ML-сервис не ответил. Задайте вопрос ещё раз позже."},
		{`{"reply_kind":"clarification","answer":"Чужой факт","claims":[{"kind":"fact","text":"Чужой факт","sources":["news:8"]}]}`, "error", "ML-сервис не ответил. Задайте вопрос ещё раз позже."},
		{`{"reply_kind":"clarification","model":"stub","answer":"Чужой факт"}`, "error", "ML-сервис не ответил. Задайте вопрос ещё раз позже."},
		{`{"reply_kind":"clarification","answer":"Чужой факт","limitations":["Чужой факт"]}`, "error", "ML-сервис не ответил. Задайте вопрос ещё раз позже."},
		{`{"answer":"Чужой факт","claims":[]}`, "error", "ML-сервис не ответил. Задайте вопрос ещё раз позже."},
	} {
		f.ml.mu.Lock()
		f.ml.response = tc.raw
		f.ml.mu.Unlock()
		if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text":"Что известно?"}`); code != 202 {
			t.Fatalf("post: %d", code)
		}
		page := f.waitAnswered(t, conv.ID)
		a := page.Messages[len(page.Messages)-1]
		if a.Status != tc.status || a.Text != tc.want || strings.Contains(string(a.Answer), "Чужой факт") {
			t.Errorf("response %s: got %+v", tc.raw, a)
		}
	}
}

func TestGeneralConversationClarificationHistory(t *testing.T) {
	f := newConversationFixture(t)
	h := f.srv.Handler()
	conv := newConversation(t, h, f.cfo, `{"general":true}`)
	const offer = "Показать новости по закупкам?"
	f.ml.response = `{"reply_kind":"clarification","answer":"Показать новости по закупкам?","claims":[],"suggested_questions":["Что важного для компании?"]}`
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text":"Привет"}`); code != http.StatusAccepted {
		t.Fatalf("first question: %d", code)
	}
	page := f.waitAnswered(t, conv.ID)
	a := page.Messages[1]
	var saved chatResult
	if a.Status != "done" || a.Text != offer || json.Unmarshal(a.Answer, &saved) != nil ||
		saved.Response.ReplyKind != "clarification" || len(saved.Sources) != 0 || len(saved.Response.SuggestedQuestions) != 1 {
		t.Fatalf("saved clarification: %+v", a)
	}

	f.ml.mu.Lock()
	f.ml.response = ""
	f.ml.mu.Unlock()
	if code, _ := postQuestion(t, h, conv.ID, f.cfo, `{"text":"хочу"}`); code != http.StatusAccepted {
		t.Fatalf("confirmation: %d", code)
	}
	page = f.waitAnswered(t, conv.ID)
	calls := f.ml.calls()
	if page.Messages[3].Status != "done" || len(calls) != 2 || len(calls[1].History) != 2 ||
		calls[1].History[1] != (mlapi.ChatMessage{Role: "assistant", Content: offer}) {
		t.Fatalf("confirmation history: %+v", calls)
	}
}

func TestHistoryKeepsOfferAtEndOfLongReply(t *testing.T) {
	const offer = "Показать новости по закупкам?"
	history := sanitizeHistory([]mlapi.ChatMessage{{Role: "assistant", Content: strings.Repeat("сводка ", 400) + offer}})
	if len(history) != 1 || len([]rune(history[0].Content)) > 2000 || !strings.HasSuffix(history[0].Content, offer) {
		t.Fatal("long assistant reply lost its final offer or exceeded the history limit")
	}
}

func TestConversationSuggestedFollowup(t *testing.T) {
	for _, scenario := range []struct{ name, create string }{
		{"general", `{"general":true}`},
		{"event", `{"story_id":1}`},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			f := newConversationFixture(t)
			h := f.srv.Handler()
			conv := newConversation(t, h, f.cfo, scenario.create)
			const next = "Какие отраслевые события стоит проверить?"
			const original = `{"model":"test-model","answer":"Сводка готова.","claims":[],"suggested_questions":["  Какие отраслевые события стоит проверить?  "]}`
			f.ml.response = original
			turn := func(id int64, text string, suggested bool) {
				t.Helper()
				body, err := json.Marshal(map[string]any{"text": text, "suggested_followup": true})
				if err != nil {
					t.Fatal(err)
				}
				if code, _ := postQuestion(t, h, id, f.cfo, string(body)); code != http.StatusAccepted {
					t.Fatalf("post: %d", code)
				}
				page := f.waitAnswered(t, id)
				if page.Messages[len(page.Messages)-1].Status != "done" {
					t.Fatalf("failed answer: %+v", page.Messages[len(page.Messages)-1])
				}
				calls := f.ml.calls()
				if got := calls[len(calls)-1]; got.Question != text || got.SuggestedFollowup != suggested {
					t.Fatalf("question=%q suggested=%v, want %q %v", got.Question, got.SuggestedFollowup, text, suggested)
				}
			}
			turn(conv.ID, "Что происходит в отрасли?", false)
			f.ml.mu.Lock()
			f.ml.response = ""
			f.ml.mu.Unlock()
			other := newConversation(t, h, f.cfo, `{"general":true}`)
			turn(other.ID, next, false)
			turn(conv.ID, next, true)
			turn(conv.ID, next, false)
		})
	}
}
