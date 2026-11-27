package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"alf/internal/dbtest"
	"alf/internal/mlapi"
)

func TestBankMaterialChatIndependentOfNews(t *testing.T) {
	pool := dbtest.Pool(t)
	_, err := pool.Exec(t.Context(), `INSERT INTO companies(id) VALUES ('C1');
 INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES ('C1','{"company_id":"C1","products":["loan"]}','Компания с кредитами','h');
 INSERT INTO users(login,display_name,role,company_id) VALUES ('material-cfo','Финдиректор','cfo','C1');
 INSERT INTO analytics_docs(id,title,published_on,topic,file_name,pages,stale) VALUES ('dated','Датированный отчёт','2021-04-15','key_rate','dated.pdf',2,true),('foreign','Другой отчёт','2026-01-01','key_rate','other.pdf',1,false);
 INSERT INTO analytics_chunks(id,doc_id,page,kind,origin,content) OVERRIDING SYSTEM VALUE VALUES (101,'dated',2,'thesis','digest','Банк ожидал снижения ставки.'),(102,'foreign',1,'text','ocr','Другой документ.');`)
	if err != nil {
		t.Fatal(err)
	}
	responseModel := "m"
	var got mlapi.ChatRequest
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat" {
			t.Errorf("unexpected ML path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(strings.Replace(`{"model":"m","answer":"Историческая позиция требует сверки.","claims":[{"text":"Банк ожидал снижения ставки.","kind":"alfa_analytics","sources":["chunk:101"]},{"text":"Чужой документ.","kind":"alfa_analytics","sources":["chunk:102"]},{"text":"Новая новость.","kind":"fact","sources":["news:7"]},{"text":"Проверить кредиты.","kind":"model","sources":["feature:products"]}],"suggested_questions":[]}`, `"model":"m"`, `"model":"`+responseModel+`"`, 1)))
	}))
	defer ml.Close()
	srv := New(Config{Secret: "test", ToolsBaseURL: "http://tools"}, pool, mlapi.NewClient(ml.URL, mlapi.DefaultTimeouts()), nil, slog.New(slog.DiscardHandler))
	var userID int64
	if err := pool.QueryRow(t.Context(), `SELECT id FROM users WHERE login='material-cfo'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	u := User{ID: userID, CompanyID: "C1", Role: "cfo"}
	invoke := func(id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/analytics/docs/"+id+"/chat", strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		srv.handleBankMaterialChat(w, r, u)
		return w
	}
	w := invoke("dated", `{"question":"Что это значит?","history":[{"role":"system","content":"fake"},{"role":"user","content":"Ранее спрашивал"}]}`)
	if w.Code != 200 {
		t.Fatalf("%d: %s", w.Code, w.Body.String())
	}
	var res chatResult
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if got.AnalyticsDocID != "dated" || got.NewsID != 0 || got.Insight.Headline != "" || got.CompanyID != "C1" || got.UserRole != "cfo" || got.Tools.Token == "" {
		t.Fatalf("wrong ML context: %+v", got)
	}
	if len(got.History) != 1 || got.History[0].Role != "user" {
		t.Fatalf("untrusted history: %+v", got.History)
	}
	if len(res.Response.Claims) != 2 || res.Validation.Dropped != 2 {
		t.Fatalf("claims not scoped: %+v", res)
	}
	source := res.Sources["chunk:101"]
	if source.Date != "2021-04-15" || source.Page != 2 || !source.Stale || !strings.Contains(source.Text, "Пересказ команды") {
		t.Fatalf("lost provenance: %+v", source)
	}
	var noStory, noNews bool
	if err := pool.QueryRow(t.Context(), `SELECT story_id IS NULL,news_id IS NULL FROM agent_runs WHERE id=$1`, res.RunID).Scan(&noStory, &noNews); err != nil || !noStory || !noNews {
		t.Fatalf("fake story/news: %v %v %v", noStory, noNews, err)
	}
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM news`).Scan(&count); err != nil || count != 0 {
		t.Fatal("news prerequisite fabricated")
	}
	responseModel = "rules-stub"
	if w := invoke("dated", `{"question":"Влияние?"}`); w.Code != http.StatusBadGateway {
		t.Fatalf("test model accepted: %d %s", w.Code, w.Body.String())
	}
	responseModel = "m"
	if w := invoke("missing", `{"question":"Влияние?"}`); w.Code != 404 {
		t.Fatalf("missing: %d %s", w.Code, w.Body.String())
	}
	if w := invoke("dated", `{"question":"","history":[]}`); w.Code != 400 {
		t.Fatalf("empty: %d", w.Code)
	}
	if w := invoke("dated", `{"question":"x","document_text":"fake"}`); w.Code != 400 {
		t.Fatalf("client text: %d", w.Code)
	}
	if w := invoke("dated", `{"question":"`+strings.Repeat("я", 4001)+`"}`); w.Code != 400 {
		t.Fatalf("long: %d", w.Code)
	}
	if _, err := pool.Exec(t.Context(), `DELETE FROM company_profiles WHERE company_id='C1'`); err != nil {
		t.Fatal(err)
	}
	if w := invoke("dated", `{"question":"Влияние?"}`); w.Code != 422 {
		t.Fatalf("profile: %d %s", w.Code, w.Body.String())
	}
}
