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
	"sync/atomic"
	"testing"
	"time"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

// Подписчик, пришедший позже, получает пройденные события; ушедший подписчик не мешает запуску.
func TestLiveRunFollow(t *testing.T) {
	var g runRegistry
	release := make(chan struct{})
	start := func(run *liveRun) {
		run.publish("run", 1)
		<-release
		run.finish("done", 2)
	}
	run, started := g.join(runKey{storyID: 1}, start)
	again, startedAgain := g.join(runKey{storyID: 1}, start)
	if !started || startedAgain || run != again {
		t.Fatalf("join: started %v, again %v, same run %v", started, startedAgain, run == again)
	}

	gone, leave := context.WithCancel(t.Context())
	left := make(chan struct{})
	go func() {
		run.follow(gone, func(string, any) {})
		close(left)
	}()
	leave()
	<-left

	close(release)
	var got []string
	run.follow(t.Context(), func(name string, _ any) { got = append(got, name) })
	if strings.Join(got, ",") != "run,done" {
		t.Errorf("late follower got %v", got)
	}
	g.wg.Wait()
	if _, startedNew := g.join(runKey{storyID: 1}, func(run *liveRun) {}); !startedNew {
		t.Error("finished run is still registered")
	}
	g.wg.Wait()
}

// fakeInsightML — ML, у которого разбор идёт, пока тест не отпустит release (или не отменится запрос).
type fakeInsightML struct {
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
	newsID  int64
}

func (m *fakeInsightML) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.calls.Add(1)
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "event: step\ndata: {\"seq\":1,\"kind\":\"plan\",\"title\":\"План\"}\n\n")
	w.(http.Flusher).Flush()
	m.started <- struct{}{}
	select {
	case <-m.release:
	case <-r.Context().Done():
		return
	}
	fmt.Fprintf(w, "event: insight\ndata: {\"headline\":\"Итог\",\"what_happened\":[{\"text\":\"Факт\",\"kind\":\"fact\",\"sources\":[\"news:%d\"]}],"+
		"\"why_it_matters\":[],\"risks\":[],\"opportunities\":[],\"actions\":[],\"bank_view\":[],\"confidence\":0.5,"+
		"\"limitations\":[],\"model\":\"m\",\"prompt_version\":\"v\"}\n\n", m.newsID)
}

type insightFixture struct {
	srv  *Server
	ml   *fakeInsightML
	user User
}

func newInsightFixture(t *testing.T) insightFixture {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id) VALUES ('C1');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash) VALUES ('C1', '{"company_id": "C1"}', 'профиль', 'h1');
		INSERT INTO users (login, display_name, role, company_id) VALUES ('c1_cfo', 'Финдиректор', 'cfo', 'C1');
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE VALUES (1, 'сюжет');
		INSERT INTO news (id, source_id, url, title, story_id, status) OVERRIDING SYSTEM VALUE
			VALUES (7, 'rbc', 'https://test.invalid/7', 'новость', 1, 'matched');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			VALUES ('C1', 'cfo', 1, 7, 0.5, '{}')`)
	if err != nil {
		t.Fatal(err)
	}
	ml := &fakeInsightML{started: make(chan struct{}, 8), release: make(chan struct{}), newsID: 7}
	mlSrv := newMLTestServer(ml)
	t.Cleanup(mlSrv.Close)
	srv := New(Config{Secret: "test"}, pool, mlapi.NewClient(mlSrv.URL, mlapi.DefaultTimeouts()), nil, slog.New(slog.DiscardHandler))
	u := User{CompanyID: "C1", Role: "cfo"}
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'c1_cfo'`).Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	return insightFixture{srv: srv, ml: ml, user: u}
}

