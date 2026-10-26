package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// claimsJSON — n утверждений с источником или без.
func claimsJSON(prefix string, n int, sourced bool) string {
	sources := `[]`
	if sourced {
		sources = `["news:1"]`
	}
	out := make([]string, n)
	for i := range n {
		out[i] = fmt.Sprintf(`{"text": "%s %d", "kind": "model", "sources": %s}`, prefix, i, sources)
	}
	return "[" + strings.Join(out, ",") + "]"
}

func impactPayload(risks, opps int) []byte {
	return []byte(fmt.Sprintf(`{"risks": %s, "opportunities": %s}`, claimsJSON("риск", risks, true), claimsJSON("возможность", opps, true)))
}

// readyEntry — сюжет с готовым разбором модели m.
func readyEntry(model string, payload []byte) backdropEntry {
	e := backdropEntry{NewsID: 1, InsightID: new(int64(1))}
	var ins map[string]any
	if json.Unmarshal(payload, &ins) == nil {
		ins["why_it_matters"] = []any{map[string]any{"text": "Канал влияния на компанию.", "kind": "model", "sources": []string{"news:1", "feature:profile"}}}
		payload, _ = json.Marshal(ins)
	}
	assessImpact(&e, &model, payload, nil, map[string]Source{"news:1": {Ref: "news:1", Kind: "news"}, "feature:profile": {Ref: "feature:profile", Kind: "feature", Text: "Торговля"}})
	return e
}

func TestAssessImpact(t *testing.T) {
	for _, tc := range []struct {
		name         string
		entry        backdropEntry
		state, tone  string
		risks, opps  int
		reasonWanted bool
	}{
		{"only opportunities", readyEntry("m", impactPayload(0, 2)), "ready", "opportunity", 0, 2, false},
		{"only risks", readyEntry("m", impactPayload(1, 0)), "ready", "risk", 1, 0, false},
		{"mixed", readyEntry("m", impactPayload(1, 1)), "ready", "mixed", 1, 1, false},
		{"claim without sources", readyEntry("m", []byte(`{"risks": `+claimsJSON("риск", 1, true)+
			`, "opportunities": `+claimsJSON("возможность", 1, false)+`}`)), "ready", "unknown", 0, 0, true},
		{"invented news reference", readyEntry("m", []byte(`{"risks":[{"text":"риск","sources":["news:999"]}]}`)), "ready", "unknown", 0, 0, true},
		{"partly invented references", readyEntry("m", []byte(`{"risks":[{"text":"риск","sources":["news:1","chunk:999"]}]}`)), "ready", "unknown", 0, 0, true},
		{"foreign counterparty", readyEntry("m", []byte(`{"opportunities":[{"text":"возможность","sources":["counterparty:foreign"]}]}`)), "ready", "unknown", 0, 0, true},
		{"template in payload", readyEntry("m", []byte(`{"model":"fallback", "risks":[{"text":"риск","sources":["news:1"]}]}`)), "template", "unknown", 0, 0, true},
		{"template model", readyEntry("rules-stub", impactPayload(1, 1)), "template", "unknown", 0, 0, true},
		{"empty risks and opportunities", readyEntry("m", impactPayload(0, 0)), "ready", "unknown", 0, 0, true},
		{"broken payload", readyEntry("m", []byte(`{`)), "ready", "unknown", 0, 0, true},
	} {
		e := tc.entry
		if e.State != tc.state || e.Tone != tc.tone || len(e.Risks) != tc.risks || len(e.Opportunities) != tc.opps || (e.Reason != "") != tc.reasonWanted {
			t.Errorf("%s: %+v", tc.name, e)
		}
	}

	for status, want := range map[string]string{"running": "preparing", "failed": "failed", "cancelled": "failed", "done": "missing"} {
		var e backdropEntry
		assessImpact(&e, nil, nil, &status, nil)
		if e.State != want || e.Tone != "unknown" || e.Reason == "" {
			t.Errorf("run %s: %+v", status, e)
		}
	}
	var e backdropEntry
	if assessImpact(&e, nil, nil, nil, nil); e.State != "missing" {
		t.Errorf("no insight, no run: %+v", e)
	}
	e.InsightID = new(int64(1))
	assessImpact(&e, nil, impactPayload(1, 0), nil, map[string]Source{"news:1": {Ref: "news:1"}})
	if e.Tone != "unknown" || e.Reason == "" {
		t.Errorf("missing model must stay unknown: %+v", e)
	}
}

