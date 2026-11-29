package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"alf/internal/dbtest"
	"alf/internal/mlapi"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCollectionClaimsAndAnswerAreSnapshotScoped(t *testing.T) {
	sources := map[string]mlapi.CollectionSource{
		"news:7":          {Ref: "news:7", Kind: "news", Title: "Ключевая ставка", Text: "Ключевая ставка снижена до 15 процентов.", StoryID: 1},
		"feature:profile": {Ref: "feature:profile", Kind: "feature", Text: "Компании важно планировать проценты по кредитам"},
	}
	good := mlapi.Claim{Text: "Ключевая ставка снижена до 15 процентов.", Kind: "fact", Sources: []string{"news:7"}}
	bad := []mlapi.Claim{
		{Text: good.Text, Kind: "fact", Sources: []string{"news:7", "news:99"}},
		{Text: strings.ReplaceAll(good.Text, "15", "99"), Kind: "fact", Sources: []string{"news:7"}},
		{Text: good.Text, Kind: "alfa_analytics", Sources: []string{"news:7"}},
		{Text: good.Text, Kind: "model", Sources: []string{"feature:profile"}},
	}
	for _, c := range bad {
		if got := collectionClaims([]mlapi.Claim{c}, sources); len(got) != 0 {
			t.Fatalf("unsafe claim retained: %+v", got)
		}
	}
	response := mlapi.CollectionResponse{ChatResponse: mlapi.ChatResponse{Model: "test", Answer: "НЕВЫБРАННЫЙ секрет 999", Claims: append([]mlapi.Claim{good}, bad...), SuggestedQuestions: []string{"секрет"}}, Summary: []mlapi.Claim{good}, Limitations: []string{"секретная оговорка"}}
	got, refs, err := verifyCollectionResponse(response, collectionSnapshot{Sources: sources})
	if err != nil || got.Answer != good.Text || len(got.Claims) != 1 || len(refs) != 1 || strings.Contains(fmt.Sprint(got), "секрет") {
		t.Fatalf("verified %+v refs%+v err%v", got, refs, err)
	}
	if _, _, err := verifyCollectionResponse(mlapi.CollectionResponse{ChatResponse: mlapi.ChatResponse{Model: "test", Answer: "без источников"}}, collectionSnapshot{Sources: sources}); err == nil {
		t.Fatal("unsupported prose accepted")
	}
}

func TestCollectionKeepsVerifiedParaphraseAndCrossNewsReasoning(t *testing.T) {
	sources := map[string]mlapi.CollectionSource{
		"news:7":          {Ref: "news:7", Kind: "news", Text: "Топливо дорожает.", StoryID: 1},
		"news:8":          {Ref: "news:8", Kind: "news", Text: "Повышение транспортных тарифов.", StoryID: 2},
		"feature:profile": {Ref: "feature:profile", Kind: "feature", Text: "Профиль включает платежи перевозчикам."},
		"chunk:1":         {Ref: "chunk:1", Kind: "chunk", Title: "Обзор", Text: "Затраты увеличиваются.", Date: "2026-09-11"},
	}
	claims := []mlapi.Claim{
		{Text: "Рост издержек может усилить давление на маржу", Kind: "model", Sources: []string{"news:7", "news:8", "feature:profile"}},
		{Text: "Горючее стало дороже", Kind: "fact", Sources: []string{"news:7"}},
		{Text: "Альфа-Банк (материал: 2026-09-11): нагрузка на себестоимость повышается", Kind: "alfa_analytics", Sources: []string{"chunk:1"}},
	}
	got, refs, err := verifyCollectionResponse(mlapi.CollectionResponse{ChatResponse: mlapi.ChatResponse{Model: "test", Claims: claims}, Summary: claims[:1]}, collectionSnapshot{Sources: sources})
	if err != nil || len(got.Claims) != 3 || got.Answer != claims[0].Text || refs["chunk:1"].Kind != "analytics" {
		t.Fatalf("verified paraphrases %+v refs%+v err%v", got, refs, err)
	}
}

func TestCollectionQuestionContextLimitBeforeRun(t *testing.T) {
	f := newCollectionFixture(t)
	if _, err := f.srv.db.Exec(t.Context(), `UPDATE news SET body=$1 WHERE id=7`, strings.Repeat("a", 108000)); err != nil {
		t.Fatal(err)
	}
	v := f.create(t)
	body, _ := json.Marshal(map[string]string{"question": strings.Repeat("中", 4000), "request_id": "large-question"})
	code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/collections/%d/messages", v.ID), "", string(body), f.cookie)
	if code != 422 {
		t.Fatalf("question context limit %d %s", code, raw)
	}
	var count int
	f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&count)
	if count != 0 {
		t.Fatalf("oversize question started %d runs", count)
	}
	if got := f.get(t, v.ID); len(got.Turns) != 0 {
		t.Fatalf("oversize question persisted %+v", got.Turns)
	}
}