// open вызывает обработчик разбора и возвращает поток SSE; ctx отменяет «пользователь ушёл».
func (f insightFixture) open(ctx context.Context) string {
	req := httptest.NewRequestWithContext(ctx, "POST", "/api/stories/1/insight", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()
	f.srv.generateInsight(rec, req, f.user)
	return rec.Body.String()
}

func (f insightFixture) runs(t *testing.T) string {
	t.Helper()
	var out string
	err := f.srv.db.QueryRow(t.Context(), `SELECT coalesce(string_agg(status, ',' ORDER BY id), '') FROM agent_runs`).Scan(&out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInsightCapacityFailureIsTerminal(t *testing.T) {
	f := newInsightFixture(t)
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: error\ndata: {\"code\":\"context_exceeded\",\"message\":\"article too long\"}\n\n")
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	stream := f.open(t.Context())
	if strings.Contains(stream, "event: done") || !strings.Contains(stream, "event: error") || !strings.Contains(stream, insightCapacityMessage) {
		t.Fatalf("unexpected stream: %s", stream)
	}
	response := httptest.NewRecorder()
	f.srv.listRuns(response, httptest.NewRequest("GET", "/api/runs", nil), f.user)
	var runs []runView
	mustDecode(t, response.Body.Bytes(), &runs)
	if len(runs) != 1 || runs[0].Status != "failed" || runs[0].FinishedAt == nil || runs[0].Message != insightCapacityMessage {
		t.Fatalf("unexpected runs: %+v", runs)
	}
}

// Ушедший пользователь не отменяет разбор, второе открытие во время работы подключается к тому же запуску,
// а после — разбор берётся из кэша. ML вызывается один раз.
func TestInsightRunSurvivesDisconnect(t *testing.T) {
	f := newInsightFixture(t)

	first, leave := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	var firstStream, secondStream string
	wg.Go(func() { firstStream = f.open(first) })
	<-f.ml.started
	wg.Go(func() { secondStream = f.open(t.Context()) })
	time.Sleep(100 * time.Millisecond) // второй подписчик успевает подключиться к идущему запуску
	leave()
	close(f.ml.release)
	wg.Wait()

	if !strings.Contains(firstStream, "event: step") || strings.Contains(firstStream, "event: done") {
		t.Errorf("first client stream = %q", firstStream)
	}
	if !strings.Contains(secondStream, "event: step") || !strings.Contains(secondStream, `"cached":false`) {
		t.Errorf("second client stream = %q", secondStream)
	}
	if n := f.ml.calls.Load(); n != 1 {
		t.Errorf("ML called %d times, want 1", n)
	}
	f.srv.runs.wg.Wait()
	if got := f.runs(t); got != "done" {
		t.Errorf("runs = %q, want one done", got)
	}
	if third := f.open(t.Context()); !strings.Contains(third, `"cached":true`) {
		t.Errorf("third open = %q, want cached insight", third)
	}
}

// Остановка api прерывает запуск: статус cancelled, подписчик получает ошибку, сбоем это не считается.
func TestInsightRunCancelledOnShutdown(t *testing.T) {
	f := newInsightFixture(t)

	var stream string
	done := make(chan struct{})
	go func() {
		stream = f.open(t.Context())
		close(done)
	}()
	<-f.ml.started
	f.srv.Close(t.Context())
	<-done

	if !strings.Contains(stream, "event: error") {
		t.Errorf("stream = %q, want error", stream)
	}
	if got := f.runs(t); got != "cancelled" {
		t.Errorf("runs = %q, want cancelled", got)
	}
	var failed int
	if err := f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs WHERE status = 'failed'`).Scan(&failed); err != nil || failed != 0 {
		t.Errorf("failed runs = %d, err %v", failed, err)
	}
}

// Задачи пользователя видны индикатору; после аварийного перезапуска «идущие» закрываются, а не висят вечно.
func TestListAndRecoverRuns(t *testing.T) {
	f := newFixture(t)
	h := f.srv.Handler()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	list := func(query string) []runView {
		t.Helper()
		code, body := call(t, h, "GET", "/api/runs"+query, "", "", cookie)
		var runs []runView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &runs) != nil {
			t.Fatalf("runs: status %d, body %s", code, body)
		}
		return runs
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO agent_steps (run_id, seq, kind, result) VALUES ($1, 1, 'plan', '{"title": "План"}')`, f.run); err != nil {
		t.Fatal(err)
	}
	active := list("?active=1")
	if len(active) != 2 || active[1].ID != f.run || active[1].Stage != "План" || active[0].CompanyID != "C1" {
		t.Fatalf("active runs = %+v", active) // запуск компании C2 сюда не попадает
	}

	n, err := f.srv.RecoverRuns(t.Context())
	if err != nil || n != 3 {
		t.Fatalf("recover: %d, %v", n, err)
	}
	if runs := list("?active=1"); len(runs) != 0 {
		t.Errorf("active after recovery = %+v", runs)
	}
	all := list("")
	if len(all) != 2 || all[0].Status != "cancelled" || all[0].Message == "" || all[0].Stage != "" || all[0].FinishedAt == nil {
		t.Errorf("runs after recovery = %+v", all)
	}
}

// Поиск публикаций, прерванный перезапуском на любой стадии, показывает причину, а не «Ищем»;
// зарезервированный внешний запрос не остаётся в pending.
func TestRecoverResearchSessions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	ids := map[string]int64{}
	for _, status := range []string{"searching", "checking", "ready"} {
		var id int64
		err := f.pool.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,request_id,query,status,run_id,created_by)
			VALUES('C1','cfo',$1,'Описание прерванного поиска',$2,$3,(SELECT id FROM users WHERE login = 'c1_cfo')) RETURNING id`,
			"recover-"+status, status, f.run).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids[status] = id
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO web_requests(run_id,kind,query,status) VALUES($1,'search','ставка','pending'),($1,'search','курс','ok')`, f.run); err != nil {
		t.Fatal(err)
	}
	if _, err := f.srv.RecoverRuns(ctx); err != nil {
		t.Fatal(err)
	}
	u := User{CompanyID: "C1", Role: "cfo"}
	if err := f.pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'c1_cfo'`).Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"searching", "checking"} {
		view, err := f.srv.researchView(ctx, u, ids[status])
		if err != nil || view.Status != "error" || view.ErrorReason != "interrupted" || view.ErrorMessage == "" {
			t.Errorf("%s after recovery: %+v %v", status, view, err)
		}
	}
	if view, err := f.srv.researchView(ctx, u, ids["ready"]); err != nil || view.Status != "ready" || view.ErrorReason != "" {
		t.Errorf("finished search changed: %+v %v", view, err)
	}
	var statuses string
	if err := f.pool.QueryRow(ctx, `SELECT string_agg(status,',' ORDER BY id) FROM web_requests WHERE run_id=$1`, f.run).Scan(&statuses); err != nil {
		t.Fatal(err)
	}
	if statuses != "error,ok" {
		t.Errorf("web requests after recovery: %s", statuses)
	}
}

// Задачи видит только их владелец: коллега из той же компании чужих запусков не видит, и наоборот.
func TestListRunsScopedToUser(t *testing.T) {
	f := newFixture(t)
	h := f.srv.Handler()
	var colleagueRun int64
	err := f.pool.QueryRow(t.Context(), `
		WITH u AS (INSERT INTO users (login, display_name, role, company_id) VALUES ('c1_colleague', 'Финдиректор 2', 'cfo', 'C1') RETURNING id)
		INSERT INTO agent_runs (company_id, user_id, user_role, kind) SELECT 'C1', id, 'cfo', 'chat' FROM u RETURNING id`).Scan(&colleagueRun)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(login string) []int64 {
		t.Helper()
		cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, login)}
		code, body := call(t, h, "GET", "/api/runs", "", "", cookie)
		var runs []runView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &runs) != nil {
			t.Fatalf("%s runs: status %d, body %s", login, code, body)
		}
		out := []int64{}
		for _, r := range runs {
			out = append(out, r.ID)
		}
		return out
	}
	if got := ids("c1_colleague"); !slices.Equal(got, []int64{colleagueRun}) {
		t.Errorf("colleague runs = %v, want only %d", got, colleagueRun)
	}
	if got := ids("c1_cfo"); !slices.Equal(got, []int64{f.expired, f.run}) {
		t.Errorf("owner runs = %v, want %d, %d", got, f.expired, f.run)
	}
}