// Больше 100 событий в фоне, хотя GET /api/feed по-прежнему ограничен 100.
// Готовые разборы другой роли и несуществующие основания не дают оценки.
func TestBackdropIncludesEntirePersonalWindow(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
		UPDATE users SET roles = '{cfo,treasurer}' WHERE login = 'c1_cfo';
        UPDATE company_profiles SET features=features||'{"okved_name":"Торговля топливом"}'::jsonb WHERE company_id='C1';
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE
			SELECT g, 'событие ' || g FROM generate_series(101, 225) g;
		INSERT INTO news (id, source_id, url, title, story_id, status, published_at) OVERRIDING SYSTEM VALUE
			SELECT g, 'rbc', 'https://example.test/backdrop-' || g, 'событие ' || g, g, 'matched', now() - interval '1 hour'
			FROM generate_series(101, 225) g;
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			SELECT 'C1', 'cfo', g, g, 0.5, '{}' FROM generate_series(101, 225) g;
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			VALUES ('C1', 'treasurer', 101, 101, 0.5, '{}');
		INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version) VALUES
			('C1', 'cfo', 101, 'h1', '{"risks":[{"text":"риск","sources":["news:101","feature:okved"]}],"opportunities":[{"text":"возможность","sources":["news:101","feature:okved"]}]}', 'm', 'v'),
			('C1', 'cfo', 102, 'h1', '{"risks":[{"text":"выдуманное основание","sources":["news:999999"]}]}', 'm', 'v'),
			('C1', 'cfo', 103, 'h1', '{"risks":[{"text":"риск","sources":["news:103","feature:okved"]}]}', 'm', 'v'),
			('C1', 'cfo', 104, 'h1', '{"risks":[{"text":"чужой контрагент","sources":["counterparty:S2"]}]}', 'm', 'v'),
			('C1', 'treasurer', 101, 'h1', '{"opportunities":[{"text":"возможность казначея","sources":["news:101","feature:okved"]}]}', 'm', 'v');`)
	if err != nil {
		t.Fatal(err)
	}
	seedQuickFixture(t, f, "cfo", 101, "mixed")
	seedQuickFixture(t, f, "cfo", 103, "risk")
	seedQuickFixture(t, f, "treasurer", 101, "opportunity")
	get := func(role string) backdropView {
		t.Helper()
		cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, sessionValue("c1_cfo", role))}
		code, body := call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
		var v backdropView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil {
			t.Fatalf("%s: status %d, body %s", role, code, body)
		}
		return v
	}
	v := get("cfo")
	if v.Total != 125 || len(v.Entries) != 125 || v.Assessed != 2 || v.Risks != 2 || v.Opportunities != 1 || v.Unknown != 123 || v.Tone != "mixed" {
		t.Fatalf("full company/role window: %+v", v)
	}
	for _, e := range v.Entries {
		if (e.StoryID == 102 || e.StoryID == 104) && (e.Tone != "unknown" || len(e.Risks) > 0 || e.Reason == "") {
			t.Errorf("unresolved reference produced an assessment: %+v", e)
		}
	}
	treasurer := get("treasurer")
	if treasurer.Total != 1 || treasurer.Assessed != 1 || treasurer.Risks != 0 || treasurer.Opportunities != 1 || treasurer.Tone != "opportunity" {
		t.Fatalf("role isolation: %+v", treasurer)
	}
}

// Пример из раздела 10.3: 8 событий, 6 оценено, 3 с рисками, 4 с возможностями, 1 смешанный.
func TestSummarizeBackdrop(t *testing.T) {
	var missing backdropEntry
	assessImpact(&missing, nil, nil, nil, nil)
	entries := []backdropEntry{
		readyEntry("m", impactPayload(1, 0)), readyEntry("m", impactPayload(2, 0)),
		readyEntry("m", impactPayload(0, 1)), readyEntry("m", impactPayload(0, 1)), readyEntry("m", impactPayload(0, 3)),
		readyEntry("m", impactPayload(1, 1)),
		missing, readyEntry("rules-stub", impactPayload(1, 0)),
	}
	v := backdropView{Entries: entries}
	summarizeBackdrop(&v)
	if v.Total != 8 || v.Assessed != 6 || v.Risks != 3 || v.Opportunities != 4 || v.Unknown != 2 ||
		v.Tone != "mixed" || v.Label != "Смешанный фон" {
		t.Errorf("spec example: %+v", v)
	}

	for _, tc := range []struct {
		name        string
		entries     []backdropEntry
		tone, label string
	}{
		{"opportunities", entries[2:5], "opportunity", "Есть возможности"},
		{"risks", entries[:2], "risk", "Есть риски"},
		{"risks and opportunities", entries[:6], "mixed", "Смешанный фон"},
		{"nothing assessed", entries[6:], "unknown", "Связь ещё не проверена"},
		{"no events", nil, "unknown", "Пока нет значимых событий"},
	} {
		v := backdropView{Entries: tc.entries}
		summarizeBackdrop(&v)
		if v.Tone != tc.tone || v.Label != tc.label {
			t.Errorf("%s: tone %s, label %s", tc.name, v.Tone, v.Label)
		}
	}
}

// Фон берёт подборку компании и активной роли за период: ручные, будущие, без даты и старше периода события
// не входят, идущий разбор — «готовится», разбор другой роли не подставляется.
func TestBackdropHandler(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, err := f.pool.Exec(ctx, `
		UPDATE users SET roles = '{cfo,treasurer}' WHERE login = 'c1_cfo';
        UPDATE company_profiles SET features=features||'{"okved_name":"Торговля топливом"}'::jsonb WHERE company_id='C1';
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE
			SELECT g, 'сюжет ' || g FROM generate_series(1, 9) g;
		INSERT INTO news (id, source_id, url, title, story_id, status, published_at) OVERRIDING SYSTEM VALUE VALUES
			(1, 'rbc', 'https://example.test/1', 'риск', 1, 'matched', now() - interval '1 hour'),
			(2, 'rbc', 'https://example.test/2', 'возможность', 2, 'matched', now() - interval '2 hours'),
			(3, 'rbc', 'https://example.test/3', 'старая', 3, 'matched', now() - interval '30 hours'),
			(4, 'rbc', 'https://example.test/4', 'ручная', 4, 'matched', now() - interval '1 hour'),
			(5, 'rbc', 'https://example.test/5', 'будущая', 5, 'matched', now() + interval '2 hours'),
			(6, 'rbc', 'https://example.test/6', 'готовится', 6, 'matched', now() - interval '3 hours'),
			(7, 'rbc', 'https://example.test/7', 'чужая роль', 7, 'matched', now() - interval '4 hours'),
			(8, 'rbc', 'https://example.test/8', 'без даты', 8, 'matched', NULL),
			(9, 'demo', 'demo://9', 'синтетическая', 9, 'matched', now() - interval '1 hour');
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			SELECT 'C1', 'cfo', g, g, 0.5, '{}' FROM generate_series(1, 9) g;
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown) VALUES ('C1', 'treasurer', 7, 7, 0.5, '{}');
		INSERT INTO manual_events (story_id, news_id, company_id, user_role, request_id) VALUES (4, 4, 'C1', 'cfo', 'r4');
		INSERT INTO agent_runs (company_id, user_role, story_id, news_id, kind) VALUES ('C1', 'cfo', 6, 6, 'insight');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, ins := range []struct {
		role    string
		story   int
		payload []byte
	}{{"cfo", 1, impactPayload(1, 0)}, {"cfo", 2, impactPayload(0, 1)}, {"cfo", 3, impactPayload(1, 0)}, {"treasurer", 7, impactPayload(1, 0)}} {
		_, err := f.pool.Exec(ctx, `INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version)
			VALUES ('C1', $1, $2, 'h1', $3, 'm', 'v')`, ins.role, ins.story, withRelationPayload(ins.payload, ins.story))
		if err != nil {
			t.Fatal(err)
		}
	}

	seedQuickFixture(t, f, "cfo", 1, "risk")
	seedQuickFixture(t, f, "cfo", 2, "opportunity")
	seedQuickFixture(t, f, "treasurer", 7, "risk")
	get := func(path, role string) backdropView {
		t.Helper()
		cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, sessionValue("c1_cfo", role))}
		code, body := call(t, f.srv.Handler(), "GET", path, "", "", cookie)
		var v backdropView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil {
			t.Fatalf("%s: status %d, body %s", path, code, body)
		}
		return v
	}
	states := func(v backdropView) []string {
		out := []string{}
		for _, e := range v.Entries {
			out = append(out, fmt.Sprintf("%d:%s:%s", e.StoryID, e.State, e.Tone))
		}
		return out
	}

	v := get("/api/backdrop", "cfo")
	want := []string{"1:ready:risk", "2:ready:opportunity", "6:preparing:unknown", "7:missing:unknown"}
	if got := states(v); !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
	if v.PeriodHours != 24 || v.Total != 4 || v.Assessed != 2 || v.Risks != 1 || v.Opportunities != 1 ||
		v.Preparing != 1 || v.Tone != "mixed" || v.Label != "Смешанный фон" {
		t.Errorf("summary = %+v", v)
	}

	if got := states(get("/api/backdrop?hours=48", "cfo")); !slices.Contains(got, "3:ready:risk") || len(got) != 5 {
		t.Errorf("48 hours: %v", got)
	}
	// Активная роль treasurer видит свой разбор сюжета 7, а не разборы финдиректора.
	if got := states(get("/api/backdrop", "treasurer")); !slices.Equal(got, []string{"7:ready:risk"}) {
		t.Errorf("treasurer: %v", got)
	}
}

