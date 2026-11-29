package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"alf/internal/mlapi"
)

func TestFeedWeekUsesPublicationBeforeRanking(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE SELECT g,'story '||g FROM generate_series(1,5) g;
 INSERT INTO news(id,source_id,url,title,story_id,published_at) OVERRIDING SYSTEM VALUE
 SELECT g,'rbc','https://example.test/news/'||g,'news '||g,g,
 CASE g WHEN 1 THEN now()-interval '30 days' WHEN 2 THEN now()-interval '169 hours'
 WHEN 3 THEN now()+interval '1 hour' WHEN 4 THEN NULL ELSE now()-interval '167 hours' END
 FROM generate_series(1,5) g;
 INSERT INTO news_enrichment(news_id) SELECT id FROM news;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 SELECT 'C1','cfo',id,id,(6-id)/6.0,'{}' FROM news;`)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int64{
		"/api/feed?limit=1":            5,
		"/api/feed?period=all&limit=1": 1,
		"/api/feed?story_id=2":         2,
	} {
		code, raw := call(t, f.srv.Handler(), "GET", path, "", "", sessionFor(f, "c1_cfo"))
		var items []feedItem
		if code != 200 || json.Unmarshal([]byte(raw), &items) != nil || len(items) != 1 || items[0].NewsID != want {
			t.Errorf("%s: want news %d, got %d %s", path, want, code, raw)
		}
	}
}

func TestFeedItemResolvesBeyondPageAndKeepsCompanyRoleBoundary(t *testing.T) {
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE SELECT g,'story '||g FROM generate_series(1,103) g;
 INSERT INTO news(id,source_id,url,title,story_id,status,published_at) OVERRIDING SYSTEM VALUE
 SELECT g,'rbc','https://example.test/item/'||g,'news '||g,g,'matched',now()-interval '1 hour' FROM generate_series(1,103) g;
 INSERT INTO news_enrichment(news_id,factors) SELECT g,'{finance}' FROM generate_series(1,103) g;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
 SELECT 'C1','cfo',g,g,(200-g)::real/200,'{}' FROM generate_series(1,101) g;
 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES
 ('C2','cfo',102,102,0.9,'{}'),('C1','ceo',103,103,0.9,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, raw := call(t, f.srv.Handler(), "GET", "/api/feed?limit=100", "", "", cookie)
	var page []feedItem
	if code != 200 || json.Unmarshal([]byte(raw), &page) != nil || len(page) != 100 {
		t.Fatalf("page %d %s", code, raw)
	}
	for _, it := range page {
		if it.StoryID == 101 {
			t.Fatal("target unexpectedly in initial page")
		}
	}
	code, raw = call(t, f.srv.Handler(), "GET", "/api/feed?story_id=101&limit=1", "", "", cookie)
	var found []feedItem
	if code != 200 || json.Unmarshal([]byte(raw), &found) != nil || len(found) != 1 || found[0].StoryID != 101 || found[0].Title != "news 101" {
		t.Fatalf("target %d %s", code, raw)
	}
	for _, path := range []string{"/api/feed?story_id=102&company_id=C2", "/api/feed?story_id=103&role=ceo", "/api/feed?story_id=9999"} {
		code, raw = call(t, f.srv.Handler(), "GET", path, "", "", cookie)
		if code != 200 || json.Unmarshal([]byte(raw), &found) != nil || len(found) != 0 {
			t.Fatalf("scope leak %s: %d %s", path, code, raw)
		}
	}
	for _, bad := range []string{"-1", "0", "word"} {
		code, raw = call(t, f.srv.Handler(), "GET", "/api/feed?story_id="+bad, "", "", cookie)
		if code != 400 {
			t.Fatalf("invalid id %s: %d %s", bad, code, raw)
		}
	}
}

func TestFeedSkipsLimitationsOnlyBeforePageLimit(t *testing.T) {
	f, u, _, _ := quickAssessmentFixture(t)
	seedQuickFixture(t, f, "cfo", 502, "opportunity")
	const caveat = "Доступны только заголовок и краткий фрагмент публикации, полный текст не анализировался, поэтому детали проекта неизвестны."
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
		VALUES ('C1','cfo',501,'h1',jsonb_build_object('limitations',jsonb_build_array($1::text),'risks','[]'::jsonb,'opportunities','[]'::jsonb),'test-real','v1')`, caveat)
	if err != nil {
		t.Fatal(err)
	}
	check := func(archive bool, want int64) {
		t.Helper()
		items, err := f.srv.feedItems(t.Context(), u, 1, feedSelection{archive: archive})
		if err != nil || len(items) != 1 || items[0].StoryID != want {
			t.Fatalf("archive=%v: want story %d, got %+v, err=%v", archive, want, items, err)
		}
	}
	check(false, 502)
	check(true, 502)

	// Also exclude a known snippet before the first analysis has finished.
	if _, err := f.pool.Exec(t.Context(), `DELETE FROM insights WHERE story_id=501;
		UPDATE news SET content_scope='snippet' WHERE id=501`); err != nil {
		t.Fatal(err)
	}
	check(false, 502)

	// The short publication can return after a grounded assessment for this company.
	seedQuickFixture(t, f, "cfo", 501, "risk")
	check(false, 501)
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary='Обновлённый фрагмент' WHERE id=501`); err != nil {
		t.Fatal(err)
	}
	check(false, 502)
}

func TestFeedRetainsConcreteCompanyCheckAndExplicitSelections(t *testing.T) {
	f, _, _, _ := quickAssessmentFixture(t)
	seedQuickFixture(t, f, "cfo", 501, "risk")
	seedQuickFixture(t, f, "cfo", 502, "unknown")
	_, err := f.pool.Exec(t.Context(), `UPDATE impact_assessments
		SET payload=payload||'{"tone":"unknown","uncertainty":"conditions_unknown","risks":[],"missing_conditions":["Тип ставки по действующему договору"]}' WHERE story_id=501`)
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) []map[string]any {
		t.Helper()
		code, raw := call(t, f.srv.Handler(), "GET", path, "", "", sessionFor(f, "c1_cfo"))
		var items []map[string]any
		if code != 200 || json.Unmarshal([]byte(raw), &items) != nil {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
		return items
	}
	items := read("/api/feed?limit=1")
	if len(items) != 1 || items[0]["story_id"] != float64(501) {
		t.Fatalf("expected confirmed company check, got %v", items)
	}
	signal, _ := items[0]["company_signal"].(map[string]any)
	if checks, _ := signal["checks"].([]any); len(checks) != 1 || checks[0] != "Тип ставки по действующему договору" || signal["risk"] != nil {
		t.Fatalf("unexpected check card %v", signal)
	}
	for _, path := range []string{"/api/feed?period=all&view=report", "/api/feed?story_id=501&story_id=502"} {
		got := read(path)
		if len(got) != 2 || got[1]["story_id"] != float64(502) || got[1]["company_signal"] != nil {
			t.Fatalf("explicit selection %s lost a story or added an unsupported conclusion: %v", path, got)
		}
	}
}

func TestFeedRequiresResolvedClaimAndPreservesItsCondition(t *testing.T) {
	f, u, _, _ := quickAssessmentFixture(t)
	seedQuickFixture(t, f, "cfo", 502, "opportunity")
	const condition = "Только при плавающей ставке по действующему договору."
	const effect = "Процентные расходы могут вырасти."
	const coverage = "Доступны только заголовок и краткий фрагмент публикации."
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
		VALUES ('C1','cfo',501,'h1',jsonb_build_object('risks',jsonb_build_array(jsonb_build_object(
			'text',$1::text,'sources','["news:501","feature:okved","news:999999"]'::jsonb)),
			'limitations',jsonb_build_array($2::text,$3::text)),'real-model','v1')`, effect, condition, coverage)
	if err != nil {
		t.Fatal(err)
	}
	read := func(want int64) *companySignal {
		t.Helper()
		items, err := f.srv.feedItems(t.Context(), u, 1, feedSelection{})
		if err != nil || len(items) != 1 || items[0].StoryID != want || items[0].Signal == nil {
			t.Fatalf("want %d, got %+v (%v)", want, items, err)
		}
		return items[0].Signal
	}
	read(502)
	if _, err := f.pool.Exec(t.Context(), `UPDATE insights SET payload=payload #- '{risks,0,sources,2}' WHERE story_id=501`); err != nil {
		t.Fatal(err)
	}
	signal := read(501)
	if signal.Risk != effect || len(signal.Conditions) != 1 || signal.Conditions[0] != condition {
		t.Fatalf("lost qualifier or displayed source diagnostic: %+v", signal)
	}
}

