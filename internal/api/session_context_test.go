package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestSessionContextHeadersRejectCrossTabDriftBeforeEffects(t *testing.T) {
	f, originalCookie := multiCompanyFixture(t)
	h := f.srv.Handler()
	code, raw, currentCookie := sessionRequest(t, h, "POST", "/api/session/company", `{"company_id":"C2"}`, originalCookie)
	var current User
	if code != 200 || currentCookie == nil || json.Unmarshal([]byte(raw), &current) != nil {
		t.Fatalf("switch=%d %s", code, raw)
	}
	code, raw, currentCookie = sessionRequest(t, h, "POST", "/api/session/role", `{"role":"ceo"}`, currentCookie)
	if code != 200 || currentCookie == nil || json.Unmarshal([]byte(raw), &current) != nil {
		t.Fatalf("select role=%d %s", code, raw)
	}
	_, err := f.pool.Exec(t.Context(), `
	 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(1,'Событие C2');
	 INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE VALUES(1,'rbc','https://example.test/context','Новость C2',1,'matched',now()-interval '1 hour');
	 INSERT INTO news_enrichment(news_id,relevant,factors,event_type,model) VALUES(1,true,'{finance}','markets','test');
	 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C2','ceo',1,1,0.8,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		r.AddCookie(currentCookie)
		for key, value := range headers {
			r.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for name, headers := range map[string]map[string]string{
		"company drift":  {"X-Alfa-Company": "C1"},
		"role drift":     {"X-Alfa-Role": "cfo"},
		"identity drift": {"X-Alfa-User": strconv.FormatInt(current.ID+1, 10)},
	} {
		t.Run(name, func(t *testing.T) {
			for _, endpoint := range []struct{ method, path, body string }{
				{"GET", "/api/feed", ""},
				{"GET", "/api/session/feed", ""},
				{"POST", "/api/conversations", `{"story_id":1,"client_id":"context-guard"}`},
				{"POST", "/api/stories/1/insight", ""},
				{"POST", "/api/session/company", `{"company_id":"C1"}`},
				{"POST", "/api/session/role", `{"role":"ceo"}`},
			} {
				w := request(endpoint.method, endpoint.path, endpoint.body, headers)
				var response struct {
					Code  string `json:"code"`
					Error string `json:"error"`
				}
				if w.Code != 409 || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Code != "session_context_changed" || response.Error == "" || len(w.Result().Cookies()) != 0 {
					t.Errorf("%s %s=%d %s", endpoint.method, endpoint.path, w.Code, w.Body.String())
				}
			}
		})
	}
	var conversations, runs int
	if err := f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM conversations),(SELECT count(*) FROM agent_runs WHERE user_id=$1)`, current.ID).Scan(&conversations, &runs); err != nil {
		t.Fatal(err)
	}
	if conversations != 0 || runs != 0 {
		t.Fatalf("stale requests caused side effects conversations=%d runs=%d", conversations, runs)
	}
	correct := map[string]string{"X-Alfa-Company": "C2", "X-Alfa-Role": "ceo", "X-Alfa-User": strconv.FormatInt(current.ID, 10)}
	if w := request("GET", "/api/profile", "", correct); w.Code != 200 || !strings.Contains(w.Body.String(), `"company_id":"C2"`) {
		t.Fatalf("matching headers=%d %s", w.Code, w.Body.String())
	}
	if w := request("POST", "/api/conversations", `{"story_id":1,"client_id":"matching-context"}`, correct); w.Code != 200 {
		t.Fatalf("matching mutation=%d %s", w.Code, w.Body.String())
	}
	// Recovery/auth endpoints intentionally ignore old headers.
	stale := map[string]string{"X-Alfa-Company": "C1", "X-Alfa-Role": "cfo", "X-Alfa-User": fmt.Sprint(current.ID + 1)}
	w := request("GET", "/api/me", "", stale)
	var recovered User
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &recovered) != nil || recovered.ID != current.ID || recovered.CompanyID != "C2" || recovered.Role != "ceo" {
		t.Fatalf("recovery=%d %s", w.Code, w.Body.String())
	}
	if w := request("POST", "/api/session", `{"login":"unknown","password":"wrong"}`, stale); w.Code != 401 {
		t.Fatalf("login guard exception=%d %s", w.Code, w.Body.String())
	}
	if w := request("DELETE", "/api/session", "", stale); w.Code != 204 {
		t.Fatalf("logout guard exception=%d %s", w.Code, w.Body.String())
	}
	// Existing clients without context headers keep working.
	if w := request("GET", "/api/profile", "", nil); w.Code != 200 {
		t.Fatalf("legacy client=%d %s", w.Code, w.Body.String())
	}
}

func TestSessionContextHeaderCannotBeEmptyOrRepeated(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/feed", nil)
	u := User{ID: 7, CompanyID: "C1", Role: "cfo"}
	if !matchesSessionContext(r, u) {
		t.Fatal("absent headers must remain compatible")
	}
	r.Header.Set("X-Alfa-Company", "")
	if matchesSessionContext(r, u) {
		t.Fatal("explicit empty header matched company")
	}
	r.Header.Set("X-Alfa-Company", "C1")
	r.Header.Add("X-Alfa-Company", "C2")
	if matchesSessionContext(r, u) {
		t.Fatal("ambiguous headers matched company")
	}
}

func multiCompanyFixture(t *testing.T) (fixture, *http.Cookie) {
	t.Helper()
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO users(login,display_name,role,company_id) VALUES('bank-user','Человек','cfo','C1');
 INSERT INTO user_companies(user_id,company_id,roles) SELECT id,'C2',ARRAY['ceo'] FROM users WHERE login='bank-user';`)
	if err != nil {
		t.Fatal(err)
	}
	u, err := f.srv.userByLogin(t.Context(), "bank-user", "")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	f.srv.setSession(w, u)
	return f, w.Result().Cookies()[0]
}
