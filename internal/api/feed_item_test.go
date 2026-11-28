package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestFeedWeekUsesPublicationBeforeRanking(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE SELECT g,'story '||g FROM generate_series(1,5) g;
 INSERT INTO news(id,source_id,url,title,story_id,published_at) OVERRIDING SYSTEM VALUE
 SELECT g,'rbc','https://example.test/news/'||g,'news '||g,g,
 CASE g WHEN 1 THEN now()-interval '30 days' WHEN 2 THEN now()-interval '169 hours'
 WHEN 3 THEN now()+interval '1 hour' WHEN 4 THEN NULL ELSE now()-interval '167 hours' END
 FROM generate_series(1,5) g;
 INSERT INTO news_enrichment(news_id) SELECT id FROM news;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 SELECT 'C1','cfo',id,id,(6-id)/6.0,'{}' FROM news;`)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int64{
		"/api/feed?limit=1":            5,
		"/api/feed?period=all&limit=1": 1,
		"/api/feed?story_id=2":         2,
	} {
		code, raw := call(t, f.srv.Handler(), "GET", path, "", "", sessionFor(f, "c1_cfo"))
		var items []feedItem
		if code != 200 || json.Unmarshal([]byte(raw), &items) != nil || len(items) != 1 || items[0].NewsID != want {
			t.Errorf("%s: want news %d, got %d %s", path, want, code, raw)
		}
	}
}

func TestFeedItemResolvesBeyondPageAndKeepsCompanyRoleBoundary(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE SELECT g,'story '||g FROM generate_series(1,103) g;
 INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE
 SELECT g,'rbc','https://example.test/item/'||g,'news '||g,g,'matched',now()-interval '1 hour' FROM generate_series(1,103) g;
 INSERT INTO news_enrichment(news_id,factors) SELECT g,'{finance}' FROM generate_series(1,103) g;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 SELECT 'C1','cfo',g,g,(200-g)::real/200,'{}' FROM generate_series(1,101) g;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
 ('C2','cfo',102,102,0.9,'{}'),('C1','ceo',103,103,0.9,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw := call(t, f.srv.Handler(), "GET", "/api/feed?limit=100", "", "", cookie)
	var page []feedItem
	if code != 200 || json.Unmarshal([]byte(raw), &page) != nil || len(page) != 100 {
		t.Fatalf("page %d %s", code, raw)
	}
	for _, it := range page {
		if it.StoryID == 101 {
			t.Fatal("target unexpectedly in initial page")
		}
	}
	code, raw = call(t, f.srv.Handler(), "GET", "/api/feed?story_id=101&limit=1", "", "", cookie)
	var found []feedItem
	if code != 200 || json.Unmarshal([]byte(raw), &found) != nil || len(found) != 1 || found[0].StoryID != 101 || found[0].Title != "news 101" {
		t.Fatalf("target %d %s", code, raw)
	}
	for _, path := range []string{"/api/feed?story_id=102&company_id=C2", "/api/feed?story_id=103&role=ceo", "/api/feed?story_id=9999"} {
		code, raw = call(t, f.srv.Handler(), "GET", path, "", "", cookie)
		if code != 200 || json.Unmarshal([]byte(raw), &found) != nil || len(found) != 0 {
			t.Fatalf("scope leak %s: %d %s", path, code, raw)
		}
	}
	for _, bad := range []string{"-1", "0", "word"} {
		code, raw = call(t, f.srv.Handler(), "GET", "/api/feed?story_id="+bad, "", "", cookie)
		if code != 400 {
			t.Fatalf("invalid id %s: %d %s", bad, code, raw)
		}
	}
}
