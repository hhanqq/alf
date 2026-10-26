package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

func TestValidateManualEvent(t *testing.T) {
	for _, tc := range []struct {
		name, text, url, id string
		valid               bool
	}{
		{"text", "Компания изменила условия расчётов.", "https://example.com/news", "request-123", true},
		{"optional url", "Компания изменила условия расчётов.", "", "request-123", true},
		{"too short", "Кратко", "", "request-123", false},
		{"too long", strings.Repeat("я", 12001), "", "request-123", false},
		{"script url", "Компания изменила условия расчётов.", "javascript:alert(1)", "request-123", false},
		{"credential url", "Компания изменила условия расчётов.", "https://user:pass@example.com", "request-123", false},
		{"request id", "Компания изменила условия расчётов.", "", "unsafe/id", false},
		{"control", "Компания изменила\x00условия расчётов.", "", "request-123", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := manualEventRequest{Text: tc.text, SourceURL: tc.url, RequestID: tc.id}
			if got := validateManualEvent(&req) == ""; got != tc.valid {
				t.Fatalf("valid=%v, want%v", got, tc.valid)
			}
		})
	}
	if title := manualEventTitle(strings.Repeat("я", 200)); len([]rune(title)) != 160 {
		t.Fatalf("title length=%d", len([]rune(title)))
	}
}

func TestManualEventsIsolationAndRetry(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	body := `{"text":"Компания изменила условия расчётов. Полный пользовательский текст.","source_url":"https://example.com/news","request_id":"manual-request-123"}`
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", body, cookie)
	if code != http.StatusCreated {
		t.Fatalf("create=%d %s", code, raw)
	}
	var item feedItem
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		t.Fatal(err)
	}
	if !item.IsManual || item.URL != "https://example.com/news" || !strings.Contains(item.Summary, "Полный пользовательский текст") || item.InsightID != nil {
		t.Fatalf("unexpected item: %+v", item)
	}
	code, again := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", body, cookie)
	if code != 200 || again != raw {
		t.Fatalf("retry=%d %s", code, again)
	}
	var total, runs int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM manual_events`).Scan(&total)
	f.pool.QueryRow(ctx, `SELECT count(*) FROM agent_runs WHERE story_id=$1`, item.StoryID).Scan(&runs)
	if total != 1 || runs != 0 {
		t.Fatalf("manual events=%d, unintended ML runs=%d", total, runs)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/manual-events", "", strings.Replace(body, "изменила", "сохранила", 1), cookie)
	if code != 409 {
		t.Fatalf("changed retry=%d %s", code, raw)
	}
	code, raw = call(t, f.srv.Handler(), "GET", "/api/manual-events", "", "", cookie)
	if code != 200 || !strings.Contains(raw, fmt.Sprint(item.StoryID)) {
		t.Fatalf("list=%d %s", code, raw)
	}
	code, raw = call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/stories/%d", item.StoryID), "", "", cookie)
	if code != 200 || !strings.Contains(raw, "https://example.com/news") {
		t.Fatalf("story=%d %s", code, raw)
	}
	var status string
	f.pool.QueryRow(ctx, `SELECT status FROM news WHERE id=$1`, item.NewsID).Scan(&status)
	if status != "enriched" {
		t.Fatalf("news status=%s would enter common pipeline", status)
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id) VALUES('c2_cfo','C2 CFO','cfo','C2'),('c1_ceo','C1 CEO','ceo','C1')`)
	if err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"c2_cfo", "c1_ceo"} {
		other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, login)}
		code, raw = call(t, f.srv.Handler(), "GET", "/api/manual-events", "", "", other)
		if code != 200 || strings.TrimSpace(raw) != "[]" {
			t.Fatalf("%s list=%d %s", login, code, raw)
		}
		code, raw = call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/stories/%d", item.StoryID), "", "", other)
		if code != 404 {
			t.Fatalf("%s story=%d %s", login, code, raw)
		}
		company, role := "C2", "cfo"
		if login == "c1_ceo" {
			company, role = "C1", "ceo"
		}
		_, err = f.srv.toolNews(ctx, item.NewsID, run{CompanyID: company, Role: role})
		if err == nil {
			t.Fatalf("%s toolNews leaked manual event", login)
		}
		refs := []string{fmt.Sprintf("news:%d", item.NewsID)}
		resolved, err := f.srv.resolve(ctx, refs, profile.Features{CompanyID: company}, role)
		if err != nil || len(resolved) != 0 {
			t.Fatalf("%s resolve=%v %v", login, resolved, err)
		}
	}
	own, err := f.srv.toolNews(ctx, item.NewsID, run{CompanyID: "C1", Role: "cfo"})
	if err != nil || !strings.Contains(own.Body, "внешняя проверка не выполнена") || own.URL != item.URL {
		t.Fatalf("own toolNews=%+v %v", own, err)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/manual-events", "", body, nil)
	if code != 401 {
		t.Fatalf("anonymous create=%d %s", code, raw)
	}
}

