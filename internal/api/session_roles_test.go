package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"alf/internal/demo"
	"alf/internal/mlapi"
	"alf/internal/taxonomy"
)

func sessionRequest(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie) (int, string, *http.Cookie) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var next *http.Cookie
	if cookies := w.Result().Cookies(); len(cookies) > 0 {
		next = cookies[0]
	}
	return w.Code, w.Body.String(), next
}

func companyRoleFixture(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range demo.Companies {
		_, err := f.pool.Exec(t.Context(), `INSERT INTO companies(id,okved_name,region) VALUES($1,$2,'Регион');
`, c.ID, c.Title)
		if err == nil {
			_, err = f.pool.Exec(t.Context(), `INSERT INTO users(login,display_name,company_id,role,password_hash) VALUES($1,'Представитель компании',$2,$3,$4)`, c.Login, c.ID, c.Roles[0], string(hash))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestCompanyRoleSessionFlow(t *testing.T) {
	f := companyRoleFixture(t)
	h := f.srv.Handler()
	code, raw := call(t, h, "GET", "/api/companies", "", "", nil)
	var companies []companyChoice
	if code != 200 || json.Unmarshal([]byte(raw), &companies) != nil || len(companies) != 5 {
		t.Fatalf("catalog=%d %s", code, raw)
	}
	for i, c := range demo.Companies {
		if companies[i].ID != c.ID || companies[i].Login != c.Login || companies[i].Title != c.Title {
			t.Fatalf("company %d: %+v", i, companies[i])
		}
	}
	for _, c := range demo.Companies {
		t.Run(c.Login, func(t *testing.T) {
			code, raw, loginCookie := sessionRequest(t, h, "POST", "/api/session", fmt.Sprintf(`{"login":%q,"password":"secret"}`, c.Login), nil)
			var original User
			if code != 200 || json.Unmarshal([]byte(raw), &original) != nil || original.RoleSelected || loginCookie == nil {
				t.Fatalf("login=%d %s", code, raw)
			}
			if code, _ := call(t, h, "GET", "/api/feed", "", "", loginCookie); code != http.StatusConflict {
				t.Fatalf("feed before selection=%d", code)
			}
			code, raw = call(t, h, "GET", "/api/session/roles", "", "", loginCookie)
			var choices struct {
				Roles    []roleChoice `json:"roles"`
				Selected string       `json:"selected"`
			}
			if code != 200 || json.Unmarshal([]byte(raw), &choices) != nil || len(choices.Roles) != 4 || choices.Selected != "" {
				t.Fatalf("roles=%d %s", code, raw)
			}
			var ids []string
			for _, role := range choices.Roles {
				if role.Title == "" || role.Description == "" {
					t.Fatalf("incomplete role %+v", role)
				}
				ids = append(ids, role.ID)
			}
			if !slices.Equal(ids, c.Roles) {
				t.Fatalf("roles=%v want=%v", ids, c.Roles)
			}
			for _, role := range c.Roles {
				code, raw, selectedCookie := sessionRequest(t, h, "POST", "/api/session/role", fmt.Sprintf(`{"role":%q}`, role), loginCookie)
				var selected User
				if code != 200 || json.Unmarshal([]byte(raw), &selected) != nil || !selected.RoleSelected || selected.Role != role || selectedCookie == nil {
					t.Fatalf("select %s=%d %s", role, code, raw)
				}
				if selected.ID != original.ID || selected.Login != original.Login || selected.CompanyID != original.CompanyID || selected.DisplayName != original.DisplayName {
					t.Fatalf("selection changed identity: original=%+v selected=%+v", original, selected)
				}
				code, raw = call(t, h, "GET", "/api/me", "", "", selectedCookie)
				if code != 200 || json.Unmarshal([]byte(raw), &selected) != nil || selected.Role != role || !selected.RoleSelected {
					t.Fatalf("reload=%d %s", code, raw)
				}
				code, raw = call(t, h, "GET", "/api/session/roles", "", "", selectedCookie)
				if code != 200 || json.Unmarshal([]byte(raw), &choices) != nil || choices.Selected != role {
					t.Fatalf("selected role=%d %s", code, raw)
				}
				// A different tab/device's old session retains its own unselected context.
				code, raw = call(t, h, "GET", "/api/me", "", "", loginCookie)
				if code != 200 || json.Unmarshal([]byte(raw), &selected) != nil || selected.RoleSelected {
					t.Fatalf("other session was changed=%d %s", code, raw)
				}
			}
			var storedRole, storedCompany string
			var count int
			if err := f.pool.QueryRow(t.Context(), `SELECT role,company_id,(SELECT count(*) FROM users WHERE login=$1) FROM users WHERE id=$2`, c.Login, original.ID).Scan(&storedRole, &storedCompany, &count); err != nil || storedRole != original.Role || storedCompany != c.ID || count != 1 {
				t.Fatalf("stored identity changed: role=%s company=%s count=%d err=%v", storedRole, storedCompany, count, err)
			}
		})
	}
}

func TestSelectedRoleScopesFeedCacheAndTools(t *testing.T) {
	f := companyRoleFixture(t)
	ctx := t.Context()
	h := f.srv.Handler()
	_, err := f.pool.Exec(ctx, `INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES('U_9250','{"company_id":"U_9250"}','Строительство','infra-hash')`)
	if err != nil {
		t.Fatal(err)
	}
	publication := addResearchPublication(t, f, "rbc", "Изменились условия поставки строительных материалов")
	_, err = f.pool.Exec(ctx, `WITH enriched AS (INSERT INTO news_enrichment(news_id,event_type,model) VALUES($1,'other','test') RETURNING news_id)
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
		SELECT 'U_9250',r.role,$2,news_id,r.score,'{}' FROM enriched CROSS JOIN (VALUES ('ceo',0.5),('procurement_head',0.8)) r(role,score)`, publication.news, publication.story)
	if err != nil {
		t.Fatal(err)
	}
	var ceoInsight int64
	err = f.pool.QueryRow(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version) VALUES('U_9250','ceo',$1,'infra-hash',jsonb_build_object('risks',jsonb_build_array(jsonb_build_object(
        'kind','model','text','Рост стоимости материалов может увеличить расходы на строительство.',
        'sources',jsonb_build_array($2::text,'feature:profile')))),'test','v1') RETURNING id`, publication.story, fmt.Sprintf("news:%d", publication.news)).Scan(&ceoInsight)
	if err != nil {
		t.Fatal(err)
	}
	_, _, loginCookie := sessionRequest(t, h, "POST", "/api/session", `{"login":"infra","password":"secret"}`, nil)
	_, _, ceoCookie := sessionRequest(t, h, "POST", "/api/session/role", `{"role":"ceo"}`, loginCookie)
	_, _, selectedCookie := sessionRequest(t, h, "POST", "/api/session/role", `{"role":"procurement_head"}`, ceoCookie)
	checkFeed := func(cookie *http.Cookie, score float64, hasInsight bool) {
		t.Helper()
		code, raw := call(t, h, "GET", "/api/feed", "", "", cookie)
		var feed []feedItem
		if code != 200 || json.Unmarshal([]byte(raw), &feed) != nil || len(feed) != 1 || (feed[0].InsightID != nil) != hasInsight || feed[0].Score < score-0.001 || feed[0].Score > score+0.001 {
			t.Fatalf("feed=%d %s", code, raw)
		}
	}
	checkFeed(ceoCookie, 0.5, true)
	checkFeed(selectedCookie, 0.8, false)
	for _, methodPath := range []struct{ method, path, body string }{
		{"GET", fmt.Sprintf("/api/insights/%d", ceoInsight), ""},
		{"POST", fmt.Sprintf("/api/insights/%d/chat", ceoInsight), `{"question":"Вопрос"}`},
		{"POST", fmt.Sprintf("/api/insights/%d/feedback", ceoInsight), `{"rating":1}`},
	} {
		if code, raw := call(t, h, methodPath.method, methodPath.path, "", methodPath.body, selectedCookie); code != 404 {
			t.Fatalf("other-role insight=%d %s", code, raw)
		}
	}
	var calls atomic.Int32
	var startedRun atomic.Int64
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req mlapi.InsightRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad", 400)
			return
		}
		startedRun.Store(req.RunID)
		if req.UserRole != "procurement_head" || req.CompanyID != "U_9250" {
			t.Errorf("ML context=%+v", req)
		}
		r.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		rn, err := f.srv.toolRun(r)
		if err != nil || rn.Role != req.UserRole || rn.CompanyID != req.CompanyID {
			t.Errorf("tool context=%+v err=%v", rn, err)
		}
		raw, _ := json.Marshal(mlapi.Insight{Headline: "Условия закупки", Model: "test", PromptVersion: "v1",
			Risks:        []mlapi.Claim{{Kind: mlapi.KindModel, Text: "Новые условия поставки могут увеличить расходы на закупку.", Sources: []string{fmt.Sprintf("news:%d", req.NewsID), "feature:profile"}}},
			WhatHappened: []mlapi.Claim{{Text: "Условия поставки изменились", Kind: mlapi.KindFact, Sources: []string{fmt.Sprintf("news:%d", publication.news)}}}})
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: insight\ndata: %s\n\n", raw)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	path := fmt.Sprintf("/api/stories/%d/insight", publication.story)
	for _, wantCached := range []bool{false, true} {
		code, raw := call(t, h, "POST", path, "", "", selectedCookie)
		if code != 200 || !strings.Contains(raw, fmt.Sprintf(`"cached":%t`, wantCached)) {
			t.Fatalf("generate=%d %s", code, raw)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("ML calls=%d", calls.Load())
	}
	checkFeed(selectedCookie, 0.8, true)
	// A subsequent selection leaves the already-accepted run in its original context.
	_, _, nextCookie := sessionRequest(t, h, "POST", "/api/session/role", `{"role":"cfo"}`, selectedCookie)
	if code, raw := call(t, h, "GET", "/api/feed", "", "", nextCookie); code != 200 || strings.TrimSpace(raw) != "[]" {
		t.Fatalf("unprepared role fallback=%d %s", code, raw)
	}
	request := httptest.NewRequestWithContext(ctx, "GET", "/internal/tools/relevance", nil)
	request.Header.Set("Authorization", "Bearer "+f.srv.runToken(startedRun.Load()))
	rn, err := f.srv.toolRun(request)
	if err != nil || rn.Role != "procurement_head" {
		t.Fatalf("run context changed=%+v %v", rn, err)
	}
	var login, storedRole string
	err = f.pool.QueryRow(ctx, `SELECT u.login,u.role FROM agent_runs ar JOIN users u ON u.id=ar.user_id WHERE ar.id=$1`, startedRun.Load()).Scan(&login, &storedRole)
	if err != nil || login != "infra" || storedRole != "ceo" {
		t.Fatalf("run identity=%s role=%s err=%v", login, storedRole, err)
	}
}

func TestRoleSessionAuthorizationAndLegacy(t *testing.T) {
	f := companyRoleFixture(t)
	h := f.srv.Handler()
	for _, path := range []string{"/api/session/roles", "/api/session/role"} {
		method := "GET"
		if strings.HasSuffix(path, "/role") {
			method = "POST"
		}
		if code, _ := call(t, h, method, path, "", `{"role":"ceo"}`, nil); code != 401 {
			t.Fatalf("anonymous %s=%d", path, code)
		}
	}
	_, _, cookie := sessionRequest(t, h, "POST", "/api/session", `{"login":"infra","password":"secret"}`, nil)
	for _, body := range []string{`{"role":"owner"}`, `{"role":"other"}`, `{"role":"ceo","company_id":"U_26030"}`, `{"role":"ceo","user_id":9}`, `{}`} {
		code, raw, next := sessionRequest(t, h, "POST", "/api/session/role", body, cookie)
		if code != 400 || next != nil {
			t.Fatalf("invalid %s=%d %s", body, code, raw)
		}
	}
	for _, state := range []sessionState{
		{Login: "infra", CompanyID: "U_26030", Role: "cfo", Selected: true},
		{Login: "infra", CompanyID: "U_9250", Role: "owner", Selected: true},
	} {
		raw, _ := json.Marshal(state)
		value := "v1:" + base64.RawURLEncoding.EncodeToString(raw)
		bad := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, value)}
		if code, raw := call(t, h, "GET", "/api/me", "", "", bad); code != 401 {
			t.Fatalf("invalid signed context=%d %s", code, raw)
		}
	}
	legacy := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw := call(t, h, "GET", "/api/me", "", "", legacy)
	var u User
	if code != 200 || json.Unmarshal([]byte(raw), &u) != nil || !u.RoleSelected || u.Role != "cfo" {
		t.Fatalf("legacy=%d %s", code, raw)
	}
}

func TestMainCompanyRoleArraysAcceptEquivalentAliases(t *testing.T) {
	f := companyRoleFixture(t)
	h := f.srv.Handler()
	for _, c := range demo.Companies {
		canonical := make([]string, len(c.Roles))
		for i, role := range c.Roles {
			canonical[i] = taxonomy.CanonicalRole(role)
		}
		login := c.Login
		if login == "parts" {
			login = "autoparts"
		} else if login == "logistics" {
			login = "freight"
		}
		if _, err := f.pool.Exec(t.Context(), `UPDATE users SET login=$1,role=$2,roles=$3 WHERE login=$4`, login, canonical[0], canonical, c.Login); err != nil {
			t.Fatal(err)
		}
		code, raw, cookie := sessionRequest(t, h, "POST", "/api/session", fmt.Sprintf(`{"login":%q,"password":"secret"}`, login), nil)
		if code != 200 {
			t.Fatalf("main login %s: %d %s", login, code, raw)
		}
		for _, role := range c.Roles {
			code, raw, _ := sessionRequest(t, h, "POST", "/api/session/role", fmt.Sprintf(`{"role":%q}`, role), cookie)
			if code != 200 {
				t.Fatalf("main login %s role %s: %d %s", login, role, code, raw)
			}
		}
		var stored []string
		if err := f.pool.QueryRow(t.Context(), `SELECT roles FROM users WHERE login=$1`, login).Scan(&stored); err != nil || !slices.Equal(stored, canonical) {
			t.Fatalf("main role array rewritten: %v err=%v", stored, err)
		}
	}
}
