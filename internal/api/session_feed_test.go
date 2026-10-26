package api

import (
	"encoding/json"
	"testing"
)

func TestSessionFeedUsesOnlyAuthorizedCompanyRoleSlices(t *testing.T) {
	f, cookie := multiCompanyFixture(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO companies(id,okved_name) VALUES('C3','Недоступная компания');
 INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES('C3','{}','Чужой профиль','h3');
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(1,'C1 событие'),(2,'C2 событие'),(3,'Чужое событие');
 INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE
 VALUES(1,'rbc','https://example.org/one','C1 событие',1,'matched',now()),(2,'rbc','https://example.org/two','C2 событие',2,'matched',now()),(3,'rbc','https://example.org/three','Чужое событие',3,'matched',now());
 INSERT INTO news_enrichment(news_id) VALUES(1),(2),(3);
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
 ('C1','cfo',1,1,0.8,'{}'),('C2','ceo',2,2,0.7,'{}'),('C3','cfo',3,3,0.9,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	type slice struct {
		ID   string     `json:"id"`
		Role string     `json:"role"`
		Feed []feedItem `json:"feed"`
	}
	var result struct {
		Companies []slice `json:"companies"`
	}
	code, raw, newCookie := sessionRequest(t, f.srv.Handler(), "GET", "/api/session/feed?limit=10", "", cookie)
	if code != 200 || newCookie != nil || json.Unmarshal([]byte(raw), &result) != nil {
		t.Fatalf("portfolio=%d %s", code, raw)
	}
	if len(result.Companies) != 2 {
		t.Fatalf("unauthorized or missing company: %s", raw)
	}
	expected := map[string]string{"C1": "cfo", "C2": "ceo"}
	for _, company := range result.Companies {
		if expected[company.ID] != company.Role || len(company.Feed) != 1 || company.Feed[0].Title == "Чужое событие" {
			t.Fatalf("wrong company/role slice: %s", raw)
		}
	}
	code, raw = call(t, f.srv.Handler(), "GET", "/api/me", "", "", cookie)
	var user User
	if code != 200 || json.Unmarshal([]byte(raw), &user) != nil || user.CompanyID != "C1" || user.Role != "cfo" {
		t.Fatalf("portfolio changed session: %d %s", code, raw)
	}
	var runs int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs WHERE user_id=$1`, user.ID).Scan(&runs); err != nil || runs != 0 {
		t.Fatalf("portfolio started ML: runs=%d err=%v", runs, err)
	}
	if _, err := f.pool.Exec(t.Context(), `DELETE FROM user_companies WHERE user_id=$1 AND company_id='C2'`, user.ID); err != nil {
		t.Fatal(err)
	}
	code, raw = call(t, f.srv.Handler(), "GET", "/api/session/feed", "", "", cookie)
	if code != 200 || json.Unmarshal([]byte(raw), &result) != nil || len(result.Companies) != 1 || result.Companies[0].ID != "C1" {
		t.Fatalf("revoked access survived: %d %s", code, raw)
	}
}
