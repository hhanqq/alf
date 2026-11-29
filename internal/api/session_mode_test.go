package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"alf/internal/mlapi"
	"alf/internal/websearch"
	"golang.org/x/crypto/bcrypt"
)

func modeRequest(t *testing.T, f fixture, method, path, body string, cookie *http.Cookie, headers map[string]string) (int, string, *http.Cookie) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(w, r)
	var next *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			next = c
		}
	}
	return w.Code, w.Body.String(), next
}

func realSavedPublication(t *testing.T, f fixture, title string, score float64, insight bool) (researchFixturePublication, int64) {
	t.Helper()
	p := addResearchPublication(t, f, "rbc", title)
	_, err := f.pool.Exec(t.Context(), `WITH enriched AS(INSERT INTO news_enrichment(news_id,model) VALUES($1,'test-real') RETURNING news_id)
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) SELECT 'C1','cfo',$2,news_id,$3,'{}' FROM enriched`, p.news, p.story, score)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if insight {
		raw, _ := json.Marshal(mlapi.Insight{Headline: "Сохранённый реальный разбор",
			Risks: []mlapi.Claim{{Text: "Расходы на закупки могут вырасти", Kind: mlapi.KindModel, Sources: []string{fmt.Sprintf("news:%d", p.news), "feature:profile"}}}, Model: "deepseek/test", PromptVersion: "test"})
		err = f.pool.QueryRow(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version) VALUES('C1','cfo',$1,'h1',$2,'deepseek/test','test') RETURNING id`, p.story, raw).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
	}
	return p, id
}

func TestSessionModeSavedReadsWithoutMLAndPreservesContext(t *testing.T) {
	f := newFixture(t)
	var calls atomic.Int32
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "unavailable", 503) }))
	defer unavailable.Close()
	f.srv.ml = mlapi.NewClient(unavailable.URL)
	p, id := realSavedPublication(t, f, "Сохранённая публикация", 0.1, true)
	parsed, _ := url.Parse(unavailable.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("test", netip.MustParseAddrPort(parsed.Host))
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET url=$2,content_scope='partial',content_reason='rss_description_only' WHERE id=$1`, p.news, unavailable.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	realSavedPublication(t, f, "Более высокий реальный score без разбора", 0.9, false)
	legacy := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw, cookie := modeRequest(t, f, "POST", "/api/session/mode", `{"mode":"saved"}`, legacy, nil)
	var u User
	if code != 200 || json.Unmarshal([]byte(raw), &u) != nil || u.Mode != modeSaved || u.SavedAt == nil || cookie == nil {
		t.Fatalf("saved %d %s", code, raw)
	}
	stored, err := f.srv.fulltextNews(t.Context(), p.news, actorForUser(u))
	if err != nil || stored.ContentScope != "partial" || stored.ContentReason != "rss_description_only" {
		t.Fatalf("saved content fetch changed source: %+v %v", stored, err)
	}
	headers := map[string]string{"X-Alfa-Mode": "saved", "X-Alfa-Saved-At": savedAtHeader(u)}
	for _, path := range []string{"/api/me", "/api/profile", "/api/feed", "/api/session/feed", fmt.Sprintf("/api/insights/%d", id), fmt.Sprintf("/api/stories/%d", p.story), "/api/market", "/api/conversations"} {
		code, raw, _ = modeRequest(t, f, "GET", path, "", cookie, headers)
		if code != 200 {
			t.Fatalf("saved GET %s: %d %s", path, code, raw)
		}
	}
	code, raw, _ = modeRequest(t, f, "GET", "/api/feed", "", cookie, headers)
	var feed []feedItem
	json.Unmarshal([]byte(raw), &feed)
	if len(feed) != 2 || feed[0].StoryID != p.story || feed[0].InsightID == nil {
		t.Fatalf("ready cache not first: %s", raw)
	}
	// A live session learns the next ML release. It must not change an already
	// opened saved snapshot, which cannot regenerate an older grounded report.
	f.srv.versions.insight = []string{"new-live-prompt"}
	code, raw, _ = modeRequest(t, f, "GET", "/api/feed", "", cookie, headers)
	var warmedFeed []feedItem
	if code != 200 || json.Unmarshal([]byte(raw), &warmedFeed) != nil || len(warmedFeed) != len(feed) ||
		warmedFeed[0].InsightID == nil || *warmedFeed[0].InsightID != id || warmedFeed[0].Signal == nil {
		t.Fatalf("live prompt version hid saved company signal: status %d %s", code, raw)
	}
	// News arriving after the signed cutoff cannot enter this saved reading session.
	late, _ := realSavedPublication(t, f, "Поздняя публикация", 1, false)
	code, raw, _ = modeRequest(t, f, "GET", "/api/feed", "", cookie, headers)
	json.Unmarshal([]byte(raw), &feed)
	for _, it := range feed {
		if it.StoryID == late.story {
			t.Fatalf("saved cutoff admitted late news: %s", raw)
		}
	}
	for _, path := range []string{"/api/home/prepare", fmt.Sprintf("/api/stories/%d/preview", p.story), fmt.Sprintf("/api/stories/%d/insight", p.story), fmt.Sprintf("/api/insights/%d/chat", id), "/api/news/research", "/api/collections/1/messages", "/api/conversations/1/messages", "/api/manual-events"} {
		code, raw, _ = modeRequest(t, f, "POST", path, "{}", cookie, headers)
		if code != 409 || !strings.Contains(raw, `"code":"mode_unavailable"`) {
			t.Fatalf("saved write %s: %d %s", path, code, raw)
		}
	}
	code, raw, next := modeRequest(t, f, "POST", "/api/session/role", `{"role":"cfo"}`, cookie, headers)
	var after User
	json.Unmarshal([]byte(raw), &after)
	if code != 200 || next == nil || after.CompanyID != u.CompanyID || after.Role != u.Role || savedAtHeader(after) != savedAtHeader(u) {
		t.Fatalf("role lost mode: %d %s", code, raw)
	}
	code, raw, _ = modeRequest(t, f, "GET", "/api/feed", "", cookie, map[string]string{"X-Alfa-Mode": "live"})
	if code != 409 || !strings.Contains(raw, "session_context_changed") {
		t.Fatalf("mode header accepted: %d %s", code, raw)
	}
	code, raw, _ = modeRequest(t, f, "GET", "/api/feed", "", cookie, map[string]string{"X-Alfa-Mode": "saved", "X-Alfa-Saved-At": u.SavedAt.Add(time.Second).Format(time.RFC3339Nano)})
	if code != 409 {
		t.Fatalf("cutoff mismatch %d %s", code, raw)
	}
	code, raw, next = modeRequest(t, f, "POST", "/api/session/mode", `{"mode":"live"}`, cookie, headers)
	after = User{}
	json.Unmarshal([]byte(raw), &after)
	if code != 200 || after.Mode != modeLive || after.SavedAt != nil || after.CompanyID != u.CompanyID || after.Role != u.Role {
		t.Fatalf("live switch %d %s", code, raw)
	}
	if calls.Load() != 0 {
		t.Fatalf("saved invoked unavailable ML: %d", calls.Load())
	}
}

func TestSessionModeLoginSignedAndLegacyCompatible(t *testing.T) {
	f := newFixture(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if _, err := f.pool.Exec(t.Context(), `UPDATE users SET password_hash=$1 WHERE login='c1_cfo'`, string(hash)); err != nil {
		t.Fatal(err)
	}
	code, raw, cookie := modeRequest(t, f, "POST", "/api/session", `{"login":"c1_cfo","password":"secret","mode":"saved"}`, nil, nil)
	var u User
	json.Unmarshal([]byte(raw), &u)
	if code != 200 || u.Mode != modeSaved || u.SavedAt == nil || cookie == nil {
		t.Fatalf("saved login %d %s", code, raw)
	}
	tampered := *cookie
	tampered.Value += "x"
	code, _, _ = modeRequest(t, f, "GET", "/api/me", "", &tampered, nil)
	if code != 401 {
		t.Fatalf("tampered mode cookie=%d", code)
	}
	old := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw, _ = modeRequest(t, f, "GET", "/api/me", "", old, nil)
	json.Unmarshal([]byte(raw), &u)
	if code != 200 || u.Mode != modeLive {
		t.Fatalf("legacy mode %d %s", code, raw)
	}
	code, _, _ = modeRequest(t, f, "POST", "/api/session", `{"login":"c1_cfo","password":"secret","mode":"stub"}`, nil, nil)
	if code != 400 {
		t.Fatalf("invalid login mode=%d", code)
	}
}

func TestProductionGuardExcludesSyntheticAndLegacyHistory(t *testing.T) {
	f := newFixture(t)
	p, id := realSavedPublication(t, f, "Реальный источник", 0.5, true)
	synthetic := addResearchPublication(t, f, "demo", "SYNTHETIC CONTENT")
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET story_id=$1 WHERE id=$2;`, p.story, synthetic.news); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE insights SET model='rules-stub',payload='{"headline":"FAKE CONTENT","model":"rules-stub"}' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	for _, path := range []string{fmt.Sprintf("/api/insights/%d", id), fmt.Sprintf("/api/stories/%d", synthetic.story)} {
		code, raw, _ := modeRequest(t, f, "GET", path, "", cookie, nil)
		if code == 200 || strings.Contains(raw, "FAKE CONTENT") {
			t.Fatalf("legacy exposed %d %s", code, raw)
		}
	}
	code, raw, _ := modeRequest(t, f, "GET", fmt.Sprintf("/api/stories/%d", p.story), "", cookie, nil)
	if code != 200 || strings.Contains(raw, "SYNTHETIC CONTENT") {
		t.Fatalf("mixed source leaked: %d %s", code, raw)
	}
	if _, err := f.srv.toolNews(t.Context(), synthetic.news, run{CompanyID: "C1", Role: "cfo"}); err == nil {
		t.Fatal("toolNews admitted synthetic")
	}
	var conv int64
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO conversations(user_id,company_id,user_role,story_id,insight_id,title) VALUES((SELECT id FROM users WHERE login='c1_cfo'),'C1','cfo',$1,$2,'История') RETURNING id`, p.story, id).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO messages(conversation_id,author,text,status,payload) VALUES($1,'assistant','FAKE CONTENT','done','{"response":{"model":"rules-stub","answer":"FAKE CONTENT"}}')`, conv); err != nil {
		t.Fatal(err)
	}
	code, raw, _ = modeRequest(t, f, "GET", fmt.Sprintf("/api/conversations/%d/messages", conv), "", cookie, nil)
	if code != 200 || strings.Contains(raw, "FAKE CONTENT") || !strings.Contains(raw, `"status":"error"`) {
		t.Fatalf("legacy history exposed: %d %s", code, raw)
	}
	var kept int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM news WHERE id=$1`, synthetic.news).Scan(&kept)
	if kept != 1 {
		t.Fatal("synthetic history was deleted")
	}
}