func TestPreviouslyUnqualifiedEffectBecomesCompanyCheck(t *testing.T) {
	const missing = "Неизвестны тип ставки по кредиту и дата её пересмотра."
	c := feedCandidate{feedItem: feedItem{NewsID: 1}, full: &mlapi.Insight{
		Risks:       []mlapi.Claim{{Text: "Процентные расходы компании вырастут.", Sources: []string{"news:1", "feature:profile"}}},
		Limitations: []string{missing},
	}}
	s := c.companySignal(map[string]Source{"news:1": {Kind: "news"}, "feature:profile": {Kind: "feature", Text: "Компания пользуется кредитом."}})
	if s == nil || s.Risk != "" || len(s.Checks) != 1 || s.Checks[0] != "тип ставки по кредиту и дата её пересмотра." {
		t.Fatalf("expected a company check without a directional claim: %+v", s)
	}
}

func TestLegacyActionOnlyNeedsCompanyAndNewsEvidence(t *testing.T) {
	const check = "Сверьте дату пересмотра ставки в вашем кредитном договоре."
	c := feedCandidate{feedItem: feedItem{NewsID: 3}, full: &mlapi.Insight{Actions: []mlapi.Claim{{Text: check, Sources: []string{"news:3", "feature:profile"}}}}}
	known := map[string]Source{"news:3": {Kind: "news"}, "feature:profile": {Kind: "feature", Text: "У компании есть кредит"}}
	s := c.companySignal(known)
	if s == nil || len(s.Checks) != 1 || s.Checks[0] != check || s.Risk != "" {
		t.Fatalf("expected standalone check: %+v", s)
	}
	delete(known, "feature:profile")
	if s := c.companySignal(known); s != nil {
		t.Fatalf("published unsupported check: %+v", s)
	}
}

