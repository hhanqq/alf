package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"alf/internal/demo"
	"golang.org/x/crypto/bcrypt"
)

func TestPublicChatUsesOnlyPreparedReports(t *testing.T) {
	f := newFixture(t)
	h := f.srv.Handler()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO users(login,display_name,role,company_id,password_hash)
		VALUES ($1,'Участник','cfo','C1',$3),($2,'Жюри','cfo','C1',$3)`,
		demo.PublicLogin, demo.BankLogin, string(hash)); err != nil {
		t.Fatal(err)
	}

	login := func(login, requested, mode string) *http.Cookie {
		t.Helper()
		body, err := json.Marshal(map[string]string{"login": login, "password": "test-password", "mode": requested})
		if err != nil {
			t.Fatal(err)
		}
		code, raw, cookie := sessionRequest(t, h, "POST", "/api/session", string(body), nil)
		var u User
		if code != 200 || json.Unmarshal([]byte(raw), &u) != nil || u.Mode != mode || u.Viewer != (login == demo.PublicLogin) || cookie == nil {
			t.Fatalf("login %s: %d %s", login, code, raw)
		}
		if !u.RoleSelected {
			code, raw, cookie = sessionRequest(t, h, "POST", "/api/session/role", `{"role":"cfo"}`, cookie)
			if code != 200 || cookie == nil {
				t.Fatalf("role %s: %d %s", login, code, raw)
			}
		}
		return cookie
	}

	viewer := login(demo.PublicLogin, modeLive, modeSaved)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/feed"}, {"GET", "/api/insights/1"}, {"POST", "/api/stories/1/insight"},
		{"POST", "/api/home/prepare"}, {"PUT", "/api/background-work"},
		{"POST", "/api/session/mode"}, {"POST", "/api/conversations/1/messages"},
		{"PUT", "/api/subscriptions/email"},
	} {
		if code, raw := call(t, h, route.method, route.path, "", "{}", viewer); code != http.StatusForbidden {
			t.Errorf("viewer %s %s: %d %s", route.method, route.path, code, raw)
		}
	}

	const chat = "/api/public/chat"
	const question = `{"question":"Что известно об объёме закупок?"}`
	if code, raw := call(t, h, "POST", chat, "", question, viewer); code != http.StatusServiceUnavailable {
		t.Fatalf("chat before publication: %d %s", code, raw)
	}

	cutoff := time.Date(2026, time.November, 29, 11, 13, 0, 0, time.FixedZone("MSK", 3*60*60))
	f.srv.cfg.PublicDemoSnapshotAt = cutoff.Format(time.RFC3339)
	included := cutoff.Add(-7 * 24 * time.Hour)
	october := time.Date(2026, time.October, 31, 23, 59, 0, 0, cutoff.Location())
	const readyPayload = `{"what_happened":[{"text":"Объём закупок вырос"}]}`
	const legacyPayload = `{"what_happened":[{"text":"Космонавтика","evidence":{"source_id":"demo"}}]}`
	reports := []struct {
		company, role, model, title string
		published, created          time.Time
		payload                     string
	}{
		{"C1", "cfo", "deepseek/test", "Готовый разбор", included, included, readyPayload},
		{"C1", "cfo", "deepseek/test", "Архивный разбор с тестовой меткой", included, included, legacyPayload},
		{"C1", "cfo", "deepseek/test", "Новый разбор жюри", included, cutoff.Add(time.Minute), readyPayload},
		{"C1", "cfo", "deepseek/test", "Ноябрьская публикация за пределами недели", included.Add(-time.Second), included, readyPayload},
		{"C1", "cfo", "deepseek/test", "Октябрьский набор", october, october, readyPayload},
		{"C2", "cfo", "deepseek/test", "Чужая компания", included, included, readyPayload},
		{"C1", "ceo", "deepseek/test", "Другая роль", included, included, readyPayload},
		{"C1", "cfo", "rules-stub", "Заглушка", included, included, readyPayload},
	}
	for _, report := range reports {
		p := addResearchPublication(t, f, "rbc", report.title)
		if _, err := f.pool.Exec(t.Context(), `UPDATE news SET fetched_at=$2,published_at=$2 WHERE id=$1`, p.news, report.published); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(t.Context(), `
			WITH run AS (
				INSERT INTO agent_runs(company_id,user_role,story_id,news_id,kind)
				VALUES($1,$2,$3,$4,'insight') RETURNING id
			)
			INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version,created_at,agent_run_id)
			SELECT $1,$2,$3,'h1',$7::jsonb,$5,'test-prompt',$6,id FROM run`,
			report.company, report.role, p.story, p.news, report.model, report.created, report.payload); err != nil {
			t.Fatal(err)
		}
	}

	code, raw := call(t, h, "POST", chat, "", question, viewer)
	var result struct {
		Excerpts []publicChatExcerpt
		Matched  bool
	}
	if code != 200 || json.Unmarshal([]byte(raw), &result) != nil || !result.Matched || len(result.Excerpts) != 1 ||
		result.Excerpts[0].Kind != "insight" ||
		result.Excerpts[0].Title != "Готовый разбор" || result.Excerpts[0].Text != "Объём закупок вырос" ||
		result.Excerpts[0].URL == "" {
		t.Fatalf("viewer chat: %d %s", code, raw)
	}
	if code, raw := call(t, h, "POST", chat, "", `{"question":"космонавтика"}`, viewer); code != 200 ||
		json.Unmarshal([]byte(raw), &result) != nil || result.Matched || len(result.Excerpts) != 1 ||
		result.Excerpts[0].Title != "Готовый разбор" {
		t.Fatalf("viewer chat without a match: %d %s", code, raw)
	}

	jury := login(demo.BankLogin, modeSaved, modeLive)
	if code, raw := call(t, h, "PUT", "/api/background-work", "", `{"enabled":true}`, jury); code != 200 {
		t.Fatalf("jury background toggle: %d %s", code, raw)
	}
}

func TestPublicChatReadsWeeklyFeedWithoutGeneratingReports(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cutoff := time.Now().UTC().Truncate(time.Second)
	windowStart := cutoff.Add(-7 * 24 * time.Hour)
	recent := cutoff.Add(-time.Hour)
	p := addResearchPublication(t, f, "rbc", "Обновление тарифов на железной дороге")
	if _, err := f.pool.Exec(ctx, `UPDATE news SET published_at=$2,fetched_at=$2 WHERE id=$1`, p.news, recent); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown,created_at)
		VALUES('C1','cfo',$1,$2,0.7,'{}',$3)`, p.story, p.news, recent); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO impact_assessments(company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload,created_at)
		SELECT 'C1','cfo','h1',$1,n.id,`+assessmentNewsHashSQL+`,$3,'deepseek/production',
			'{"reason":"Рост тарифов увеличит расходы","relation_status":"confirmed"}',$4 FROM news n WHERE n.id=$2`,
		p.story, p.news, assessmentVersion, recent); err != nil {
		t.Fatal(err)
	}

	// A publication selected in a private research workspace must not be
	// exposed in either the scoped or general public selection.
	private := addResearchPublication(t, f, "web", "Космонавтика")
	if _, err := f.pool.Exec(ctx, `UPDATE news SET published_at=$2,fetched_at=$2,content_origin='web' WHERE id=$1`, private.news, recent); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown,created_at,selected)
		VALUES('C1','cfo',$1,$2,0.8,'{}',$3,true)`, private.story, private.news, recent); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		company, role, question, kind string
		matched                       bool
	}{
		{"C1", "cfo", "тарифы", "assessment", true},
		{"C1", "cfo", "космонавтика", "assessment", false},
		{"C2", "cfo", "тарифы", "general_publication", true},
		{"C1", "ceo", "космонавтика", "general_publication", false},
	} {
		items, err := f.srv.publicChatSearch(ctx, User{CompanyID: tc.company, Role: tc.role}, windowStart, cutoff, tc.question)
		if err != nil || len(items) != 1 ||
			items[0].Title != "Обновление тарифов на железной дороге" || items[0].Kind != tc.kind || items[0].matched != tc.matched {
			t.Fatalf("%+v: items=%+v err=%v", tc, items, err)
		}
		if tc.kind == "general_publication" && items[0].Text == "Рост тарифов увеличит расходы" {
			t.Fatal("general publication exposed another company or role's assessment")
		}
	}

	// Keep the original source useful if a stored assessment fails validation.
	if _, err := f.pool.Exec(ctx, `UPDATE impact_assessments
		SET payload=payload || '{"metadata":{"prompt_version":"rules-stub"}}'::jsonb WHERE story_id=$1`, p.story); err != nil {
		t.Fatal(err)
	}
	items, err := f.srv.publicChatSearch(ctx, User{CompanyID: "C1", Role: "cfo"}, windowStart, cutoff, "тарифы")
	if err != nil || len(items) != 1 || items[0].Kind != "publication" || items[0].Text == "Рост тарифов увеличит расходы" {
		t.Fatalf("public source fallback: items=%+v err=%v", items, err)
	}
}
