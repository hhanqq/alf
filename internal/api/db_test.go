package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

type fixture struct {
	srv                *Server
	pool               *pgxpool.Pool
	run, expired, runB int64
}

// newFixture — две компании со своими контрагентами, пользователь компании C1, запуски агента.
func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO companies (id, okved_name, region) VALUES ('C1', 'Торговля топливом', 'Москва'), ('C2', 'Строительство', 'Казань');
		INSERT INTO company_profiles (company_id, features, profile_text, profile_hash) VALUES
			('C1', '{"company_id": "C1", "payment_recipients": [{"id": "S1", "amount_rub": 10, "share": 0.5}],
				"payment_senders": [{"id": "K1", "amount_rub": 5, "share": 1}]}', 'профиль C1', 'h1'),
			('C2', '{"company_id": "C2", "payment_recipients": [{"id": "S2", "amount_rub": 7, "share": 1}]}', 'профиль C2', 'h2');
		INSERT INTO users (login, display_name, role, company_id) VALUES ('c1_cfo', 'Финдиректор', 'cfo', 'C1');`)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{srv: New(Config{Secret: "test"}, pool, nil, nil, slog.New(slog.DiscardHandler)), pool: pool}
	for _, r := range []struct {
		dst     *int64
		company string
		started string
	}{{&f.run, "C1", "now()"}, {&f.expired, "C1", "now() - interval '2 hours'"}, {&f.runB, "C2", "now()"}} {
		err := pool.QueryRow(ctx, `INSERT INTO agent_runs (company_id, user_id, kind, started_at)
			VALUES ($1, (SELECT id FROM users WHERE company_id = $1), 'insight', `+r.started+`) RETURNING id`, r.company).
			Scan(r.dst)
		if err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func call(t *testing.T, h http.Handler, method, path, auth, body string, cookie *http.Cookie) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	raw, _ := io.ReadAll(rec.Body)
	return rec.Code, string(raw)
}

func TestToolAuth(t *testing.T) {
	f := newFixture(t)
	tools := f.srv.ToolsHandler()
	runValue := "run:" + strconv.FormatInt(f.run, 10)
	other := &Server{cfg: Config{Secret: "other"}}

	for name, token := range map[string]string{
		"expired run":          f.srv.runToken(f.expired),
		"other secret":         other.runToken(f.run),
		"session signature":    f.srv.seal(purposeSession, runValue),
		"tampered id":          "run:" + strconv.FormatInt(f.runB, 10) + "." + f.srv.sign(purposeTool, runValue),
		"no run prefix":        f.srv.seal(purposeTool, strconv.FormatInt(f.run, 10)),
		"unsigned":             runValue,
		"empty":                "",
		"signature of nothing": "." + f.srv.sign(purposeTool, ""),
	} {
		if code, body := call(t, tools, "GET", "/internal/tools/company_profile", token, "", nil); code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, body %s", name, code, body)
		}
	}
	if code, _ := call(t, tools, "GET", "/internal/tools/company_profile", f.srv.runToken(f.run), "", nil); code != http.StatusOK {
		t.Errorf("valid token: status %d", code)
	}

	// Подпись токена Tool API не годится как cookie сессии.
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeTool, "c1_cfo")}
	if code, _ := call(t, f.srv.Handler(), "GET", "/api/me", "", "", cookie); code != http.StatusUnauthorized {
		t.Errorf("tool-signed session cookie: status %d", code)
	}
	cookie.Value = f.srv.seal(purposeSession, "c1_cfo")
	if code, _ := call(t, f.srv.Handler(), "GET", "/api/me", "", "", cookie); code != http.StatusOK {
		t.Errorf("session cookie: status %d", code)
	}

	// Публичный обработчик не обслуживает Tool API.
	if code, _ := call(t, f.srv.Handler(), "GET", "/internal/tools/company_profile", f.srv.runToken(f.run), "", nil); code != http.StatusNotFound {
		t.Errorf("public handler serves tools: status %d", code)
	}
}

func TestToolsScopedToRunCompany(t *testing.T) {
	f := newFixture(t)
	tools := f.srv.ToolsHandler()

	for _, tc := range []struct {
		run        int64
		company    string
		recipients []string
		senders    []string
	}{
		{f.run, "C1", []string{"S1"}, []string{"K1"}},
		{f.runB, "C2", []string{"S2"}, []string{}},
	} {
		token := f.srv.runToken(tc.run)
		code, body := call(t, tools, "GET", "/internal/tools/company_profile?company_id=C2", token, "", nil)
		var p mlapi.ToolProfile
		if code != http.StatusOK || json.Unmarshal([]byte(body), &p) != nil || p.CompanyID != tc.company {
			t.Errorf("run %d profile: status %d, body %s", tc.run, code, body)
		}
		for direction, want := range map[string][]string{"recipients": tc.recipients, "senders": tc.senders, "": tc.recipients} {
			code, body := call(t, tools, "GET", "/internal/tools/counterparties?direction="+direction, token, "", nil)
			var list []mlapi.ToolCounterparty
			if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
				t.Fatalf("run %d %s: status %d, body %s", tc.run, direction, code, body)
			}
			ids := []string{}
			for _, c := range list {
				ids = append(ids, c.ID)
			}
			if !slices.Equal(ids, want) {
				t.Errorf("run %d %s = %v, want %v", tc.run, direction, ids, want)
			}
		}
	}
}

func TestResolveOwnCounterparties(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	features, _, err := f.srv.companyFeatures(ctx, "C1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.srv.resolve(ctx, []string{"counterparty:S1", "counterparty:K1", "counterparty:S2", "counterparty:", "news:999"}, features)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["counterparty:S1"].Kind != "counterparty" || got["counterparty:K1"].Kind != "counterparty" {
		t.Errorf("resolve = %+v", got)
	}
}

func TestToolBadRequests(t *testing.T) {
	f := newFixture(t)
	tools := f.srv.ToolsHandler()
	token := f.srv.runToken(f.run)

	for _, direction := range []string{"suppliers", "customers", "bogus"} {
		if code, body := call(t, tools, "GET", "/internal/tools/counterparties?direction="+direction, token, "", nil); code != http.StatusBadRequest {
			t.Errorf("direction %s: status %d, body %s", direction, code, body)
		}
	}
	for _, body := range []string{
		`{"kind": "llm", "tokens_in": -1}`,
		`{"kind": "llm", "cost_rub": -0.5}`,
		`{"kind": "llm", "cost_rub": 1000000}`,
		`{"kind": "llm", "tokens_out": 3000000000}`,
		`{"kind": "tool"}`,
	} {
		if code, _ := call(t, tools, "POST", "/internal/tools/log_step", token, body, nil); code != http.StatusBadRequest {
			t.Errorf("log_step %s: status %d", body, code)
		}
	}
}

// Параллельные шаги одного запуска не теряются, расход учитывается полностью.
func TestLogStepConcurrent(t *testing.T) {
	f := newFixture(t)
	tools := f.srv.ToolsHandler()
	token := f.srv.runToken(f.run)

	const n = 20
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := range n {
		wg.Go(func() {
			codes[i], _ = call(t, tools, "POST", "/internal/tools/log_step", token,
				`{"kind": "llm", "title": "шаг", "model": "m", "tokens_in": 10, "tokens_out": 5, "cost_rub": 0.25}`, nil)
		})
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusNoContent {
			t.Errorf("step %d: status %d", i, c)
		}
	}
	var steps, usage int
	var cost float64
	err := f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM agent_steps WHERE run_id = $1),
		(SELECT count(*) FROM llm_usage WHERE run_id = $1), (SELECT sum(cost_rub)::float8 FROM llm_usage WHERE run_id = $1)`,
		f.run).Scan(&steps, &usage, &cost)
	if err != nil || steps != n || usage != n || cost != n*0.25 {
		t.Errorf("steps=%d usage=%d cost=%v err=%v", steps, usage, cost, err)
	}
}