func TestLegacyCoverageCannotRemoveACompanyQualification(t *testing.T) {
	const condition = "Только если договор в евро, а расчёты ведутся в рублях"
	const diagnostic = "Доступен только заголовок."
	texts, ok := legacyConditions([]string{diagnostic + " " + condition})
	if !ok || len(texts) != 1 || texts[0] != condition {
		t.Fatalf("incomplete condition %+v %v", texts, ok)
	}
	if _, ok = legacyConditions([]string{"Доступен только заголовок, валюта договора неизвестна."}); ok {
		t.Fatal("dropped part of a material condition")
	}
}

func TestFeedSkipsSpeculativeCurrencyConclusionOnHome(t *testing.T) {
	f, user, _, _ := quickAssessmentFixture(t)
	seedQuickFixture(t, f, "cfo", 502, "opportunity")
	const note = "Не знаем направление и валюту ваших расчётов с ОАЭ, Китаем и Тунисом — в данных ФТС они не указаны, валюты AED, CNY и TND приведены как гипотеза."
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
		VALUES ('C1','cfo',501,'h1',jsonb_build_object('risks',jsonb_build_array(jsonb_build_object(
			'text','Если расчёты идут в этих валютах, возможны дополнительные расходы.','sources','["news:501","feature:okved"]'::jsonb)),
			'limitations',jsonb_build_array($1::text)),'real-model','v1')`, note)
	if err != nil {
		t.Fatal(err)
	}
	items, err := f.srv.feedItems(t.Context(), user, 1, feedSelection{})
	if err != nil || len(items) != 1 || items[0].StoryID != 502 || items[0].Signal == nil {
		t.Fatalf("expected next supported story, got %+v (%v)", items, err)
	}
}
