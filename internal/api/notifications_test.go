package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func notificationFixture(t *testing.T) (fixture, User, researchFixturePublication) {
	t.Helper()
	f := newFixture(t)
	u := User{CompanyID: "C1", Role: "cfo", Mode: modeLive}
	if err := f.pool.QueryRow(t.Context(), `SELECT id FROM users WHERE login='c1_cfo'`).Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	p := addResearchPublication(t, f, "rbc", "Реальная публикация для уведомления")
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C1','cfo',$1,$2,0.8,'{}')`, p.story, p.news); err != nil {
		t.Fatal(err)
	}
	return f, u, p
}

func notificationRun(t *testing.T, f fixture, u User, p researchFixturePublication, kind, status string, at time.Time) int64 {
	t.Helper()
	var id int64
	err := f.pool.QueryRow(t.Context(), `INSERT INTO agent_runs(user_id,company_id,user_role,story_id,news_id,kind,status,started_at,finished_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8::timestamptz,CASE WHEN $7='running' THEN NULL ELSE $8::timestamptz END) RETURNING id`,
		u.ID, u.CompanyID, u.Role, p.story, p.news, kind, status, at).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func notificationInsight(t *testing.T, f fixture, u User, p researchFixturePublication, runID int64, model string, at time.Time) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version,agent_run_id,created_at)
 VALUES($1,$2,$3,'h1',jsonb_build_object('model',$4::text,'headline','Сохранённый разбор'),$4,'insight-v3-fulltext',$5,$6)`,
		u.CompanyID, u.Role, p.story, model, runID, at)
	if err != nil {
		t.Fatal(err)
	}
}

func readNotificationItems(t *testing.T, f fixture, u User) []notificationItem {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/notifications", nil)
	w := httptest.NewRecorder()
	f.srv.notifications(w, r, u)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("notifications=%d %s", w.Code, w.Body.String())
	}
	var v struct {
		Items []notificationItem `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v.Items
}

func TestNotificationsWindowAndReadVersions(t *testing.T) {
	cutoff := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	from, to := notificationWindow(User{Mode: modeSaved, SavedAt: &cutoff}, cutoff.Add(30*24*time.Hour))
	if !to.Equal(cutoff) || !from.Equal(cutoff.Add(-7*24*time.Hour)) {
		t.Fatalf("saved window=%v..%v", from, to)
	}
	c := notificationCandidate{ID: 1, Destination: 2, State: "running", OccurredAt: cutoff}
	pending, ok := notificationFromCandidate("insight", c, User{Mode: modeLive})
	if !ok || pending.Status != "preparing" || pending.Href != "#/assistant/2" {
		t.Fatalf("pending=%+v ok=%v", pending, ok)
	}
	c.State, c.Verified, c.Payload = "done", true, json.RawMessage(`{"model":"gpt-real"}`)
	ready, ok := notificationFromCandidate("insight", c, User{Mode: modeLive})
	if !ok || ready.ID == pending.ID || ready.Status != "ready" {
		t.Fatalf("read version did not change: %+v %+v", pending, ready)
	}
	c.Payload = json.RawMessage(`{"model":"mock"}`)
	if _, ok = notificationFromCandidate("insight", c, User{}); ok {
		t.Fatal("legacy result became a ready notification")
	}
	c.ID = -1
	if _, ok = notificationFromCandidate("insight", c, User{}); ok {
		t.Fatal("invalid destination accepted")
	}
}

func TestNotificationsScopedReadOnlyAndVerifiedResults(t *testing.T) {
	f, u, p := notificationFixture(t)
	now := time.Now().UTC().Add(-time.Minute)
	readyRun := notificationRun(t, f, u, p, "insight", "done", now)
	notificationInsight(t, f, u, p, readyRun, "gpt-real", now)
	pendingRun := notificationRun(t, f, u, p, "insight", "running", now.Add(time.Second))
	failedRun := notificationRun(t, f, u, p, "insight", "failed", now.Add(2*time.Second))
	if _, err := f.pool.Exec(t.Context(), `UPDATE agent_runs SET error='private upstream diagnostics' WHERE id=$1`, failedRun); err != nil {
		t.Fatal(err)
	}
	notificationRun(t, f, u, p, "insight", "done", now) // done without artifact is not ready
	notificationRun(t, f, u, p, "preview", "done", now)
	notificationRun(t, f, u, p, "insight", "running", now.Add(-8*24*time.Hour))
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 VALUES('C1','ceo',$1,$2,0.8,'{}'),('C2','cfo',$1,$2,0.8,'{}')`, p.story, p.news); err != nil {
		t.Fatal(err)
	}
	otherRole := u
	otherRole.Role = "ceo"
	notificationRun(t, f, otherRole, p, "insight", "running", now)
	otherCompany := u
	otherCompany.CompanyID = "C2"
	notificationRun(t, f, otherCompany, p, "insight", "running", now)
	var otherID int64
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO users(login,display_name,role,company_id) VALUES('other-c1','Другой пользователь','cfo','C1') RETURNING id`).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	otherUser := u
	otherUser.ID = otherID
	notificationRun(t, f, otherUser, p, "insight", "running", now)
	var before int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&before)
	items := readNotificationItems(t, f, u)
	if len(items) != 3 || items[0].ID != fmt.Sprintf("insight:%d:error", failedRun) || items[1].ID != fmt.Sprintf("insight:%d:preparing", pendingRun) || items[2].ID != fmt.Sprintf("insight:%d:ready", readyRun) {
		t.Fatalf("foreign/unverified/old jobs leaked: %+v", items)
	}
	if strings.Contains(items[0].Description+items[0].Title, "private") {
		t.Fatal("raw diagnostics leaked")
	}
	var after int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&after)
	if before != after {
		t.Fatal("reading notifications started a job")
	}
	if code, _ := call(t, f.srv.Handler(), http.MethodGet, "/api/notifications", "", "", nil); code != 401 {
		t.Fatalf("anonymous status=%d", code)
	}
}