func TestManualGenerationAndChat(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	var fetched, insightCalls, chatCalls atomic.Int32
	source := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fetched.Add(1); w.Write([]byte("not fetched")) }))
	defer source.Close()
	rawRequest, _ := json.Marshal(manualEventRequest{Text: "Компания изменила условия расчётов. <b>Текст пользователя</b>", SourceURL: source.URL, RequestID: "manual-real-route-1"})
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", string(rawRequest), cookie)
	if code != 201 {
		t.Fatalf("create=%d %s", code, raw)
	}
	var item feedItem
	json.Unmarshal([]byte(raw), &item)
	if fetched.Load() != 0 {
		t.Fatal("save fetched the external source URL")
	}
	tools := newMLTestServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/insight":
			insightCalls.Add(1)
			var req mlapi.InsightRequest
			json.NewDecoder(r.Body).Decode(&req)
			request, _ := http.NewRequest("GET", req.Tools.BaseURL+"/news", nil)
			request.Header.Set("Authorization", "Bearer "+req.Tools.Token)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Error(err)
				http.Error(w, "tool failed", 500)
				return
			}
			defer response.Body.Close()
			toolRaw, _ := io.ReadAll(response.Body)
			if response.StatusCode != 200 || !strings.Contains(string(toolRaw), "внешняя проверка не выполнена") || !strings.Contains(string(toolRaw), "Текст пользователя") || !strings.Contains(string(toolRaw), `"is_manual":true`) {
				t.Errorf("manual ToolNews=%d %s", response.StatusCode, toolRaw)
			}
			ins := mlapi.Insight{Headline: "Тест ручного события", WhatHappened: []mlapi.Claim{{Text: "Пользователь сообщил об изменении условий расчётов.", Kind: mlapi.KindModel, Sources: []string{fmt.Sprintf("news:%d", item.NewsID)}}}, Limitations: []string{"Внешняя проверка не выполнена."}, Model: "manual-route-test", PromptVersion: "test", Confidence: .2}
			payload, _ := json.Marshal(ins)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: insight\ndata: %s\n\n", payload)
		case "/v1/chat":
			chatCalls.Add(1)
			json.NewEncoder(w).Encode(mlapi.ChatResponse{Model: "test", Answer: "Тестовый ответ по пользовательскому тексту.", Claims: []mlapi.Claim{{Text: "Проверьте действующие условия договора.", Kind: mlapi.KindModel, Sources: []string{fmt.Sprintf("news:%d", item.NewsID)}}}, SuggestedQuestions: []string{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	path := fmt.Sprintf("/api/stories/%d/insight", item.StoryID)
	code, raw = call(t, f.srv.Handler(), "POST", path, "", "", cookie)
	if code != 200 {
		t.Fatalf("generate=%d %s", code, raw)
	}
	var insightID int64
	for line := range strings.SplitSeq(raw, "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var done struct {
				ID int64 `json:"insight_id"`
			}
			json.Unmarshal([]byte(data), &done)
			if done.ID != 0 {
				insightID = done.ID
			}
		}
	}
	if insightID == 0 {
		t.Fatalf("no insight id in %s", raw)
	}
	code, raw = call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/insights/%d", insightID), "", "", cookie)
	if code != 200 || !strings.Contains(raw, "Внешняя проверка не выполнена") {
		t.Fatalf("get=%d %s", code, raw)
	}
	code, raw = call(t, f.srv.Handler(), "POST", path, "", "", cookie)
	if code != 200 || insightCalls.Load() != 1 {
		t.Fatalf("cache=%d calls=%d %s", code, insightCalls.Load(), raw)
	}
	chatPath := fmt.Sprintf("/api/insights/%d/chat", insightID)
	code, raw = call(t, f.srv.Handler(), "POST", chatPath, "", `{"question":"Что проверить?","history":[]}`, cookie)
	if code != 200 || !strings.Contains(raw, "Тестовый ответ") {
		t.Fatalf("chat=%d %s", code, raw)
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id) VALUES('manual_other_role','CEO','ceo','C1')`)
	if err != nil {
		t.Fatal(err)
	}
	other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "manual_other_role")}
	code, raw = call(t, f.srv.Handler(), "POST", chatPath, "", `{"question":"Чужое событие?"}`, other)
	if code != 404 || chatCalls.Load() != 1 {
		t.Fatalf("other-role chat=%d calls=%d %s", code, chatCalls.Load(), raw)
	}
	code, raw = call(t, f.srv.Handler(), "GET", fmt.Sprintf("/api/insights/%d", insightID), "", "", other)
	if code != 404 {
		t.Fatalf("other-role insight=%d %s", code, raw)
	}
	if fetched.Load() != 0 {
		t.Fatalf("source fetched %d times", fetched.Load())
	}
}