// Неудавшийся разбор считается в Failed; разбор, сделанный по прежнему профилю компании, не используется:
// сюжет без разбора по текущему профилю — «не оценён», даже если старый разбор был с рисками.
func TestBackdropFailedAndStaleProfile(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
		UPDATE company_profiles SET features=features||'{"okved_code":"46","okved_name":"Торговля"}'::jsonb WHERE company_id='C1';
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE SELECT g, 'сюжет ' || g FROM generate_series(1, 3) g;
		INSERT INTO news (id, source_id, url, title, story_id, status, published_at) OVERRIDING SYSTEM VALUE
			SELECT g, 'rbc', 'https://example.test/' || g, 'новость ' || g, g, 'matched', now() - g * interval '1 hour'
			FROM generate_series(1, 3) g;
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			SELECT 'C1', 'cfo', g, g, 0.5, '{}' FROM generate_series(1, 3) g;
		INSERT INTO agent_runs (company_id, user_role, story_id, news_id, kind, status) VALUES ('C1', 'cfo', 1, 1, 'insight', 'failed');
		INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, model, prompt_version) VALUES
			('C1', 'cfo', 2, 'old-profile', '{"risks":[{"text":"риск по старому профилю","sources":["news:2"]}]}', 'm', 'v'),
			('C1', 'cfo', 3, 'h1', '{"risks":[{"text":"риск","sources":["news:3"]}]}', 'm', 'v');`)
	if err != nil {
		t.Fatal(err)
	}
	seedQuickFixture(t, f, "cfo", 3, "risk")
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, body := call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
	var v backdropView
	if code != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil {
		t.Fatalf("backdrop: status %d, body %s", code, body)
	}
	got := []string{}
	for _, e := range v.Entries {
		got = append(got, fmt.Sprintf("%d:%s:%s", e.StoryID, e.State, e.Tone))
		if e.StoryID == 2 && (e.InsightID != nil || len(e.Risks) != 0) {
			t.Errorf("stale profile insight used: %+v", e)
		}
	}
	if want := []string{"1:failed:unknown", "2:missing:unknown", "3:ready:risk"}; !slices.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
	if v.Total != 3 || v.Failed != 1 || v.Preparing != 0 || v.Assessed != 1 || v.Risks != 1 || v.Unknown != 2 ||
		v.Related != 1 || v.Unchecked != 2 || v.Tone != "risk" || v.Label != "Есть риски" {
		t.Errorf("summary = %+v", v)
	}
}

// Регрессия скриншота 26.10: 7 смешанных + 1 риск + 13 неизвестных, не 15 оценённых событий.
func TestSummarizeBackdropAssessedSubset(t *testing.T) {
	entries := []backdropEntry{readyEntry("m", impactPayload(1, 0))}
	for range 7 {
		entries = append(entries, readyEntry("m", impactPayload(1, 1)))
	}
	for range 13 {
		entries = append(entries, backdropEntry{State: "insufficient", Tone: "unknown", Reason: "Неизвестен ассортимент."})
	}
	v := backdropView{Entries: entries}
	summarizeBackdrop(&v)
	if v.Total != 21 || v.Assessed != 8 || v.Unknown != 13 || v.Risks != 8 || v.Opportunities != 7 || v.Tone != "mixed" || v.Label != "Смешанный фон" {
		t.Fatalf("assessed subset: %+v", v)
	}
	sparse := backdropView{Entries: append([]backdropEntry{readyEntry("m", impactPayload(1, 0))}, entries[8:]...)}
	summarizeBackdrop(&sparse)
	if sparse.Tone != "risk" || sparse.Assessed != 1 || sparse.Unknown != 13 {
		t.Fatalf("sparse subset: %+v", sparse)
	}
}

func withRelationPayload(payload []byte, news int) []byte {
	var ins map[string]any
	if json.Unmarshal(payload, &ins) != nil {
		return payload
	}
	ins["why_it_matters"] = []any{map[string]any{"text": "Канал влияния на компанию.", "kind": "model", "sources": []string{fmt.Sprintf("news:%d", news), "feature:okved"}}}
	raw, _ := json.Marshal(ins)
	return raw
}

func TestBackdropExcludesUnconfirmedAndTechnicalUnknowns(t *testing.T) {
	risk := readyEntry("m", impactPayload(1, 0))
	uncertain := backdropEntry{State: "insufficient", Tone: "unknown", RelationStatus: "confirmed", Uncertainty: "conditions_unknown", MissingConditions: []string{"Валюта договора"}}
	unconfirmed := backdropEntry{State: "insufficient", Tone: "unknown", RelationStatus: "unconfirmed", Uncertainty: "relation_unconfirmed"}
	pending := backdropEntry{State: "preparing", Tone: "unknown", RelationStatus: "unchecked"}
	failed := backdropEntry{State: "failed", Tone: "unknown", RelationStatus: "unchecked"}
	v := backdropView{Entries: []backdropEntry{risk, uncertain, unconfirmed, pending, failed}}
	summarizeBackdrop(&v)
	if v.Total != 5 || v.Related != 2 || v.Assessed != 1 || v.NeedsClarification != 1 || v.Unconfirmed != 1 || v.Unchecked != 2 || v.Preparing != 1 || v.Failed != 1 || v.Tone != "risk" {
		t.Fatalf("conflated states: %+v", v)
	}
	empty := backdropView{Entries: []backdropEntry{unconfirmed}}
	summarizeBackdrop(&empty)
	if empty.Related != 0 || empty.Label != "Пока нет значимых событий" {
		t.Fatalf("unconfirmed shown as related: %+v", empty)
	}
}
