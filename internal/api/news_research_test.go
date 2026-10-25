package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
)

func TestValidateResearchQuery(t *testing.T) {
	for _, test := range []struct {
		name, query, question, id string
		valid                     bool
	}{
		{"query", "Была новость об изменении банковских проверок.", "Что проверить в платежах?", "research-123", true},
		{"short", "Новость", "", "research-123", false},
		{"long", strings.Repeat("я", 4001), "", "research-123", false},
		{"question", "Была новость об изменении банковских проверок.", strings.Repeat("я", 2001), "research-123", false},
		{"id", "Была новость об изменении банковских проверок.", "", "bad/id", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := researchRequest{Query: test.query, Question: test.question, RequestID: test.id}
			if valid := validateResearch(&req) == ""; valid != test.valid {
				t.Fatalf("valid=%v,want%v", valid, test.valid)
			}
		})
	}
}

type researchFixturePublication struct{ news, story int64 }

func addResearchPublication(t *testing.T, f fixture, source, title string) researchFixturePublication {
	t.Helper()
	var p researchFixturePublication
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO stories(title) VALUES($1) RETURNING id`, title).Scan(&p.story); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO news(source_id,url,title,summary,body,story_id,status,published_at) VALUES($1,$2,$3,'Краткое содержание из публикации','Текст реального тестового источника',$4,'matched',now()) RETURNING id`, source, fmt.Sprintf("https://example.com/%s/%d", source, p.story), title, p.story).Scan(&p.news); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResearchPublicCandidatesSelectionAndEvidence(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	first := addResearchPublication(t, f, "rbc", "Банки изменили условия проверки платежей")
	related := addResearchPublication(t, f, "interfax", "Контекст трансграничных расчётов")
	demo := addResearchPublication(t, f, "demo", "Синтетическая новость не должна попасть в поиск")
	manualBody := `{"text":"Секретное описание события пользователя.","request_id":"legacy-manual-1"}`
	code, raw := call(t, f.srv.Handler(), "POST", "/api/manual-events", "", manualBody, cookie)
	if code != 201 {
		t.Fatalf("manual=%d %s", code, raw)
	}
	var private feedItem
	json.Unmarshal([]byte(raw), &private)
	var beforeNews, beforeStories, beforeFeed int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM news`).Scan(&beforeNews)
	f.pool.QueryRow(ctx, `SELECT count(*) FROM stories`).Scan(&beforeStories)
	f.pool.QueryRow(ctx, `SELECT count(*) FROM feed_items`).Scan(&beforeFeed)
	tools := httptest.NewServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	var researchCalls atomic.Int32
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/research" {
			http.NotFound(w, r)
			return
		}
		researchCalls.Add(1)
		var req mlapi.ResearchRequest
		json.NewDecoder(r.Body).Decode(&req)
		request, _ := http.NewRequest("GET", req.Tools.BaseURL+"/news_corpus", nil)
		request.Header.Set("Authorization", "Bearer "+req.Tools.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Error(err)
			http.Error(w, "tools unavailable", 500)
			return
		}
		defer response.Body.Close()
		var corpus mlapi.NewsCorpus
		json.NewDecoder(response.Body).Decode(&corpus)
		if response.StatusCode != 200 || len(corpus.Items) != 2 || corpus.Version == "" {
			t.Errorf("unexpected corpus %d %+v", response.StatusCode, corpus)
		}
		for _, item := range corpus.Items {
			if item.ID == private.NewsID || item.ID == demo.news {
				t.Error("private or demo entered public corpus")
			}
		}
		json.NewEncoder(w).Encode(mlapi.ResearchResponse{Ambiguous: true, Matches: []mlapi.ResearchMatch{
			{NewsID: private.NewsID, StoryID: private.StoryID, Score: .99}, {NewsID: demo.news, StoryID: demo.story, Score: .98},
			{NewsID: 999999, StoryID: 999999, Score: .97}, {NewsID: first.news, StoryID: related.story, Score: .96},
			{NewsID: first.news, StoryID: first.story, Score: .9}, {NewsID: first.news, StoryID: first.story, Score: .8},
			{NewsID: related.news, StoryID: related.story, Score: .7},
		}})
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	body := `{"query":"Помню новость об ужесточении проверок банковских платежей","question":"Что проверить в расчётах?","request_id":"research-public-123"}`
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 {
		t.Fatalf("research=%d %s", code, raw)
	}
	var view researchView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatal(err)
	}
	if view.ID <= 0 || !view.Ambiguous || view.SearchScope != "corpus" || view.Status != "ready" || len(view.Matches) != 2 || view.Matches[0].Item.NewsID != first.news {
		t.Fatalf("view=%+v", view)
	}
	var afterNews, afterStories, afterFeed int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM news`).Scan(&afterNews)
	f.pool.QueryRow(ctx, `SELECT count(*) FROM stories`).Scan(&afterStories)
	f.pool.QueryRow(ctx, `SELECT count(*) FROM feed_items`).Scan(&afterFeed)
	if beforeNews != afterNews || beforeStories != afterStories || beforeFeed != afterFeed {
		t.Fatalf("research fabricated data: news%d/%d stories%d/%d feed%d/%d", beforeNews, afterNews, beforeStories, afterStories, beforeFeed, afterFeed)
	}
	code, retry := call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 || retry != raw || researchCalls.Load() != 1 {
		t.Fatalf("idempotency=%d,calls%d,%s", code, researchCalls.Load(), retry)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", strings.Replace(body, "ужесточении", "смягчении", 1), cookie)
	if code != 409 {
		t.Fatalf("changed request=%d %s", code, raw)
	}
	selectPath := fmt.Sprintf("/api/news/research/%d/select", view.ID)
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", fmt.Sprintf(`{"story_id":%d}`, demo.story), cookie)
	if code != 400 {
		t.Fatalf("forged selection=%d %s", code, raw)
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id) VALUES('research_other_company','CFO','cfo','C2'),('research_other_role','CEO','ceo','C1')`)
	if err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"research_other_company", "research_other_role"} {
		other := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, login)}
		code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", fmt.Sprintf(`{"story_id":%d}`, first.story), other)
		if code != 404 {
			t.Fatalf("%s selected private search %d %s", login, code, raw)
		}
	}
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", fmt.Sprintf(`{"story_id":%d}`, first.story), cookie)
	if code != 200 || !strings.Contains(raw, "Что проверить в расчётах?") {
		t.Fatalf("select=%d %s", code, raw)
	}
	var score float64
	f.pool.QueryRow(ctx, `SELECT score FROM feed_items WHERE company_id='C1' AND user_role='cfo' AND story_id=$1`, first.story).Scan(&score)
	if score != 0 {
		t.Fatalf("fabricated relevance score %v", score)
	}
	_, err = f.pool.Exec(ctx, `UPDATE feed_items SET score=.87,score_breakdown='{"score":0.87,"components":{},"matched":[],"reasons":["original rank"]}' WHERE company_id='C1' AND user_role='cfo' AND story_id=$1`, first.story)
	if err != nil {
		t.Fatal(err)
	}
	code, raw = call(t, f.srv.Handler(), "POST", selectPath, "", fmt.Sprintf(`{"story_id":%d}`, first.story), cookie)
	if code != 200 {
		t.Fatal(raw)
	}
	f.pool.QueryRow(ctx, `SELECT score FROM feed_items WHERE company_id='C1' AND user_role='cfo' AND story_id=$1`, first.story).Scan(&score)
	if score < .86 {
		t.Fatalf("existing rank overwritten %v", score)
	}
	relatedRequest := httptest.NewRequest("GET", "/internal/tools/related_news", nil)
	docs, err := f.srv.toolRelatedNews(relatedRequest, run{CompanyID: "C1", Role: "cfo", StoryID: first.story})
	if err != nil {
		t.Fatal(err)
	}
	items := docs.([]mlapi.ToolNews)
	if len(items) != 1 || items[0].ID != related.news {
		t.Fatalf("related %+v", items)
	}
	docs, err = f.srv.toolRelatedNews(relatedRequest, run{CompanyID: "C1", Role: "ceo", StoryID: first.story})
	if err != nil || len(docs.([]mlapi.ToolNews)) != 0 {
		t.Fatalf("other-role evidence %+v %v", docs, err)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, nil)
	if code != 401 {
		t.Fatalf("anonymous search=%d %s", code, raw)
	}
}

func TestResearchNotFoundAndRetry(t *testing.T) {
	f := newFixture(t)
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	var calls atomic.Int32
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "test error", 503)
			return
		}
		json.NewEncoder(w).Encode(mlapi.ResearchResponse{Matches: []mlapi.ResearchMatch{}, Ambiguous: false})
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	body := `{"query":"Описание новости, которой нет среди подключённых публикаций","request_id":"research-notfound-1"}`
	code, raw := call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 502 {
		t.Fatalf("failure=%d %s", code, raw)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 {
		t.Fatalf("retry=%d %s", code, raw)
	}
	var view researchView
	json.Unmarshal([]byte(raw), &view)
	if len(view.Matches) != 0 || view.ID <= 0 || view.Ambiguous {
		t.Fatalf("empty=%+v", view)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 || calls.Load() != 2 {
		t.Fatalf("cached empty=%d calls%d %s", code, calls.Load(), raw)
	}
}

func TestResearchWeakCandidateAndRemovedPrimaryNeedConfirmation(t *testing.T) {
	f := newFixture(t)
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	first := addResearchPublication(t, f, "rbc", "Банки проверяют сведения о платежах")
	more := []researchFixturePublication{first}
	for i := 0; i < 4; i++ {
		more = append(more, addResearchPublication(t, f, "interfax", fmt.Sprintf("Дополнительная публикация %d", i)))
	}
	for _, test := range []struct {
		name      string
		matches   []mlapi.ResearchMatch
		ambiguous bool
		wantCount int
	}{
		{"weak_single", []mlapi.ResearchMatch{{NewsID: first.news, StoryID: first.story, Score: .8}}, true, 1},
		{"weak_flag_missing", []mlapi.ResearchMatch{{NewsID: first.news, StoryID: first.story, Score: .8}}, false, 1},
		{"removed_primary", []mlapi.ResearchMatch{{NewsID: 99999, StoryID: 99999, Score: 1}, {NewsID: first.news, StoryID: first.story, Score: .9}}, false, 1},
		{"bounded_choices", []mlapi.ResearchMatch{{NewsID: more[0].news, StoryID: more[0].story, Score: .9}, {NewsID: more[1].news, StoryID: more[1].story, Score: .89}, {NewsID: more[2].news, StoryID: more[2].story, Score: .88}, {NewsID: more[3].news, StoryID: more[3].story, Score: .87}}, true, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(mlapi.ResearchResponse{Matches: test.matches, Ambiguous: test.ambiguous})
			}))
			defer ml.Close()
			f.srv.ml = mlapi.NewClient(ml.URL)
			payload := fmt.Sprintf(`{"query":"Описание новости о проверке банковских платежей","request_id":"research-%s"}`, test.name)
			code, raw := call(t, f.srv.Handler(), "POST", "/api/news/research", "", payload, cookie)
			if code != 200 {
				t.Fatalf("status=%d %s", code, raw)
			}
			var view researchView
			json.Unmarshal([]byte(raw), &view)
			if !view.Ambiguous || len(view.Matches) != test.wantCount {
				t.Fatalf("unexpected result %+v", view)
			}
		})
	}
}
