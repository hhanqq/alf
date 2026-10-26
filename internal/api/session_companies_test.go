package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Один пользователь, две компании: компания выбирается в сессии, роль после смены выбирается заново,
// история чатов и лента берутся из компании сессии, недоступная или отозванная компания не открывается.
func TestSessionCompanies(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `
		INSERT INTO companies (id, okved_name, region) VALUES ('C3', 'Чужая', 'Томск');
		INSERT INTO user_companies (user_id, company_id, roles, position)
			SELECT id, 'C2', '{ceo,cfo}', 1 FROM users WHERE login = 'c1_cfo';
		INSERT INTO conversations (user_id, company_id, user_role, title)
			SELECT id, 'C1', 'cfo', 'диалог C1' FROM users WHERE login = 'c1_cfo'
			UNION ALL SELECT id, 'C2', 'cfo', 'диалог C2' FROM users WHERE login = 'c1_cfo'`)
	if err != nil {
		t.Fatal(err)
	}
	h := f.srv.Handler()
	send := func(method, path, body string, cookie *http.Cookie) (int, string, *http.Cookie) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		next := cookie
		if c := rec.Result().Cookies(); len(c) == 1 {
			next = c[0]
		}
		return rec.Code, rec.Body.String(), next
	}
	user := func(body string) User {
		t.Helper()
		var u User
		if err := json.Unmarshal([]byte(body), &u); err != nil {
			t.Fatalf("user: %s", body)
		}
		return u
	}
	companies := func(cookie *http.Cookie) []sessionCompany {
		t.Helper()
		code, body, _ := send("GET", "/api/session/companies", "", cookie)
		var list []sessionCompany
		if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
			t.Fatalf("companies: %d %s", code, body)
		}
		return list
	}
	titles := func(cookie *http.Cookie) string {
		t.Helper()
		code, body, _ := send("GET", "/api/conversations", "", cookie)
		var list []conversationView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
			t.Fatalf("conversations: %d %s", code, body)
		}
		var out []string
		for _, c := range list {
			out = append(out, c.Title)
		}
		return strings.Join(out, ",")
	}

	home := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	if code, body, _ := send("GET", "/api/me", "", home); code != http.StatusOK || user(body).Companies != 2 {
		t.Fatalf("me: %d %s", code, body)
	}
	if list := companies(home); len(list) != 2 || list[0].ID != "C1" || !list[0].Selected || list[1].ID != "C2" || list[1].Selected {
		t.Fatalf("companies = %+v", list)
	}
	if got := titles(home); got != "диалог C1" {
		t.Errorf("C1 dialogs = %q", got)
	}

	code, body, inC2 := send("POST", "/api/session/company", `{"company_id": "C2"}`, home)
	if u := user(body); code != http.StatusOK || u.CompanyID != "C2" || u.RoleSelected || len(u.Roles) != 2 {
		t.Fatalf("switch to C2: %d %s", code, body)
	}
	if code, _, _ := send("GET", "/api/feed", "", inC2); code != http.StatusConflict {
		t.Errorf("feed before role selection: %d", code)
	}
	if code, body, _ := send("POST", "/api/session/role", `{"role": "treasurer"}`, inC2); code != http.StatusBadRequest {
		t.Errorf("role of another company: %d %s", code, body)
	}
	code, body, inC2 = send("POST", "/api/session/role", `{"role": "cfo"}`, inC2)
	if u := user(body); code != http.StatusOK || u.CompanyID != "C2" || !u.RoleSelected {
		t.Fatalf("select role in C2: %d %s", code, body)
	}
	if code, _, _ := send("GET", "/api/feed", "", inC2); code != http.StatusOK {
		t.Errorf("feed in C2: %d", code)
	}
	if got := titles(inC2); got != "диалог C2" {
		t.Errorf("C2 dialogs = %q", got)
	}
	if list := companies(inC2); !list[1].Selected || list[0].Selected {
		t.Errorf("selected after switch = %+v", list)
	}

	if code, _, _ := send("POST", "/api/session/company", `{"company_id": "C3"}`, inC2); code != http.StatusBadRequest {
		t.Errorf("unavailable company: %d", code)
	}
	code, body, back := send("POST", "/api/session/company", `{"company_id": "C1"}`, inC2)
	if u := user(body); code != http.StatusOK || u.CompanyID != "C1" || u.RoleSelected {
		t.Errorf("back to C1: %d %s", code, body)
	}
	if code, _, _ := send("GET", "/api/session/roles", "", back); code != http.StatusOK {
		t.Errorf("roles after switching back: %d", code)
	}

	// Отозванный доступ к компании закрывает и уже выданную сессию в ней.
	if _, err := f.pool.Exec(ctx, `DELETE FROM user_companies WHERE company_id = 'C2'`); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := send("GET", "/api/me", "", inC2); code != http.StatusUnauthorized {
		t.Errorf("revoked company session: %d", code)
	}
}