type collectionFixture struct {
	srv                          *Server
	cookie, other, role, foreign *http.Cookie
	mu                           sync.Mutex
	requests                     []mlapi.CollectionRequest
	release                      chan struct{}
	mlError                      bool
}

func newCollectionFixture(t *testing.T) *collectionFixture {
	t.Helper()
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `
	 INSERT INTO companies(id) VALUES('C1'),('C2');
	 INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES
	 ('C1','{"company_id":"C1"}','Проценты по кредитам компании C1','h1'),('C2','{"company_id":"C2"}','Профиль C2','h2');
	 INSERT INTO users(login,display_name,role,roles,company_id) VALUES
	 ('owner','Владелец','cfo','{cfo,ceo}','C1'),('peer','Коллега','cfo','{}','C1'),('foreign','Другая компания','cfo','{}','C2');
	 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(1,'Ставка'),(2,'Кредиты'),(3,'Чужое');
	 INSERT INTO news(id,source_id,url,title,summary,body,story_id,status) OVERRIDING SYSTEM VALUE VALUES
	 (7,'rbc','https://example.org/7','Ключевая ставка','Ставка снижена','Ключевая ставка снижена до 15 процентов.',1,'matched'),
	 (8,'rbc','https://example.org/8','Проценты по кредитам','Расходы компании','Проценты по кредитам компании снижаются.',2,'matched'),
	 (9,'rbc','https://example.org/9','Невыбранный секрет','Чужой текст','Невыбранные данные 999.',3,'matched');
	 INSERT INTO news_enrichment(news_id) VALUES(7),(8),(9);
	 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
	 ('C1','cfo',1,7,0.8,'{}'),('C1','cfo',2,8,0.7,'{}'),('C1','ceo',1,7,0.8,'{}'),('C2','cfo',3,9,0.5,'{}');
	 INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version) VALUES
	 ('C1','cfo',1,'h1','{"headline":"Секрет","what_happened":[{"text":"Ключевая ставка снижена до 15 процентов.","kind":"fact","sources":["news:7"]},{"text":"Невыбранные данные 999.","kind":"fact","sources":["news:9"]}]}','real','v1');`)
	if err != nil {
		t.Fatal(err)
	}
	f := &collectionFixture{}
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/versions" { // версии промптов для кэша разборов: 404 — фильтра по версии нет
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/v1/collection" {
			t.Errorf("unintended ML call %s", r.URL.Path)
			http.Error(w, "wrong route", 500)
			return
		}
		var req mlapi.CollectionRequest
		json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.requests = append(f.requests, req)
		fail := f.mlError
		release := f.release
		f.mu.Unlock()
		if release != nil {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		if fail {
			http.Error(w, "private ML detail", 500)
			return
		}
		c := mlapi.Claim{Text: "Ключевая ставка снижена до 15 процентов.", Kind: "fact", Sources: []string{"news:7"}}
		json.NewEncoder(w).Encode(mlapi.CollectionResponse{ChatResponse: mlapi.ChatResponse{Model: "test", Answer: "Секрет не из подборки", Claims: []mlapi.Claim{c}}, Summary: []mlapi.Claim{c}})
	}))
	t.Cleanup(ml.Close)
	f.srv = New(Config{Secret: "test"}, pool, mlapi.NewClient(ml.URL), nil, slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		f.srv.Close(ctx)
	})
	f.cookie = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "owner:cfo")}
	f.other = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "peer:cfo")}
	f.role = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "owner:ceo")}
	f.foreign = &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "foreign:cfo")}
	return f
}

func (f *collectionFixture) create(t *testing.T) collectionView {
	t.Helper()
	code, body := call(t, f.srv.Handler(), "POST", "/api/collections", "", `{"story_ids":[1,2],"request_id":"create-one"}`, f.cookie)
	var v collectionView
	if code != 201 || json.Unmarshal([]byte(body), &v) != nil {
		t.Fatalf("create %d %s", code, body)
	}
	return v
}

func (f *collectionFixture) get(t *testing.T, id int64) collectionView {
	t.Helper()
	code, body := call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/collections/%d", id), "", "", f.cookie)
	var v collectionView
	if code != 200 || json.Unmarshal([]byte(body), &v) != nil {
		t.Fatalf("get %d %s", code, body)
	}
	return v
}

