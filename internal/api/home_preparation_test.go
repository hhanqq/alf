package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"alf/internal/mlapi"
)

func homeFixture(t *testing.T) (fixture, *http.Cookie) {
	t.Helper()
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
  UPDATE background_work SET enabled=true;
  INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(101,'priority'),(102,'today'),(103,'old'),(104,'synthetic'),(105,'other company');
  INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE VALUES
   (101,'rbc','https://example.test/home101','priority',101,'matched',now()-interval '2 days'),
   (102,'rbc','https://example.test/home102','today',102,'matched',now()-interval '1 hour'),
   (103,'rbc','https://example.test/home103','old',103,'matched',now()-interval '3 days'),
   (104,'demo','demo://home104','synthetic',104,'matched',now()-interval '1 hour'),
   (105,'rbc','https://example.test/home105','other company',105,'matched',now()-interval '1 hour');
  INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
   ('C1','cfo',101,101,0.9,'{}'),('C1','cfo',102,102,0.8,'{}'),
   ('C1','cfo',103,103,0.7,'{}'),('C1','cfo',104,104,0.6,'{}'),('C2','cfo',105,105,0.9,'{}');
  UPDATE company_profiles SET features=features||'{"okved_name":"Торговля топливом"}'::jsonb WHERE company_id='C1';
  INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
   VALUES('C1','cfo',102,'h1','{"risks":[{"text":"Риск компании","sources":["news:102","feature:okved"]}]}','real/test','test');
  INSERT INTO users(login,display_name,role,company_id) VALUES('c2_cfo','Финдиректор','cfo','C2');`)
	if err != nil {
		t.Fatal(err)
	}
	seedQuickFixture(t, f, "cfo", 102, "unknown")
	t.Cleanup(func() { f.srv.Close(context.Background()) })
	return f, &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
}
func homeSnapshot(t *testing.T, f fixture, cookie *http.Cookie) preparationView {
	t.Helper()
	code, raw := call(t, f.srv.Handler(), "GET", "/api/home/preparation", "", "", cookie)
	var v preparationView
	if code != 200 || json.Unmarshal([]byte(raw), &v) != nil {
		t.Fatalf("status %d %s", code, raw)
	}
	return v
}
func waitHome(t *testing.T, f fixture, cookie *http.Cookie) preparationView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v := homeSnapshot(t, f, cookie)
		if v.Status != "preparing" {
			return v
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("home preparation did not finish")
	return preparationView{}
}
func homeML(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/assess" {
		http.Error(w, "home must not launch full insights", 500)
		return
	}
	var req struct {
		Items []struct {
			StoryID int64 `json:"story_id"`
		} `json:"items"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	results := []map[string]any{}
	for _, item := range req.Items {
		results = append(results, map[string]any{"story_id": item.StoryID, "relation_status": "unconfirmed", "relation_basis": []any{}, "uncertainty": "relation_unconfirmed", "missing_conditions": []any{}, "tone": "unknown", "reason": "Недостаточно данных для уверенного вывода", "risks": []any{}, "opportunities": []any{}, "model": "real/test", "prompt_version": assessmentVersion})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"results": results})
}
func TestHomePreparationContinuesAfterRequestCachesAndDeduplicates(t *testing.T) {
	f, cookie := homeFixture(t)
	var calls atomic.Int32
	started, release := make(chan struct{}, 1), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		homeML(w, r)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	// Simulate navigation away immediately after the background request is accepted.
	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequestWithContext(ctx, "POST", "/api/home/prepare", strings.NewReader(`{"story_id":101}`))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	f.srv.Handler().ServeHTTP(rec, req)
	cancel()
	if rec.Code != 200 {
		t.Fatalf("prepare %d %s", rec.Code, rec.Body)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("ML did not start")
	}
	v := homeSnapshot(t, f, cookie)
	if v.Status != "preparing" || v.Total != 2 || v.Completed != 1 || v.Pending != 1 {
		t.Fatalf("progress %+v", v)
	}
	code, _ := call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie)
	if code != 200 || calls.Load() != 1 {
		t.Fatalf("duplicate calls %d", calls.Load())
	}
	other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c2_cfo")}
	if homeSnapshot(t, f, other).Status != "idle" {
		t.Fatal("another company sees progress")
	}
	releaseOnce.Do(func() { close(release) })
	v = waitHome(t, f, cookie)
	if v.Status != "done" || v.Completed != 2 || v.Failed != 0 {
		t.Fatalf("finished %+v", v)
	}
	call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie)
	if calls.Load() != 1 {
		t.Fatalf("cache caused more paid runs %d", calls.Load())
	}
	if code, _ := call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":105}`, cookie); code != 404 {
		t.Fatalf("other company story status %d", code)
	}
}
func TestHomePreparationFailedCallsNeedExplicitRetry(t *testing.T) {
	f, cookie := homeFixture(t)
	var calls atomic.Int32
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "offline", 503)
			return
		}
		homeML(w, r)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie)
	v := waitHome(t, f, cookie)
	if v.Status != "failed" || v.Failed != 1 || len(v.FailedStoryIDs) != 1 {
		t.Fatalf("failure %+v", v)
	}
	call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie)
	if calls.Load() != 1 {
		t.Fatal("automatic retry after error")
	}
	call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101,"retry":true}`, cookie)
	v = waitHome(t, f, cookie)
	if v.Status != "done" || v.Completed != 2 || calls.Load() != 2 {
		t.Fatalf("explicit retry %+v calls %d", v, calls.Load())
	}
}

func TestHomePreparationBatchesAndDoesNotReuseOldProfile(t *testing.T) {
	f, cookie := homeFixture(t)
	_, err := f.pool.Exec(t.Context(), `UPDATE company_profiles SET profile_hash='new-profile' WHERE company_id='C1';
 UPDATE news SET published_at=now()-interval '2 hours' WHERE id=103;`)
	if err != nil {
		t.Fatal(err)
	}
	var calls, active, peak atomic.Int32
	started, release := make(chan struct{}, 4), make(chan struct{})
	var releaseOnce sync.Once
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for {
			p := peak.Load()
			if p >= n || peak.CompareAndSwap(p, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		homeML(w, r)
	}))
	defer ml.Close()
	defer releaseOnce.Do(func() { close(release) })
	f.srv.ml = mlapi.NewClient(ml.URL)
	if code, raw := call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie); code != 200 {
		t.Fatalf("prepare %d %s", code, raw)
	}
	for range 1 {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("two workers did not start")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("one batch expected, calls: %d", calls.Load())
	}
	releaseOnce.Do(func() { close(release) })
	v := waitHome(t, f, cookie)
	if v.Total != 3 || v.Completed != 3 || calls.Load() != 1 || peak.Load() > 2 {
		t.Fatalf("progress %+v calls=%d peak=%d", v, calls.Load(), peak.Load())
	}
}

func TestBackgroundWorkPausesAndResumesHomePreparation(t *testing.T) {
	f, cookie := homeFixture(t)
	h := f.srv.Handler()
	set := func(enabled bool) {
		t.Helper()
		raw, _ := json.Marshal(map[string]bool{"enabled": enabled})
		if code, body := call(t, h, "PUT", "/api/background-work", "", string(raw), cookie); code != 200 {
			t.Fatalf("set background work: %d %s", code, body)
		}
	}
	if code, _ := call(t, h, "PUT", "/api/background-work", "", `{"enabled":true}`, nil); code != 401 {
		t.Fatalf("unauthenticated update: %d", code)
	}
	started, canceled := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			homeML(w, r)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(5 * time.Second):
		}
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	prepare := func() preparationView {
		t.Helper()
		code, body := call(t, h, "POST", "/api/home/prepare", "", `{"story_id":101}`, cookie)
		var view preparationView
		if code != 200 || json.Unmarshal([]byte(body), &view) != nil {
			t.Fatalf("prepare: %d %s", code, body)
		}
		return view
	}

	prepare()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("ML did not start")
	}
	set(false)
	if view := prepare(); view.Status != "idle" {
		t.Fatalf("paused preparation: %+v", view)
	}
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("pausing did not cancel the active ML request")
	}
	set(true)
	prepare()
	if view := waitHome(t, f, cookie); view.Status != "done" || calls.Load() != 2 {
		t.Fatalf("resumed preparation: %+v, calls: %d", view, calls.Load())
	}
}

func TestHomePreparesWeeklyLeaderBeforeRecommendationFilter(t *testing.T) {
	f, cookie := homeFixture(t)
	_, err := f.pool.Exec(t.Context(), `UPDATE news SET content_scope='snippet',published_at=now()-interval '25 hours' WHERE id=101`)
	if err != nil {
		t.Fatal(err)
	}
	ml := newMLTestServer(http.HandlerFunc(homeML))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	code, body := call(t, f.srv.Handler(), "POST", "/api/home/prepare", "", "{}", cookie)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if v := waitHome(t, f, cookie); v.Failed != 0 {
		t.Fatalf("failed weekly preparation: %+v", v)
	}
	var ready bool
	err = f.pool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM impact_assessments WHERE story_id=101 AND company_id='C1' AND user_role='cfo')`).Scan(&ready)
	if err != nil || !ready {
		t.Fatalf("missing assessment for 25h snippet: %t, %v", ready, err)
	}
}