func TestNotificationsSavedCutoffAndNoPending(t *testing.T) {
	f, u, p := notificationFixture(t)
	cutoff := time.Now().UTC().Add(-12 * time.Hour)
	before := cutoff.Add(-time.Hour)
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET fetched_at=$2,published_at=$2 WHERE id=$1`, p.news, before); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE feed_items SET created_at=$2 WHERE story_id=$1`, p.story, before); err != nil {
		t.Fatal(err)
	}
	runID := notificationRun(t, f, u, p, "insight", "done", before)
	notificationInsight(t, f, u, p, runID, "gpt-real", before)
	notificationRun(t, f, u, p, "insight", "running", before)
	notificationRun(t, f, u, p, "insight", "failed", before)
	notificationRun(t, f, u, p, "insight", "running", cutoff.Add(time.Hour))
	u.Mode, u.SavedAt = modeSaved, &cutoff
	items := readNotificationItems(t, f, u)
	if len(items) != 1 || items[0].Status != "ready" || items[0].OccurredAt.After(cutoff) {
		t.Fatalf("snapshot leaked later/transient work: %+v", items)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE agent_runs SET finished_at=$2 WHERE id=$1`, runID, cutoff.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if items = readNotificationItems(t, f, u); len(items) != 0 {
		t.Fatalf("result finished after snapshot leaked: %+v", items)
	}
}

func TestNotificationsCollectionRoutingAndLatestTurn(t *testing.T) {
	f, u, p := notificationFixture(t)
	at := time.Now().UTC().Add(-time.Minute)
	runID := notificationRun(t, f, u, p, "chat", "done", at)
	var collectionID, turnID int64
	err := f.pool.QueryRow(t.Context(), `INSERT INTO news_collections(user_id,company_id,user_role,title,story_ids,snapshot,request_id,request_hash)
 VALUES($1,$2,$3,'Обзор выбранных событий',$4,'{"items":[{"source_id":"rbc"}]}','notification-fixture','hash') RETURNING id`,
		u.ID, u.CompanyID, u.Role, []int64{p.story}).Scan(&collectionID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.pool.QueryRow(t.Context(), `INSERT INTO collection_turns(collection_id,question,status,response,run_id,request_id,created_at)
 VALUES($1,'Общий вывод','done','{"model":"gpt-real","answer":"Проверенный ответ"}',$2,'ready',$3) RETURNING id`, collectionID, runID, at).Scan(&turnID)
	if err != nil {
		t.Fatal(err)
	}
	items := readNotificationItems(t, f, u)
	if len(items) != 1 || items[0].Kind != "collection" || items[0].Href != fmt.Sprintf("#/assistant?collection=%d", collectionID) || items[0].ID != fmt.Sprintf("collection:%d:ready", turnID) {
		t.Fatalf("wrong collection link/status: %+v", items)
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO collection_turns(collection_id,question,status,request_id) VALUES($1,'Уточнение','pending','pending')`, collectionID); err != nil {
		t.Fatal(err)
	}
	items = readNotificationItems(t, f, u)
	if len(items) != 1 || items[0].Status != "preparing" {
		t.Fatalf("old collection turn duplicated: %+v", items)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE news_collections SET snapshot='{"items":[{"source_id":"demo"}]}' WHERE id=$1`, collectionID); err != nil {
		t.Fatal(err)
	}
	if items = readNotificationItems(t, f, u); len(items) != 0 {
		t.Fatalf("legacy collection snapshot leaked: %+v", items)
	}
}

func TestNotificationsAnswerNeedsPersistedVerifiedPayload(t *testing.T) {
	f, u, p := notificationFixture(t)
	at := time.Now().UTC().Add(-time.Minute)
	runID := notificationRun(t, f, u, p, "chat", "done", at)
	var id int64
	err := f.pool.QueryRow(t.Context(), `WITH c AS (
 INSERT INTO conversations(user_id,company_id,user_role,story_id,title) VALUES($1,$2,$3,$4,'Диалог') RETURNING id)
 INSERT INTO messages(conversation_id,author,status,text,payload,run_id,created_at)
 SELECT id,'assistant','done','Ответ','{"response":{"model":"gpt-real","answer":"Ответ"}}',$5,$6 FROM c RETURNING id`,
		u.ID, u.CompanyID, u.Role, p.story, runID, at).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	items := readNotificationItems(t, f, u)
	if len(items) != 1 || items[0].Kind != "answer" || !strings.HasPrefix(items[0].Href, "#/assistant/") {
		t.Fatalf("answer missing: %+v", items)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE messages SET payload=NULL WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if items = readNotificationItems(t, f, u); len(items) != 0 {
		t.Fatalf("answer without payload became ready: %+v", items)
	}
}
