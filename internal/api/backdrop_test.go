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
	e := backdropEntry{InsightID: new(int64(1))}
	assessImpact(&e, &model, payload, nil)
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
		assessImpact(&e, nil, nil, &status)
		if e.State != want || e.Tone != "unknown" || e.Reason == "" {
			t.Errorf("run %s: %+v", status, e)
		}
	}
	var e backdropEntry
	if assessImpact(&e, nil, nil, nil); e.State != "missing" {
		t.Errorf("no insight, no run: %+v", e)
	}
}

// Пример из раздела 10.3: 8 событий, 6 оценено, 3 с рисками, 4 с возможностями, 1 смешанный.
func TestSummarizeBackdrop(t *testing.T) {
	var missing backdropEntry
	assessImpact(&missing, nil, nil, nil)
	entries := []backdropEntry{
		readyEntry("m", impactPayload(1, 0)), readyEntry("m", impactPayload(2, 0)),
		readyEntry("m", impactPayload(0, 1)), readyEntry("m", impactPayload(0, 1)), readyEntry("m", impactPayload(0, 3)),
		readyEntry("m", impactPayload(1, 1)),
		missing, readyEntry("rules-stub", impactPayload(1, 0)),
	}
	v := backdropView{Entries: entries}
	summarizeBackdrop(&v)
	if v.Total != 8 || v.Assessed != 6 || v.Risks != 3 || v.Opportunities != 4 || v.Unknown != 2 ||
		v.Tone != "unknown" || v.Label != "Оценка неполная" {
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
		{"nothing assessed", entries[6:], "unknown", "Нужна оценка"},
		{"no events", nil, "unknown", "Пока нет событий"},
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
		INSERT INTO stories (id, title) OVERRIDING SYSTEM VALUE
			SELECT g, 'сюжет ' || g FROM generate_series(1, 8) g;
		INSERT INTO news (id, source_id, url, title, story_id, status, published_at) OVERRIDING SYSTEM VALUE VALUES
			(1, 'demo', 'demo://1', 'риск', 1, 'matched', now() - interval '1 hour'),
			(2, 'demo', 'demo://2', 'возможность', 2, 'matched', now() - interval '2 hours'),
			(3, 'demo', 'demo://3', 'старая', 3, 'matched', now() - interval '30 hours'),
			(4, 'demo', 'demo://4', 'ручная', 4, 'matched', now() - interval '1 hour'),
			(5, 'demo', 'demo://5', 'будущая', 5, 'matched', now() + interval '2 hours'),
			(6, 'demo', 'demo://6', 'готовится', 6, 'matched', now() - interval '3 hours'),
			(7, 'demo', 'demo://7', 'чужая роль', 7, 'matched', now() - interval '4 hours'),
			(8, 'demo', 'demo://8', 'без даты', 8, 'matched', NULL);
		INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			SELECT 'C1', 'cfo', g, g, 0.5, '{}' FROM generate_series(1, 8) g;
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
			VALUES ('C1', $1, $2, 'h1', $3, 'm', 'v')`, ins.role, ins.story, ins.payload)
		if err != nil {
			t.Fatal(err)
		}
	}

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
		v.Preparing != 1 || v.Tone != "unknown" || v.Label != "Оценка неполная" {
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