func TestMetricsNullBankView(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `
		INSERT INTO stories (title) VALUES ('сюжет');
		INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version)
		SELECT 'C1', 'cfo', s.id, p.hash, p.payload::jsonb, 'm', 'v1'
		FROM (SELECT id FROM stories LIMIT 1) s, (VALUES
			('a', '{"bank_view": null, "confidence": 0.5}'),
			('b', '{"bank_view": [], "confidence": 0.5}'),
			('c', '{"confidence": 0.5}'),
			('d', '{"bank_view": [{"text": "x", "kind": "alfa_analytics", "sources": ["chunk:1"]}], "confidence": 0.5}')
		) AS p (hash, payload);`)
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, body := call(t, f.srv.Handler(), "GET", "/api/metrics", "", "", cookie)
	if code != http.StatusOK {
		t.Fatalf("metrics: status %d, body %s", code, body)
	}
	var m struct {
		Insights struct {
			Total           int `json:"total"`
			WithoutBankView int `json:"without_bank_view"`
		} `json:"insights"`
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil || m.Insights.Total != 4 || m.Insights.WithoutBankView != 3 {
		t.Errorf("metrics insights = %+v, err %v", m.Insights, err)
	}
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// c1_cfo — с паролем; c1_nopass — без хэша (profiler ещё не задал пароль), войти нельзя.
	_, err = f.pool.Exec(t.Context(), `UPDATE users SET password_hash = $1 WHERE login = 'c1_cfo'`, string(hash))
	if err == nil {
		_, err = f.pool.Exec(t.Context(), `INSERT INTO users (login, display_name, role, company_id) VALUES ('c1_nopass', 'Казначей', 'treasurer', 'C1')`)
	}
	if err != nil {
		t.Fatal(err)
	}
	h := f.srv.Handler()
	login := func(body string) (int, string, []*http.Cookie) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), "POST", "/api/session", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String(), rec.Result().Cookies()
	}

	code, body, cookies := login(`{"login": "c1_cfo", "password": "secret"}`)
	var u User
	if code != http.StatusOK || json.Unmarshal([]byte(body), &u) != nil || u.Login != "c1_cfo" || len(cookies) != 1 {
		t.Fatalf("correct password: status %d, body %s", code, body)
	}
	if code, _ := call(t, h, "GET", "/api/me", "", "", cookies[0]); code != http.StatusOK {
		t.Errorf("session after login: status %d", code)
	}

	for name, body := range map[string]string{
		"wrong password":   `{"login": "c1_cfo", "password": "Secret"}`,
		"missing password": `{"login": "c1_cfo"}`,
		"unknown login":    `{"login": "nobody", "password": "secret"}`,
		"no hash":          `{"login": "c1_nopass", "password": ""}`,
	} {
		code, resp, cookies := login(body)
		var e map[string]string
		if code != http.StatusUnauthorized || json.Unmarshal([]byte(resp), &e) != nil || e["error"] != "Неверный логин или пароль" || len(cookies) != 0 {
			t.Errorf("%s: status %d, body %s, cookies %d", name, code, resp, len(cookies))
		}
	}
	if code, _, _ := login(`not json`); code != http.StatusBadRequest {
		t.Errorf("bad body: status %d", code)
	}
}

