package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

// fakeChatML отвечает на вопрос и запоминает историю, которую прислал backend.
type fakeChatML struct {
	mu        sync.Mutex
	histories [][]mlapi.ChatMessage
	release   chan struct{}
}

func (m *fakeChatML) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req mlapi.ChatRequest
	json.NewDecoder(r.Body).Decode(&req) //nolint:errcheck
	m.mu.Lock()
	m.histories = append(m.histories, req.History)
	m.mu.Unlock()
	if m.release != nil {
		<-m.release
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"answer": "Ответ на: %s", "claims": [], "suggested_questions": []}`, req.Question)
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
			VALUES (7, 'demo', 'demo://7', 'новость', 1, 'matched');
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
	mlSrv := httptest.NewServer(f.ml)
	t.Cleanup(mlSrv.Close)
	f.srv = New(Config{Secret: "test"}, pool, mlapi.NewClient(mlSrv.URL, mlapi.DefaultTimeouts()), nil, slog.New(slog.DiscardHandler))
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
	if code != http.StatusOK || json.Unmarshal([]byte(body), &conv) != nil || conv.Title != "Ставка" || conv.Role != "cfo" {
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
	if code := ask("Что со ставкой?", "q-1"); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	page := f.waitAnswered(t, conv.ID)
	if len(page.Messages) != 2 || page.Messages[1].Status != "done" || page.Messages[1].Text != "Ответ на: Что со ставкой?" ||
		page.Conversation.InsightID == nil || *page.Conversation.InsightID != f.insightID {
		t.Fatalf("after first answer: %+v", page)
	}
	// Тот же client_id — уже принятая пара, без второго запуска.
	if code := ask("Что со ставкой?", "q-1"); code != http.StatusAccepted {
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
	if len(histories) != 2 || len(histories[0]) != 0 || len(histories[1]) != 2 || histories[1][0].Content != "Что со ставкой?" ||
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
	_, body := call(t, h, "POST", "/api/conversations", "", `{"story_id": 1}`, f.cfo)
	var conv conversationView
	json.Unmarshal([]byte(body), &conv) //nolint:errcheck

	if code := askAs(t, h, conv.ID, f.cfo); code != http.StatusAccepted {
		t.Fatalf("ask: status %d", code)
	}
	if code := askAs(t, h, conv.ID, f.cfo); code != http.StatusConflict {
		t.Errorf("ask while pending: status %d", code)
	}
	if _, err := f.srv.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	close(f.ml.release)
	f.srv.runs.wg.Wait()
	_, body = call(t, h, "GET", fmt.Sprintf("/api/conversations/%d/messages", conv.ID), "", "", f.cfo)
	var page messagesPage
	json.Unmarshal([]byte(body), &page) //nolint:errcheck
	// Ответ, пришедший после восстановления, всё равно записывается: вопрос не потерян.
	if len(page.Messages) != 2 || page.Messages[1].Status != "done" {
		t.Errorf("messages = %+v", page.Messages)
	}

	// Диалог без готового разбора: вопрос не принимается, пока разбора нет.
	_, body = call(t, h, "POST", "/api/conversations", "", `{"story_id": 1}`, f.ceo)
	json.Unmarshal([]byte(body), &conv) //nolint:errcheck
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