func (f *collectionFixture) wait(t *testing.T, id int64) collectionView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v := f.get(t, id)
		if len(v.Turns) > 0 && v.Turns[len(v.Turns)-1].Status != "pending" {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatal("pending did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCollectionSnapshotHistoryAndIsolation(t *testing.T) {
	f := newCollectionFixture(t)
	h := f.srv.Handler()
	v := f.create(t)
	if len(v.Items) != 2 || len(v.Turns) != 0 || v.Items[0].InsightID == nil || v.Items[1].InsightID != nil {
		t.Fatalf("snapshot %+v", v)
	}
	// Creating a collection starts no paid run, and an identical retry reuses its immutable snapshot.
	for _, body := range []string{`{"story_ids":[1,2],"request_id":"create-one"}`, `{"story_ids":[2,1],"request_id":"create-one"}`} {
		code, raw := call(t, h, "POST", "/api/collections", "", body, f.cookie)
		if strings.Contains(body, "[1,2]") {
			if code != 200 || !jsonHasID(raw, v.ID) {
				t.Fatalf("retry %d %s", code, raw)
			}
		} else if code != 409 {
			t.Fatalf("payload conflict %d %s", code, raw)
		}
	}
	var runs int
	f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&runs)
	if runs != 0 {
		t.Fatalf("creation started %d runs", runs)
	}
	for _, cookie := range []*http.Cookie{f.other, f.role, f.foreign} {
		if code, raw := call(t, h, "GET", "/api/collections", "", "", cookie); code != 200 || strings.TrimSpace(raw) != "[]" {
			t.Fatalf("foreign list %d %s", code, raw)
		}
		if code, raw := call(t, h, "GET", fmt.Sprintf("/api/collections/%d", v.ID), "", "", cookie); code != 404 {
			t.Fatalf("foreign get %d %s", code, raw)
		}
		if code, _ := call(t, h, "POST", fmt.Sprintf("/api/collections/%d/messages", v.ID), "", `{"question":"Вопрос","request_id":"foreign"}`, cookie); code != 404 {
			t.Fatalf("foreign post %d", code)
		}
	}
	// Feed and profile changes after creation cannot rewrite what the model receives.
	_, err := f.srv.db.Exec(t.Context(), `DELETE FROM feed_items WHERE company_id='C1' AND user_role='cfo'; UPDATE news SET body='Новый секрет 999' WHERE id=7; UPDATE company_profiles SET profile_text='Новый профиль' WHERE company_id='C1'`)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/collections/%d/messages", v.ID)
	for i := 1; i <= 2; i++ {
		body := fmt.Sprintf(`{"question":"Вопрос %d","request_id":"question-%d"}`, i, i)
		code, raw := call(t, h, "POST", path, "", body, f.cookie)
		if code != 202 {
			t.Fatalf("ask %d %s", code, raw)
		}
		v = f.wait(t, v.ID)
		last := v.Turns[len(v.Turns)-1]
		if last.Status != "done" || last.Response == nil || strings.Contains(last.Response.Answer, "секрет") {
			t.Fatalf("turn %+v", last)
		}
		if code, _ := call(t, h, "POST", path, "", body, f.cookie); code != 202 {
			t.Fatalf("retry %d", code)
		}
	}
	if code, raw := call(t, h, "POST", path, "", `{"question":"Изменённый вопрос","request_id":"question-1"}`, f.cookie); code != 409 {
		t.Fatalf("question conflict %d %s", code, raw)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 2 || len(f.requests[0].History) != 0 || len(f.requests[1].History) != 2 {
		t.Fatalf("requests %+v", f.requests)
	}
	for _, req := range f.requests {
		if req.Sources["news:7"].SourceID != "rbc" || !strings.Contains(req.Sources["news:7"].Text, "15 процентов") || strings.Contains(req.Sources["news:7"].Text, "999") || req.Profile.Text != "Проценты по кредитам компании C1" {
			t.Fatalf("mutable context %+v", req)
		}
		if _, ok := req.Sources["news:9"]; ok {
			t.Fatal("unselected source leaked")
		}
		if len(req.Items[0].Insight.WhatHappened) != 1 || req.Items[0].Insight.Headline == "Секрет" {
			t.Fatalf("unsafe cached insight %+v", req.Items[0])
		}
	}
}

func TestCollectionPendingRecoveryAndMLFailure(t *testing.T) {
	f := newCollectionFixture(t)
	f.release = make(chan struct{})
	v := f.create(t)
	path := fmt.Sprintf("/api/collections/%d/messages", v.ID)
	if code, _ := call(t, f.srv.Handler(), "POST", path, "", `{"question":"Вопрос","request_id":"pending-one"}`, f.cookie); code != 202 {
		t.Fatalf("ask %d", code)
	}
	if code, _ := call(t, f.srv.Handler(), "POST", path, "", `{"question":"Другой вопрос","request_id":"pending-two"}`, f.cookie); code != 409 {
		t.Fatalf("busy %d", code)
	}
	if code, _ := call(t, f.srv.Handler(), "POST", path, "", `{"question":"Вопрос","request_id":"pending-one"}`, f.cookie); code != 202 {
		t.Fatalf("retry pending %d", code)
	}
	if _, err := f.srv.RecoverRuns(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.get(t, v.ID); got.Turns[0].Status != "error" || !strings.Contains(got.Turns[0].Error, "перезапуском") {
		t.Fatalf("recovery %+v", got)
	}
	close(f.release)
	f.srv.runs.wg.Wait()
	// A late result from a recovered run cannot overwrite the explicit interruption.
	if got := f.get(t, v.ID); got.Turns[0].Status != "error" {
		t.Fatalf("late result %+v", got)
	}
	f.mu.Lock()
	f.release = nil
	f.mlError = true
	f.mu.Unlock()
	if code, _ := call(t, f.srv.Handler(), "POST", path, "", `{"question":"Повтор после сбоя","request_id":"after-restart"}`, f.cookie); code != 202 {
		t.Fatalf("retry after recovery %d", code)
	}
	got := f.wait(t, v.ID)
	last := got.Turns[len(got.Turns)-1]
	if last.Status != "error" || strings.Contains(last.Error, "private") {
		t.Fatalf("ML failure %+v", last)
	}
}

func TestCollectionDoesNotRegisterAfterWorkerRegistryShutdown(t *testing.T) {
	f := newCollectionFixture(t)
	v := f.create(t)
	// The registry gate is authoritative, independently of context timing.
	f.srv.runs.shutdown()
	code, raw := call(t, f.srv.Handler(), "POST", fmt.Sprintf("/api/collections/%d/messages", v.ID), "", `{"question":"Что проверить?","request_id":"after-shutdown"}`, f.cookie)
	if code != 202 {
		t.Fatalf("post after shutdown=%d %s", code, raw)
	}
	got := f.wait(t, v.ID)
	if len(got.Turns) != 1 || got.Turns[0].Status != "error" {
		t.Fatalf("unregistered work was left pending: %+v", got.Turns)
	}
	f.mu.Lock()
	calls := len(f.requests)
	f.mu.Unlock()
	if calls != 0 {
		t.Fatalf("shutdown accepted %d ML calls", calls)
	}
}

func TestCollectionRejectsInaccessibleAndLargeInputs(t *testing.T) {
	f := newCollectionFixture(t)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"story_ids":[],"request_id":"empty"}`, 422},
		{`{"story_ids":[1,1],"request_id":"duplicate"}`, 422},
		{`{"story_ids":[1,3],"request_id":"foreign"}`, 404},
		{`{"story_ids":[1],"request_id":"unsafe/id"}`, 422},
		{`{"story_ids":[1],"request_id":"injection","sources":{}}`, 400},
	} {
		if code, raw := call(t, f.srv.Handler(), "POST", "/api/collections", "", tc.body, f.cookie); code != tc.status {
			t.Fatalf("%s: %d %s", tc.body, code, raw)
		}
	}
	// Same company and role do not permit another user's private manual event.
	_, err := f.srv.db.Exec(t.Context(), `INSERT INTO manual_events(story_id,news_id,company_id,user_role,created_by,request_id) VALUES(2,8,'C1','cfo',(SELECT id FROM users WHERE login='peer'),'peer-event')`)
	if err != nil {
		t.Fatal(err)
	}
	if code, raw := call(t, f.srv.Handler(), "POST", "/api/collections", "", `{"story_ids":[2],"request_id":"private-manual"}`, f.cookie); code != 404 {
		t.Fatalf("private manual %d %s", code, raw)
	}
	_, err = f.srv.db.Exec(t.Context(), `UPDATE news SET body=$1 WHERE id=7`, strings.Repeat("Я", 60000))
	if err != nil {
		t.Fatal(err)
	}
	if code, raw := call(t, f.srv.Handler(), "POST", "/api/collections", "", `{"story_ids":[1],"request_id":"large"}`, f.cookie); code != 422 {
		t.Fatalf("large context %d %s", code, raw)
	}
	var count int
	f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM news_collections`).Scan(&count)
	if count != 0 {
		t.Fatalf("rejected collections persisted %d", count)
	}
}

