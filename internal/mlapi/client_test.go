package mlapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInsightSectionArrivesBeforeFinal(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	release := make(chan struct{})
	releaseFinal := sync.OnceFunc(func() { close(release) })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/insight" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: section\ndata: {\"section\":\"what_happened\",\"claims\":[{\"text\":\"Факт\",\"kind\":\"fact\",\"sources\":[\"news:7\"]}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
			fmt.Fprint(w, "event: insight\ndata: {\"headline\":\"Итог\"}\n\n")
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer releaseFinal()
	client := NewClient(srv.URL)
	sections := make(chan InsightSection, 1)
	type result struct {
		ins Insight
		err error
	}
	finished := make(chan result, 1)
	go func() {
		ins, err := client.Insight(ctx, InsightRequest{NewsID: 7}, nil, func(s InsightSection) { sections <- s })
		finished <- result{ins, err}
	}()
	select {
	case section := <-sections:
		if section.Section != "what_happened" || len(section.Claims) != 1 || section.Claims[0].Text != "Факт" {
			t.Fatalf("section = %+v", section)
		}
	case <-ctx.Done():
		t.Fatal("section was buffered until final result")
	}
	select {
	case result := <-finished:
		t.Fatalf("Insight returned before final event: %+v", result)
	default:
	}
	releaseFinal()
	select {
	case result := <-finished:
		if result.err != nil || result.ins.Headline != "Итог" {
			t.Fatalf("final result = %+v, err %v", result.ins, result.err)
		}
	case <-ctx.Done():
		t.Fatal("final event did not finish Insight")
	}
}

func TestInsightSSECompatibility(t *testing.T) {
	for _, tc := range []struct {
		name         string
		stream       string
		callback     bool
		wantEvents   []string
		wantError    string
		wantHeadline string
	}{
		{name: "legacy final", stream: "event: step\ndata: {\"seq\":1,\"title\":\"План\"}\n\nevent: insight\ndata: {\"headline\":\"Итог\"}\n\n", wantEvents: []string{"step"}, wantHeadline: "Итог"},
		{name: "section without callback", stream: "event: section\ndata: {\"section\":\"what_happened\",\"claims\":[]}\n\nevent: insight\ndata: {\"headline\":\"Итог\"}\n\n", wantHeadline: "Итог"},
		{name: "malformed section skipped", stream: "event: section\ndata: {bad json}\n\nevent: insight\ndata: {\"headline\":\"Итог\"}\n\n", callback: true, wantHeadline: "Итог"},
		{name: "legacy error", stream: "event: error\ndata: {\"message\":\"нет ответа\"}\n\n", wantError: "нет ответа"},
		{name: "error after section", stream: "event: section\ndata: {\"section\":\"what_happened\",\"claims\":[]}\n\nevent: error\ndata: {\"message\":\"нет ответа\"}\n\n", callback: true, wantEvents: []string{"section"}, wantError: "нет ответа"},
		{name: "invalid final", stream: "event: insight\ndata: {bad json}\n\n", wantError: "decode"},
		{name: "missing final", stream: "event: step\ndata: {\"seq\":1}\n\n", wantEvents: []string{"step"}, wantError: "stream ended without result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, tc.stream)
			}))
			defer srv.Close()
			client := NewClient(srv.URL)
			var events []string
			onStep := func(Step) { events = append(events, "step") }
			var ins Insight
			var err error
			if tc.callback {
				ins, err = client.Insight(t.Context(), InsightRequest{}, onStep, nil, func(InsightSection) { events = append(events, "section") })
			} else {
				// Существующие вызовы с тремя аргументами продолжают компилироваться и работать.
				ins, err = client.Insight(t.Context(), InsightRequest{}, onStep)
			}
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("err = %v, want %q", err, tc.wantError)
				}
			} else if err != nil || ins.Headline != tc.wantHeadline {
				t.Fatalf("insight = %+v, err %v", ins, err)
			}
			if !reflect.DeepEqual(events, tc.wantEvents) {
				t.Errorf("events = %v, want %v", events, tc.wantEvents)
			}
		})
	}
}

func TestTimeoutsFromEnv(t *testing.T) {
	t.Setenv("ML_RANK_TIMEOUT", "")
	t.Setenv("ML_INSIGHT_TIMEOUT", "")
	t.Setenv("ML_CHAT_TIMEOUT", "")
	if got, err := TimeoutsFromEnv(); err != nil || got != DefaultTimeouts() {
		t.Errorf("unset: %+v, %v; want defaults", got, err)
	}

	t.Setenv("ML_RANK_TIMEOUT", "20m")
	t.Setenv("ML_INSIGHT_TIMEOUT", "600s")
	got, err := TimeoutsFromEnv()
	if err != nil || got.Rank != 20*time.Minute || got.Insight != 10*time.Minute || got.Chat != DefaultTimeouts().Chat {
		t.Errorf("set: %+v, %v", got, err)
	}

	// Неверное значение не обнуляет таймаут: остаётся значение по умолчанию, ошибка называет переменную.
	t.Setenv("ML_RANK_TIMEOUT", "15")
	t.Setenv("ML_CHAT_TIMEOUT", "-1m")
	got, err = TimeoutsFromEnv()
	if err == nil || !strings.Contains(err.Error(), "ML_RANK_TIMEOUT") || !strings.Contains(err.Error(), "ML_CHAT_TIMEOUT") {
		t.Errorf("bad values: err %v", err)
	}
	if got.Rank != DefaultTimeouts().Rank || got.Chat != DefaultTimeouts().Chat || got.Insight != 10*time.Minute {
		t.Errorf("bad values: %+v", got)
	}
}
