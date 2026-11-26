package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func TestResearchArticlesOnlyReturnPublicShortlist(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	h := f.srv.ToolsHandler()
	token := f.srv.runToken(researchRun(t, f, "running"))
	pub := addResearchPublication(t, f, "rbc", "Текст публикации")
	other := addResearchPublication(t, f, "demo", "Закрытый материал")
	if _, err := f.pool.Exec(ctx, `UPDATE news SET body=repeat('я',6001),content_scope='full' WHERE id=$1`, pub.news); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("research_articles?id=%d&id=%d", pub.news, other.news)
	code, raw := toolGet(t, h, token, path)
	var articles []researchArticle
	mustDecode(t, []byte(raw), &articles)
	if code != http.StatusOK || len(articles) != 1 || articles[0].ID != pub.news || articles[0].StoryID != pub.story ||
		articles[0].Text != strings.Repeat("я", 6000) || !articles[0].Truncated || articles[0].ContentScope != "full" {
		t.Fatalf("unexpected candidate text or scope (status %d, rows %d)", code, len(articles))
	}
	for _, invalid := range []string{"research_articles", "research_articles?id=-2", "research_articles?id=1&id=2&id=3&id=4&id=5&id=6"} {
		if code, _ := toolGet(t, h, token, invalid); code != http.StatusBadRequest {
			t.Errorf("%s: status %d", invalid, code)
		}
	}
	if code, _ := toolGet(t, h, f.srv.runToken(f.run), path); code != http.StatusForbidden {
		t.Errorf("non-research run: status %d", code)
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO news(source_id,url,title,story_id,published_at)
		SELECT 'rbc','https://example.com/newer/' || i,'Более свежий материал',$1,now() + interval '1 day'
		FROM generate_series(1,500) i`, pub.story)
	if err != nil {
		t.Fatal(err)
	}
	code, raw = toolGet(t, h, token, path)
	mustDecode(t, []byte(raw), &articles)
	if code != http.StatusOK || len(articles) != 0 {
		t.Fatalf("out-of-window or synthetic article returned: %d rows %d", code, len(articles))
	}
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
	tools := newMLTestServer(f.srv.ToolsHandler())
	defer tools.Close()
	f.srv.cfg.ToolsBaseURL = tools.URL + "/internal/tools"
	var researchCalls atomic.Int32
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		json.NewEncoder(w).Encode(mlapi.ResearchResponse{Model: "test-model", Ambiguous: true, Matches: []mlapi.ResearchMatch{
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
	if view.ID <= 0 || !view.Ambiguous || view.SearchScope != "corpus" || view.Status != "ambiguous" || len(view.Matches) != 2 || view.Matches[0].Item.NewsID != first.news {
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
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "test error", 503)
			return
		}
		json.NewEncoder(w).Encode(mlapi.ResearchResponse{Model: "test-model", Matches: []mlapi.ResearchMatch{}, Ambiguous: false})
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
	if len(view.Matches) != 0 || view.ID <= 0 || view.Ambiguous || view.Status != "not_confirmed" {
		t.Fatalf("empty=%+v", view)
	}
	code, raw = call(t, f.srv.Handler(), "POST", "/api/news/research", "", body, cookie)
	if code != 200 || calls.Load() != 2 {
		t.Fatalf("cached empty=%d calls%d %s", code, calls.Load(), raw)
	}
}

func TestResearchFilteredCandidates(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	a := addResearchPublication(t, f, "rbc", "Основная публикация")
	b := addResearchPublication(t, f, "interfax", "Связанная публикация")
	response := mlapi.ResearchResponse{Model: "test-model", Outcome: "confirmed", Matches: []mlapi.ResearchMatch{
		{NewsID: a.news, StoryID: a.story, Score: .95}, {NewsID: b.news, StoryID: b.story, Score: .8},
	}}
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ResearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		result := response
		if req.Query == "Совпадение только в вебе" {
			result.WebCandidates = []mlapi.WebCandidate{{URL: "https://example.com/absent", Verdict: "match"}}
		}
		json.NewEncoder(w).Encode(result)
	}))
	defer ml.Close()
	f.srv.ml = mlapi.NewClient(ml.URL)
	h, owner := f.srv.Handler(), sessionFor(f, "c1_cfo")
	read := func(method, path, body string) researchView {
		t.Helper()
		code, raw := call(t, h, method, path, "", body, owner)
		if code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, code, raw)
		}
		var v researchView
		mustDecode(t, []byte(raw), &v)
		return v
	}
	path := "/api/news/research"
	withLostWeb := read("POST", path, `{"query":"Совпадение только в вебе","request_id":"filtered-web"}`)
	if withLostWeb.Status != "ambiguous" || !withLostWeb.Ambiguous {
		t.Fatalf("removed web match promoted an RSS candidate: %+v", withLostWeb)
	}
	v := read("POST", path, `{"query":"Совпадение в корпусе","request_id":"filtered-rss"}`)
	if v.Status != "ready" || v.Outcome != "confirmed" {
		t.Fatalf("initial search: %+v", v)
	}
	for i, id := range []int64{a.news, b.news} {
		if _, err := f.pool.Exec(ctx, `UPDATE news SET story_id=NULL WHERE id=$1`, id); err != nil {
			t.Fatal(err)
		}
		state := read("GET", fmt.Sprintf("%s/%d", path, v.ID), "")
		if i == 0 && (state.Status != "ambiguous" || !state.Ambiguous || len(state.Matches) != 1 || state.Matches[0].Item.NewsID != b.news) {
			t.Fatalf("remaining candidate should require a choice: %+v", state)
		}
		if i == 1 && (state.Status != "not_confirmed" || len(state.Matches) != 0) {
			t.Fatalf("all candidates disappeared: %+v", state)
		}
	}
}

func TestResearchMLTimeout(t *testing.T) {
	f := newFixture(t)
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ResearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		<-r.Context().Done()
	}))
	defer ml.Close()
	timeouts := mlapi.DefaultTimeouts()
	timeouts.Research = 100 * time.Millisecond
	f.srv.ml = mlapi.NewClient(ml.URL, timeouts)
	h, owner := f.srv.Handler(), sessionFor(f, "c1_cfo")
	code, raw := call(t, h, "POST", "/api/news/research", "", `{"query":"Новость о банковских платежах","request_id":"deadline-1"}`, owner)
	var failure struct {
		researchView
		Error string
	}
	mustDecode(t, []byte(raw), &failure)
	if code != http.StatusBadGateway || failure.ID == 0 || failure.Status != "error" || failure.ErrorReason != "timeout" || failure.Error != researchErrors["timeout"] {
		t.Fatalf("timed out POST: %d %s", code, raw)
	}
	code, raw = call(t, h, "GET", fmt.Sprintf("/api/news/research/%d", failure.ID), "", "", owner)
	var polled researchView
	mustDecode(t, []byte(raw), &polled)
	if code != http.StatusOK || polled.Status != failure.Status || polled.ErrorReason != failure.ErrorReason || polled.ErrorMessage != failure.Error {
		t.Fatalf("poll after timeout: %d %s", code, raw)
	}
	var finished bool
	mustScan(t, f.pool.QueryRow(t.Context(), `SELECT ar.status='failed' AND ar.finished_at IS NOT NULL
		FROM agent_runs ar JOIN research_sessions s ON s.run_id=ar.id WHERE s.id=$1 AND s.request_id='deadline-1'`, failure.ID), &finished)
	if !finished {
		t.Fatal("timed out research run was not closed")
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
			ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(mlapi.ResearchResponse{Model: "test-model", Matches: test.matches, Ambiguous: test.ambiguous})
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
			if view.Status != "ambiguous" || !view.Ambiguous || len(view.Matches) != test.wantCount {
				t.Fatalf("unexpected result %+v", view)
			}
		})
	}
}

// Публикация RSS, которую pipeline отсеял или не смог разметить, сюжета не получит: выбор из веб-поиска
// открывает ей отдельный сюжет. Ждать приходится только публикации в очереди разметки.
func TestSelectWebCandidateWithoutStory(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	ids := map[string]int64{}
	for _, status := range []string{"skipped", "failed", "new"} {
		var id int64
		err := f.pool.QueryRow(ctx, `INSERT INTO news(source_id,url,title,status) VALUES('rbc',$1,$2,$3) RETURNING id`,
			"https://example.com/"+status, "Публикация "+status, status).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids[status] = id
	}
	candidates := `[{"url":"http://www.example.com/skipped/","title":"Отсеянная","verdict":"match"},
		{"url":"https://example.com/failed","title":"Сбой разметки","verdict":"match"},
		{"url":"https://example.com/new","title":"В очереди","verdict":"match"}]`
	var researchID int64
	err := f.pool.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,request_id,query,status,search_scope,web_candidates,created_by)
		VALUES('C1','cfo','no-story-1','Описание отсеянной публикации','ready','web',$1,(SELECT id FROM users WHERE login = 'c1_cfo'))
		RETURNING id`, candidates).Scan(&researchID)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/news/research/%d/select", researchID)
	for i, status := range []string{"skipped", "failed"} {
		code, raw := call(t, f.srv.Handler(), "POST", path, "", fmt.Sprintf(`{"candidate":%d}`, i), cookie)
		var selected struct{ Item feedItem }
		if code != 200 || json.Unmarshal([]byte(raw), &selected) != nil || selected.Item.NewsID != ids[status] || selected.Item.StoryID == 0 {
			t.Fatalf("%s: %d %s", status, code, raw)
		}
		var story int64
		var newsStatus string
		f.pool.QueryRow(ctx, `SELECT coalesce(story_id,0),status FROM news WHERE id=$1`, ids[status]).Scan(&story, &newsStatus)
		if story != selected.Item.StoryID || newsStatus != status {
			t.Fatalf("%s: story %d, status %s", status, story, newsStatus)
		}
	}
	if code, raw := call(t, f.srv.Handler(), "POST", path, "", `{"candidate":2}`, cookie); code != http.StatusConflict {
		t.Fatalf("queued: %d %s", code, raw)
	}
	var total int
	f.pool.QueryRow(ctx, `SELECT count(*) FROM news WHERE url LIKE '%example.com%'`).Scan(&total)
	if total != 3 {
		t.Fatalf("news rows %d", total)
	}
}

