package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// The role accent changes reading order only, after the company/role ML gate. The stored score is
// still returned unchanged, and lower-priority company context remains in the same result set.
func TestFeedRoleAccentPreservesScoreAndContextIsolation(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE SELECT g, 'сюжет '||g FROM generate_series(1,18) g;
		INSERT INTO news (id, source_id, url, title, story_id, status, published_at) OVERRIDING SYSTEM VALUE
		SELECT g, CASE WHEN g=9 THEN 'demo' ELSE 'rbc' END, 'https://example.test/'||g, 'новость '||g, g, 'matched',
		CASE WHEN g=10 THEN now()+interval '1 hour' WHEN g=14 THEN now()-interval '1 hour'
			WHEN g IN (15,16) THEN now()-interval '4 hours' WHEN g=8 THEN now()-interval '3 hours'
			ELSE now()-interval '2 hours' END FROM generate_series(1,18) g;
		INSERT INTO news_enrichment (news_id, relevant, factors, event_type, model) VALUES
		(1,true,'{finance}','markets','deepseek/test'),
		(2,true,'{labor_market}','other','deepseek/test'),
		(3,true,'{logistics}','other','deepseek/test'),
		(4,true,'{trade_sanctions}','other','deepseek/test'),
		(5,true,'{fx}','other','deepseek/test'),
		(6,true,'{consumer_demand}','other','deepseek/test'),
		(7,true,'{metals}','commodity_prices','deepseek/test'),
		(8,true,'{finance}','labor','deepseek/test'),
		(9,true,'{labor_market}','labor','rules-stub'),
		(10,true,'{labor_market}','labor','deepseek/test'),
		(11,true,'{labor_market}','labor','deepseek/test'),
		(12,true,'{labor_market}','labor','deepseek/test'),
		(13,true,'{finance,labor_market}','markets','deepseek/test'),
		(14,true,'{finance}','markets','deepseek/test'),
		(15,true,'{finance}','markets','deepseek/test'),
		(16,true,'{finance}','trade','deepseek/test'),
		(17,true,'{finance}','tariffs','deepseek/test'),
		(18,true,'{finance}','demand','deepseek/test');
		INSERT INTO feed_items (company_id,user_role,story_id,news_id,score,score_breakdown)
		SELECT 'C1',role,g,g, CASE WHEN g IN (9,10) THEN 0.99 WHEN g IN (1,14,15) THEN 0.8
			WHEN g=13 THEN 0.75 WHEN g=2 THEN 0.22 WHEN g=3 THEN 0.23 WHEN g IN (4,8) THEN 0.24
			WHEN g=5 THEN 0.25 WHEN g IN (6,16) THEN 0.26 WHEN g=7 THEN 0.27 WHEN g=17 THEN 0.28 ELSE 0.29 END,'{}'
		FROM unnest(ARRAY['owner','ceo','cfo','chief_accountant','treasurer','commercial_director','procurement_head','logistics_head','foreign_trade_head','hr_director','commercial','procurement','foreign_trade','hr']) role,
		generate_series(1,18) g WHERE g NOT IN (11,12);
		INSERT INTO feed_items (company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
		('C2','hr_director',11,11,0.99,'{}'), ('C1','other',12,12,0.99,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	ordinary := []int64{14, 1, 15, 13, 18, 17, 7, 6, 16, 5, 4, 8, 3, 2}
	for _, tc := range []struct {
		role   string
		accent []int64
	}{
		{"owner", nil}, {"ceo", nil}, {"chief_accountant", nil},
		{"cfo", []int64{14, 1, 15, 13, 18, 17, 16, 5, 8}},
		{"treasurer", []int64{14, 1, 15, 13, 18, 17, 16, 5, 8}},
		{"hr_director", []int64{8, 2}},
		{"logistics_head", []int64{3}},
		{"foreign_trade_head", []int64{17, 16, 5, 4}},
		{"commercial_director", []int64{18, 6}},
		{"procurement_head", []int64{7, 4, 3}},
		{"hr", []int64{8, 2}}, {"foreign_trade", []int64{17, 16, 5, 4}},
		{"commercial", []int64{18, 6}}, {"procurement", []int64{7, 4, 3}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/feed?limit=100", nil)
			rec := httptest.NewRecorder()
			f.srv.feed(rec, req, User{CompanyID: "C1", Role: tc.role})
			code, raw := rec.Code, rec.Body.String()
			var items []feedItem
			if code != http.StatusOK || json.Unmarshal([]byte(raw), &items) != nil {
				t.Fatalf("feed=%d %s", code, raw)
			}
			want := slices.Clone(tc.accent)
			for _, id := range ordinary {
				if !slices.Contains(tc.accent, id) {
					want = append(want, id)
				}
			}
			var got []int64
			for _, item := range items {
				got = append(got, item.NewsID)
				if item.NewsID == 2 && (item.Score < 0.219 || item.Score > 0.221) {
					t.Errorf("reading accent changed the stored score: %v", item.Score)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("role %s: got %v, want %v; demo/future/other contexts must be absent", tc.role, got, want)
			}
		})
	}
}

func TestFeedRoleAliasesDoNotGrantSessionPermissions(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
		INSERT INTO stories (id,title) OVERRIDING SYSTEM VALUE SELECT g,'сюжет '||g FROM generate_series(1,3) g;
		INSERT INTO news (id,source_id,url,title,story_id,published_at) OVERRIDING SYSTEM VALUE
		SELECT g,'rbc','https://example.test/'||g,'новость '||g,g,now()-interval '1 hour' FROM generate_series(1,3) g;
		INSERT INTO news_enrichment (news_id,factors) SELECT g,'{labor_market}' FROM generate_series(1,3) g;
		INSERT INTO feed_items (company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
		('C1','cfo',1,1,0.5,'{}'), ('C1','hr',2,2,0.8,'{}'), ('C2','hr',3,3,0.99,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	old := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	if code, body := call(t, f.srv.Handler(), "PUT", "/api/session/role", "", `{"role":"hr"}`, old); code != http.StatusForbidden {
		t.Fatalf("alias granted a new permission: %d %s", code, body)
	}
	aliasCookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, sessionValue("c1_cfo", "hr"))}
	check := func(want int64) {
		t.Helper()
		code, body := call(t, f.srv.Handler(), "GET", "/api/feed", "", "", aliasCookie)
		var items []feedItem
		if code != http.StatusOK || json.Unmarshal([]byte(body), &items) != nil || len(items) != 1 || items[0].NewsID != want {
			t.Fatalf("session role/company isolation: %d %s; want news %d", code, body, want)
		}
	}
	check(1) // a disallowed role in a signed cookie still falls back to the user's allowed CFO context
	if _, err := f.pool.Exec(t.Context(), `UPDATE users SET roles='{cfo,hr}' WHERE login='c1_cfo'`); err != nil {
		t.Fatal(err)
	}
	check(2) // a previously allowed short-code cookie works; another company's HR story is still absent
}

func TestFeedAccountingAccentPrioritizesTaxWithoutChangingExecutiveOrder(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
		INSERT INTO stories (id,title) OVERRIDING SYSTEM VALUE SELECT g,'сюжет '||g FROM generate_series(1,5) g;
		INSERT INTO news (id,source_id,url,title,story_id,published_at) OVERRIDING SYSTEM VALUE
		SELECT g,'rbc','https://example.test/'||g,'новость '||g,g,now()-interval '1 hour' FROM generate_series(1,5) g;
		INSERT INTO news_enrichment (news_id,factors,event_type) VALUES
		(1,'{construction}','industry'), (2,'{tax_regulation}','other'),
		(3,'{construction}','tax'), (4,'{construction}','regulation'), (5,'{construction,tax_regulation}','industry');
		INSERT INTO feed_items (company_id,user_role,story_id,news_id,score,score_breakdown)
		SELECT 'C1',role,g,g,CASE g WHEN 1 THEN 0.8 WHEN 2 THEN 0.3 WHEN 3 THEN 0.31 WHEN 4 THEN 0.32 ELSE 0.7 END,'{}'
		FROM unnest(ARRAY['chief_accountant','ceo','owner','cfo']) role, generate_series(1,5) g;`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role string
		want []int64
	}{
		{"chief_accountant", []int64{4, 3, 2, 1, 5}},
		{"ceo", []int64{1, 5, 4, 3, 2}},
		{"owner", []int64{1, 5, 4, 3, 2}},
		{"cfo", []int64{3, 2, 1, 5, 4}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/feed?limit=100", nil)
			rec := httptest.NewRecorder()
			f.srv.feed(rec, req, User{CompanyID: "C1", Role: tc.role})
			var items []feedItem
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &items) != nil {
				t.Fatalf("feed=%d %s", rec.Code, rec.Body)
			}
			var got []int64
			for _, item := range items {
				got = append(got, item.NewsID)
				if item.NewsID == 2 && (item.Score < 0.299 || item.Score > 0.301) {
					t.Errorf("tax score changed: %v", item.Score)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("role=%s: got %v, want %v", tc.role, got, tc.want)
			}
		})
	}
}