// Корпус аналитики отдаётся ML целиком; версия меняется только вместе с содержимым. Поиск ML журналирует шагом search.
func TestAnalyticsCorpus(t *testing.T) {
	f := newFixture(t)
	tools := f.srv.ToolsHandler()
	token := f.srv.runToken(f.run)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `
		INSERT INTO analytics_docs (id, title, published_on, topic, factors, file_name, pages)
			VALUES ('keyrate', 'Ставка', '2026-09-11', 'key_rate', '{key_rate}', 'k.pdf', 3);
		INSERT INTO analytics_chunks (doc_id, page, kind, origin, content) VALUES ('keyrate', 1, 'text', 'ocr', 'ставка 14%')`)
	if err != nil {
		t.Fatal(err)
	}
	get := func() mlapi.ToolCorpus {
		t.Helper()
		code, body := call(t, tools, "GET", "/internal/tools/analytics_corpus", token, "", nil)
		var c mlapi.ToolCorpus
		if code != http.StatusOK || json.Unmarshal([]byte(body), &c) != nil {
			t.Fatalf("analytics_corpus: status %d, body %s", code, body)
		}
		return c
	}
	first := get()
	if len(first.Chunks) != 1 || first.Version == "" || !strings.HasPrefix(first.Chunks[0].Ref, "chunk:") ||
		first.Chunks[0].DocTitle != "Ставка" || !slices.Equal(first.Chunks[0].DocFactors, []string{"key_rate"}) {
		t.Fatalf("corpus = %+v", first)
	}
	if again := get(); again.Version != first.Version {
		t.Errorf("version changed without changes: %s → %s", first.Version, again.Version)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE analytics_docs SET stale = true`); err != nil {
		t.Fatal(err)
	}
	if changed := get(); changed.Version == first.Version {
		t.Error("version did not change after the document became stale")
	}

	code, _ := call(t, tools, "POST", "/internal/tools/log_step", token, `{"kind": "search", "title": "Поиск в аналитике"}`, nil)
	if code != http.StatusNoContent {
		t.Errorf("log_step search: status %d", code)
	}
}