func TestCollectionConcurrentQuestionIdempotency(t *testing.T) {
	f := newLimitedCollectionFixture(t, 1)
	f.release = make(chan struct{})
	defer close(f.release)
	v := f.create(t)
	path := fmt.Sprintf("/api/collections/%d/messages", v.ID)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			code, raw := call(t, f.srv.Handler(), "POST", path, "", `{"question":"Одинаковый вопрос","request_id":"same-question"}`, f.cookie)
			if code != 202 {
				t.Errorf("retry %d %s", code, raw)
			}
		})
	}
	wg.Wait()
	var count int
	f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM collection_turns WHERE collection_id=$1`, v.ID).Scan(&count)
	if count != 1 {
		t.Fatalf("turns=%d", count)
	}
}

func newLimitedCollectionFixture(t *testing.T, limit int32) *collectionFixture {
	t.Helper()
	f := newCollectionFixture(t)
	cfg := f.srv.db.Config()
	cfg.MaxConns = limit
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	f.srv.db = pool
	return f
}

func TestCollectionConcurrentCreationIdempotency(t *testing.T) {
	for _, limit := range []int32{1, 4} {
		t.Run(fmt.Sprintf("pool_%d", limit), func(t *testing.T) {
			f := newLimitedCollectionFixture(t, limit)
			var created atomic.Int32
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					code, raw := call(t, f.srv.Handler(), "POST", "/api/collections", "", `{"story_ids":[1,2],"request_id":"concurrent-create"}`, f.cookie)
					if code == http.StatusCreated {
						created.Add(1)
					} else if code != http.StatusOK {
						t.Errorf("create %d %s", code, raw)
					}
				})
			}
			wg.Wait()
			var count int
			if err := f.srv.db.QueryRow(t.Context(), `SELECT count(*) FROM news_collections`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 1 || created.Load() != 1 {
				t.Fatalf("concurrent creation: %d collections, %d created responses", count, created.Load())
			}
		})
	}
}

func TestCollectionReusesOnlyReferencedBankMarketAndOwnPaymentEvidence(t *testing.T) {
	f := newCollectionFixture(t)
	_, err := f.srv.db.Exec(t.Context(), `
	 UPDATE company_profiles SET features=features||'{"payment_recipients":[{"id":"own","amount_rub":42,"share":0.5}]}'::jsonb WHERE company_id='C1';
	 INSERT INTO analytics_docs(id,title,published_on,topic,file_name,pages) VALUES('bank','Обзор банка','2026-09-11','key_rate','bank.pdf',1);
	 INSERT INTO analytics_chunks(id,doc_id,page,kind,origin,content) OVERRIDING SYSTEM VALUE VALUES(1,'bank',1,'text','digest','Ключевая ставка 15 процентов.');
	 INSERT INTO market_data(indicator,date,value,source) VALUES('key_rate','2026-09-11',15,'cbr'),('key_rate','2026-09-12',99,'other');
	 UPDATE insights SET payload=payload||'{"bank_view":[{"text":"Ключевая ставка 15 процентов.","kind":"alfa_analytics","sources":["chunk:1"]}],"risks":[{"text":"Ключевая ставка 15 процентов.","kind":"fact","sources":["market:key_rate"]},{"text":"Платежи 42","kind":"fact","sources":["counterparty:own"]},{"text":"Чужие платежи","kind":"fact","sources":["counterparty:foreign"]}]}'::jsonb WHERE company_id='C1'`)
	if err != nil {
		t.Fatal(err)
	}
	v := f.create(t)
	u, err := f.srv.userByLogin(t.Context(), "owner", "cfo")
	if err != nil {
		t.Fatal(err)
	}
	_, snap, err := readCollection(t.Context(), f.srv.db, u, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Sources["chunk:1"].Text != "Ключевая ставка 15 процентов." || snap.Sources["chunk:1"].Kind != "chunk" || !strings.Contains(snap.Sources["counterparty:own"].Text, "42") {
		t.Fatalf("evidence %+v", snap.Sources)
	}
	market := snap.Sources["market:key_rate"]
	if market.Kind != "market" || market.Date != "2026-09-11" || market.Value != 15 || !strings.Contains(market.Text, "15") {
		t.Fatalf("expected the referenced CBR rate, got %+v", market)
	}
	if _, exists := snap.Sources["counterparty:foreign"]; exists {
		t.Fatal("foreign payment evidence leaked")
	}
	if len(snap.MLItems[0].Insight.BankView) != 1 || len(snap.MLItems[0].Insight.Risks) != 2 {
		t.Fatalf("insight evidence %+v", snap.MLItems[0].Insight)
	}
}
