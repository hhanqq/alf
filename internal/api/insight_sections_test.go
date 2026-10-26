package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"alf/internal/mlapi"
)

func TestPrimaryNewsClaims(t *testing.T) {
	valid := mlapi.Claim{Text: "  Факт из основной новости  ", Kind: mlapi.KindFact, Sources: []string{"news:7"}}
	for _, tc := range []struct {
		name    string
		section string
		newsID  int64
		claim   mlapi.Claim
		want    bool
	}{
		{"primary fact", "what_happened", 7, valid, true},
		{"unsupported section", "why_it_matters", 7, valid, false},
		{"missing primary", "what_happened", 0, valid, false},
		{"foreign news", "what_happened", 8, valid, false},
		{"mixed foreign news", "what_happened", 7, mlapi.Claim{Text: "Факт", Kind: "fact", Sources: []string{"news:7", "news:8"}}, false},
		{"mixed company feature", "what_happened", 7, mlapi.Claim{Text: "Факт", Kind: "fact", Sources: []string{"news:7", "feature:profile"}}, false},
		{"bank material", "what_happened", 7, mlapi.Claim{Text: "Факт", Kind: "fact", Sources: []string{"chunk:7"}}, false},
		{"model claim", "what_happened", 7, mlapi.Claim{Text: "Вывод", Kind: "model", Sources: []string{"news:7"}}, false},
		{"analytics claim", "what_happened", 7, mlapi.Claim{Text: "Позиция", Kind: "alfa_analytics", Sources: []string{"news:7"}}, false},
		{"blank text", "what_happened", 7, mlapi.Claim{Text: " \n\t ", Kind: "fact", Sources: []string{"news:7"}}, false},
		{"missing sources", "what_happened", 7, mlapi.Claim{Text: "Факт", Kind: "fact"}, false},
		{"noncanonical primary ref", "what_happened", 7, mlapi.Claim{Text: "Факт", Kind: "fact", Sources: []string{"news:007"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section := mlapi.InsightSection{Section: tc.section, Claims: []mlapi.Claim{tc.claim}}
			got := primaryNewsClaims(section, tc.newsID)
			if (len(got) == 1) != tc.want {
				t.Fatalf("claims = %+v, want accepted %v", got, tc.want)
			}
			if tc.want && got[0].Text != "Факт из основной новости" {
				t.Errorf("text was not trimmed: %q", got[0].Text)
			}
			if !tc.want {
				// Отклонённый блок даже не обращается к БД и не появляется в liveRun.
				run := newLiveRun()
				if err := (&Server{}).publishInsightSection(t.Context(), run, runKey{storyID: 1}, User{}, tc.newsID, section); err != nil || len(run.events) != 0 || run.done {
					t.Fatalf("rejected section published: events %+v, done %v, err %v", run.events, run.done, err)
				}
			}
		})
	}
}

func TestInsightSectionRequiresResolvedPrimarySource(t *testing.T) {
	section := mlapi.InsightSection{Section: "what_happened", Claims: []mlapi.Claim{{Text: "Факт", Kind: "fact", Sources: []string{"news:7"}}}}
	ins := mlapi.Insight{WhatHappened: primaryNewsClaims(section, 7)}
	v := filterClaims(&ins, map[string]Source{"news:8": {Ref: "news:8", Kind: "news"}})
	if len(ins.WhatHappened) != 0 || v.Dropped != 1 {
		t.Fatalf("unknown primary source survived: %+v, validation %+v", ins.WhatHappened, v)
	}
}

func TestLiveRunReplaysSectionBeforeFinal(t *testing.T) {
	run := newLiveRun()
	run.publish("run", map[string]int64{"run_id": 1})
	section := map[string]any{"story_id": int64(1), "section": "what_happened", "claims": []mlapi.Claim{{Text: "Факт", Kind: "fact", Sources: []string{"news:7"}}}}
	run.publish("section", section)
	if run.done {
		t.Fatal("partial section finished the run")
	}
	ctx, cancel := context.WithCancel(t.Context())
	var names []string
	run.follow(ctx, func(name string, data any) {
		names = append(names, name)
		if name == "section" {
			if !reflect.DeepEqual(data, section) {
				t.Errorf("replayed section = %+v", data)
			}
			cancel()
		}
	})
	if strings.Join(names, ",") != "run,section" {
		t.Fatalf("active late follower received %v", names)
	}
	run.finish("done", map[string]int64{"insight_id": 2})
	names = nil
	run.follow(t.Context(), func(name string, _ any) { names = append(names, name) })
	if strings.Join(names, ",") != "run,section,done" {
		t.Fatalf("finished late follower received %v", names)
	}
}

// При TEST_DATABASE_URL тест использует только отдельную alf_test_* БД через существующий fixture.
func TestInsightRunPublishesValidatedSectionBeforeFinal(t *testing.T) {
	f := newInsightFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	release := make(chan struct{})
	releaseFinal := sync.OnceFunc(func() { close(release) })
	mlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: section\ndata: {\"section\":\"what_happened\",\"claims\":[{\"text\":\"Чужой факт\",\"kind\":\"fact\",\"sources\":[\"news:8\"]},{\"text\":\"Факт\",\"kind\":\"fact\",\"sources\":[\"news:7\"]}],\"sources\":{\"news:7\":{\"title\":\"Подмена ML\"}}}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
			fmt.Fprint(w, "event: insight\ndata: {\"headline\":\"Итог\",\"what_happened\":[{\"text\":\"Факт\",\"kind\":\"fact\",\"sources\":[\"news:7\"]}],\"model\":\"test\",\"prompt_version\":\"v1\"}\n\n")
		case <-r.Context().Done():
		}
	}))
	defer mlSrv.Close()
	defer releaseFinal()
	f.srv.ml = mlapi.NewClient(mlSrv.URL)
	run := newLiveRun()
	finished := make(chan struct{})
	go func() {
		f.srv.runInsight(run, runKey{storyID: 1, profileHash: "h1", role: "cfo"}, f.user, 7)
		close(finished)
	}()
	sectionSeen := make(chan map[string]any, 1)
	go run.follow(ctx, func(name string, data any) {
		if name == "section" {
			sectionSeen <- data.(map[string]any)
		}
	})
	select {
	case event := <-sectionSeen:
		claims := event["claims"].([]mlapi.Claim)
		sources := event["sources"].(map[string]Source)
		if event["story_id"] != int64(1) || event["section"] != "what_happened" || len(claims) != 1 || claims[0].Text != "Факт" || len(sources) != 1 || sources["news:7"].Title != "новость" {
			t.Fatalf("section = %+v", event)
		}
	case <-ctx.Done():
		t.Fatal("no validated section before final result")
	}
	var saved, running int
	if err := f.srv.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM insights), (SELECT count(*) FROM agent_runs WHERE status='running')`).Scan(&saved, &running); err != nil || saved != 0 || running != 1 {
		t.Fatalf("partial result persisted or finished: saved %d, running %d, err %v", saved, running, err)
	}
	releaseFinal()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("final insight was not saved")
	}
	if got := f.runs(t); got != "done" {
		t.Errorf("final run status = %q", got)
	}
	var names []string
	run.follow(ctx, func(name string, _ any) { names = append(names, name) })
	if strings.Join(names, ",") != "run,section,done" {
		raw, _ := json.Marshal(names)
		t.Errorf("replay = %s", raw)
	}
}

func TestInsightSectionSkipsWrongStoryAndManualEvent(t *testing.T) {
	f := newInsightFixture(t)
	section := mlapi.InsightSection{Section: "what_happened", Claims: []mlapi.Claim{{Text: "Факт", Kind: "fact", Sources: []string{"news:7"}}}}
	run := newLiveRun()
	if err := f.srv.publishInsightSection(t.Context(), run, runKey{storyID: 2}, f.user, 7, section); err != nil || len(run.events) != 0 {
		t.Fatalf("wrong story published: %+v, err %v", run.events, err)
	}
	if _, err := f.srv.db.Exec(t.Context(), `INSERT INTO manual_events(story_id,news_id,company_id,user_role,created_by,request_id)
		VALUES(1,7,'C1','cfo',$1,'test-section-manual')`, f.user.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.srv.publishInsightSection(t.Context(), run, runKey{storyID: 1}, f.user, 7, section); err != nil || len(run.events) != 0 {
		t.Fatalf("manual event published: %+v, err %v", run.events, err)
	}
}