func sessionFor(f fixture, login string) *http.Cookie {
	return &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, login)}
}

// researchMLServer — ML поиска публикаций: отвечает одним уверенным совпадением match. Запрос, в описании которого
// есть «долгий», ждёт закрытия release (или отключения backend) и сигналит в started.
func researchMLServer(t *testing.T, match mlapi.ResearchMatch, calls *atomic.Int32, started, release chan struct{}) *httptest.Server {
	t.Helper()
	srv := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req mlapi.ResearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if strings.Contains(req.Query, "долгий") {
			started <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		json.NewEncoder(w).Encode(mlapi.ResearchResponse{Model: "test-model", Matches: []mlapi.ResearchMatch{match}}) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Поиск публикаций принадлежит пользователю: коллега той же компании и роли и пользователь другой компании
// его не открывают и не выбирают из него; неверный id — 400.
func TestResearchIsolation(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	h := f.srv.Handler()
	pub := addResearchPublication(t, f, "rbc", "Банки изменили условия проверки платежей")
	if _, err := f.pool.Exec(ctx, `INSERT INTO users(login,display_name,role,company_id) VALUES
		('c1_colleague','Финдиректор 2','cfo','C1'),('c2_cfo','CFO','cfo','C2')`); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	f.srv.ml = mlapi.NewClient(researchMLServer(t, mlapi.ResearchMatch{NewsID: pub.news, StoryID: pub.story, Score: .95}, &calls, nil, nil).URL)
	owner := sessionFor(f, "c1_cfo")
	code, raw := call(t, h, "POST", "/api/news/research", "", `{"query":"Помню новость о проверке банковских платежей","request_id":"isolation-1"}`, owner)
	var view researchView
	if code != http.StatusOK || json.Unmarshal([]byte(raw), &view) != nil || view.Status != "ready" || len(view.Matches) != 1 {
		t.Fatalf("research: %d %s", code, raw)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE research_sessions SET web_candidates='[{"url":"https://example.com/web","title":"Веб","verdict":"match"}]' WHERE id=$1`, view.ID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/news/research/%d", view.ID)
	if code, raw := call(t, h, "GET", path, "", "", owner); code != http.StatusOK {
		t.Fatalf("owner: %d %s", code, raw)
	}
	for _, login := range []string{"c1_colleague", "c2_cfo"} {
		other := sessionFor(f, login)
		if code, raw := call(t, h, "GET", path, "", "", other); code != http.StatusNotFound {
			t.Errorf("%s opened another user's search: %d %s", login, code, raw)
		}
		for _, body := range []string{fmt.Sprintf(`{"story_id":%d}`, pub.story), `{"candidate":0}`} {
			if code, raw := call(t, h, "POST", path+"/select", "", body, other); code != http.StatusNotFound {
				t.Errorf("%s selected %s from another user's search: %d %s", login, body, code, raw)
			}
		}
	}
	var feed, news int
	var selected *int64
	err := f.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM feed_items WHERE story_id=$1), (SELECT count(*) FROM news WHERE source_id='web'),
		(SELECT selected_story_id FROM research_sessions WHERE id=$2)`, pub.story, view.ID).Scan(&feed, &news, &selected)
	if err != nil || feed != 0 || news != 0 || selected != nil {
		t.Fatalf("foreign selection changed data: feed %d, web news %d, selected %v, err %v", feed, news, selected, err)
	}
	for _, bad := range []string{"/api/news/research/abc", "/api/news/research/0", "/api/news/research/-1"} {
		if code, raw := call(t, h, "GET", bad, "", "", owner); code != http.StatusBadRequest {
			t.Errorf("GET %s: %d %s", bad, code, raw)
		}
		if code, raw := call(t, h, "POST", bad+"/select", "", `{"candidate":0}`, owner); code != http.StatusBadRequest {
			t.Errorf("select %s: %d %s", bad, code, raw)
		}
	}
	if code, raw := call(t, h, "GET", "/api/news/research/999999", "", "", owner); code != http.StatusNotFound {
		t.Errorf("unknown search: %d %s", code, raw)
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("ML called %d times", n)
	}
}

// Повтор того же request_id, пока поиск идёт, — 409 без второго вызова ML. Зависший дольше researchStale или
// прерванный перезапуском поиск показывает причину, а повтор запускает его заново тем же поиском.
func TestResearchInProgressStaleAndRetry(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	h := f.srv.Handler()
	owner := sessionFor(f, "c1_cfo")
	pub := addResearchPublication(t, f, "rbc", "Банки изменили условия проверки платежей")
	var calls atomic.Int32
	started, release := make(chan struct{}, 4), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	f.srv.ml = mlapi.NewClient(researchMLServer(t, mlapi.ResearchMatch{NewsID: pub.news, StoryID: pub.story, Score: .95}, &calls, started, release).URL)
	t.Cleanup(unblock) // выполняется до остановки ML-сервера

	body := `{"query":"Помню долгий поиск новости о проверке платежей","request_id":"in-progress-1"}`
	first := make(chan int, 1)
	go func() {
		code, _ := call(t, h, "POST", "/api/news/research", "", body, owner)
		first <- code
	}()
	receive(t, started, "research ML call")
	code, raw := call(t, h, "POST", "/api/news/research", "", body, owner)
	var pending researchView
	mustDecode(t, []byte(raw), &pending)
	if code != http.StatusOK || pending.ID == 0 || pending.Status != "searching" {
		t.Fatalf("same request while searching: %d %s", code, raw)
	}
	unblock()
	if code := <-first; code != http.StatusOK {
		t.Fatalf("first search: %d", code)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("ML called %d times, want 1", n)
	}

	var ownerID int64
	if err := f.pool.QueryRow(ctx, `SELECT id FROM users WHERE login='c1_cfo'`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	const query = "Описание поиска, который не завершился"
	insert := func(requestID, status, reason, age string) int64 {
		t.Helper()
		var id int64
		err := f.pool.QueryRow(ctx, `INSERT INTO research_sessions(company_id,user_role,created_by,request_id,query,status,error_reason,updated_at)
			VALUES('C1','cfo',$1,$2,$3,$4,nullif($5,''),now()-$6::interval) RETURNING id`, ownerID, requestID, query, status, reason, age).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	sessions := map[string]int64{
		"stale-search-1":       insert("stale-search-1", "searching", "", "5 minutes"),
		"fresh-search-1":       insert("fresh-search-1", "checking", "", "1 minute"),
		"interrupted-search-1": insert("interrupted-search-1", "error", "interrupted", "0"),
	}
	get := func(id int64) researchView {
		t.Helper()
		code, raw := call(t, h, "GET", fmt.Sprintf("/api/news/research/%d", id), "", "", owner)
		var v researchView
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatalf("get %d: %d %s", id, code, raw)
		}
		return v
	}
	if v := get(pending.ID); v.Status != "ready" || len(v.Matches) != 1 {
		t.Fatalf("poll after completion: %+v", v)
	}
	for requestID, want := range map[string]struct{ status, reason string }{
		"stale-search-1": {"error", "timeout"}, "fresh-search-1": {"checking", ""}, "interrupted-search-1": {"error", "interrupted"},
	} {
		v := get(sessions[requestID])
		if v.Status != want.status || v.ErrorReason != want.reason || v.ErrorMessage != researchErrors[want.reason] {
			t.Errorf("%s: %+v, want %+v", requestID, v, want)
		}
	}

	retry := func(requestID string) (int, researchView) {
		t.Helper()
		code, raw := call(t, h, "POST", "/api/news/research", "", fmt.Sprintf(`{"query":%q,"request_id":%q}`, query, requestID), owner)
		var v researchView
		if code == http.StatusOK && json.Unmarshal([]byte(raw), &v) != nil {
			t.Fatalf("retry %s: %s", requestID, raw)
		}
		return code, v
	}
	if code, v := retry("fresh-search-1"); code != http.StatusOK || v.ID != sessions["fresh-search-1"] || v.Status != "checking" {
		t.Errorf("retry of a running search: %d %+v", code, v)
	}
	for _, requestID := range []string{"stale-search-1", "interrupted-search-1"} {
		before := calls.Load()
		code, v := retry(requestID)
		if code != http.StatusOK || v.ID != sessions[requestID] || v.Status != "ready" || v.ErrorReason != "" || len(v.Matches) != 1 || calls.Load() != before+1 {
			t.Fatalf("retry %s: %d %+v, ML calls %d -> %d", requestID, code, v, before, calls.Load())
		}
		var runStatus string
		err := f.pool.QueryRow(ctx, `SELECT ar.status FROM research_sessions r JOIN agent_runs ar ON ar.id=r.run_id
			WHERE r.id=$1 AND ar.kind='research'`, v.ID).Scan(&runStatus)
		if err != nil || runStatus != "done" {
			t.Errorf("retry %s run: %q %v", requestID, runStatus, err)
		}
	}
}

// Тот же request_id у коллеги той же компании и роли — его собственный поиск: поиски разделены по пользователю.
func TestResearchRequestIDPerUser(t *testing.T) {
	f := newFixture(t)
	h := f.srv.Handler()
	pub := addResearchPublication(t, f, "rbc", "Банки изменили условия проверки платежей")
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO users(login,display_name,role,company_id) VALUES('c1_colleague','Финдиректор 2','cfo','C1')`); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	f.srv.ml = mlapi.NewClient(researchMLServer(t, mlapi.ResearchMatch{NewsID: pub.news, StoryID: pub.story, Score: .95}, &calls, nil, nil).URL)
	body := `{"query":"Помню новость о проверке банковских платежей","request_id":"shared-request-1"}`
	ids := map[string]int64{}
	for _, login := range []string{"c1_cfo", "c1_colleague"} {
		code, raw := call(t, h, "POST", "/api/news/research", "", body, sessionFor(f, login))
		var v researchView
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &v) != nil || v.Status != "ready" {
			t.Fatalf("%s: %d %s", login, code, raw)
		}
		ids[login] = v.ID
	}
	if ids["c1_cfo"] == ids["c1_colleague"] {
		t.Fatalf("users share search %d", ids["c1_cfo"])
	}
}
