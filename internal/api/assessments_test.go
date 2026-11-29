package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

func quickTestAssessment(story, news int64) mlapi.QuickAssessment {
	return mlapi.QuickAssessment{RelationStatus: "confirmed", RelationBasis: []mlapi.RelationBasis{{QuickClaim: mlapi.QuickClaim{Claim: mlapi.Claim{Text: "Изменение цен затрагивает закупки торговой компании.", Kind: mlapi.KindModel, Sources: []string{fmt.Sprintf("news:%d", news), "feature:okved"}}, NewsQuote: "Поставщики повысили цены"}, FeatureQuote: "Торговля"}}, MissingConditions: []string{}, StoryID: story, Tone: "risk", Reason: "Предварительный риск для бизнеса.", Model: "test-model", PromptVersion: assessmentVersion,
		Risks: []mlapi.QuickClaim{{Claim: mlapi.Claim{Text: "Возможно удорожание закупок компании.", Kind: mlapi.KindModel,
			Sources: []string{fmt.Sprintf("news:%d", news), "feature:okved"}}, NewsQuote: "Поставщики повысили цены"}}, Opportunities: []mlapi.QuickClaim{}}
}

func TestValidateAssessmentGrounding(t *testing.T) {
	news := mlapi.ToolNews{ID: 1, Ref: "news:1", Title: "Поставщики  повысили\nцены", Body: "Новость о закупках."}
	known := map[string]Source{"news:1": {Ref: "news:1", Kind: "news"}, "news:2": {Ref: "news:2", Kind: "news"},
		"feature:okved": {Ref: "feature:okved", Kind: "feature", Text: "Торговля"}, "feature:empty": {Ref: "feature:empty", Kind: "feature"}}
	if err := validateAssessment(quickTestAssessment(1, 1), news, known); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*mlapi.QuickAssessment){
		"foreign news":        func(a *mlapi.QuickAssessment) { a.Risks[0].Sources[0] = "news:2" },
		"missing feature":     func(a *mlapi.QuickAssessment) { a.Risks[0].Sources = a.Risks[0].Sources[:1] },
		"empty feature":       func(a *mlapi.QuickAssessment) { a.Risks[0].Sources[1] = "feature:empty" },
		"invented feature":    func(a *mlapi.QuickAssessment) { a.Risks[0].Sources[1] = "feature:invented" },
		"invented quote":      func(a *mlapi.QuickAssessment) { a.Risks[0].NewsQuote = "Цены снизились" },
		"unmarked inference":  func(a *mlapi.QuickAssessment) { a.Risks[0].Kind = mlapi.KindFact },
		"wrong tone":          func(a *mlapi.QuickAssessment) { a.Tone = "opportunity" },
		"unknown with claims": func(a *mlapi.QuickAssessment) { a.Tone = "unknown" },
		"empty model":         func(a *mlapi.QuickAssessment) { a.Model = "" },
		"template model":      func(a *mlapi.QuickAssessment) { a.Model = "fallback" },
		"stale prompt":        func(a *mlapi.QuickAssessment) { a.PromptVersion = "impact-v0" },
		"missing reason":      func(a *mlapi.QuickAssessment) { a.Reason = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			a := quickTestAssessment(1, 1)
			mutate(&a)
			if validateAssessment(a, news, known) == nil {
				t.Fatal("accepted ungrounded assessment")
			}
		})
	}
	unknown := mlapi.QuickAssessment{StoryID: 1, RelationStatus: "unconfirmed", Uncertainty: "relation_unconfirmed", Tone: "unknown", Reason: "Нет подтверждённого канала влияния.", Model: "source-check", PromptVersion: assessmentVersion}
	if err := validateAssessment(unknown, news, nil); err != nil {
		t.Fatal(err)
	}
	e := backdropEntry{}
	view := makeAssessmentView(unknown, nil)
	applyQuickImpact(&e, view)
	raw, err := json.Marshal(view)
	if err != nil || e.State != "insufficient" || e.Tone != "unknown" || e.AssessmentKind != "quick" || strings.Contains(string(raw), "null") {
		t.Fatalf("entry=%+v view=%s err=%v", e, raw, err)
	}
}

func quickAssessmentFixture(t *testing.T) (fixture, User, preparationKey, []preparationCandidate) {
	t.Helper()
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `UPDATE company_profiles SET features=features||'{"okved_code":"46","okved_name":"Торговля"}'::jsonb WHERE company_id='C1';
	 INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES(501,'Поставщики повысили цены'),(502,'Нет данных');
	 INSERT INTO news(id,source_id,url,title,summary,body,story_id,status,published_at) OVERRIDING SYSTEM VALUE VALUES
	 (501,'rbc','https://example.test/quick-501','Поставщики повысили цены','Цены на закупки','Подробности публикации',501,'matched',now()-interval '1 hour'),
	 (502,'rbc','https://example.test/quick-502','Нет данных','','',502,'matched',now()-interval '1 hour');
	 INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C1','cfo',501,501,0.8,'{}'),('C1','cfo',502,502,0.5,'{}');
	 INSERT INTO news_enrichment(news_id,factors) VALUES(501,'{inflation}'),(502,'{}');`)
	if err != nil {
		t.Fatal(err)
	}
	u, err := f.srv.userByLogin(t.Context(), "c1_cfo", "")
	if err != nil {
		t.Fatal(err)
	}
	return f, u, preparationKey{company: "C1", role: "cfo", hash: "h1"}, []preparationCandidate{{storyID: 501, newsID: 501}, {storyID: 502, newsID: 502}}
}

func TestSavedInsightMayShowVerifiedMissingOutcome(t *testing.T) {
	f, u, _, _ := quickAssessmentFixture(t)
	seedQuickFixture(t, f, "cfo", 501, "opportunity")
	ctx := t.Context()
	const risk = "Если условия действующих контрактов сохранятся, поставки могут подорожать."
	const opportunity = "Если вы можете пересматривать цены по новым заказам, известное изменение закупочных цен позволит обновить сметы до подписания договора."
	if _, err := f.pool.Exec(ctx, `UPDATE impact_assessments SET payload=jsonb_set(payload, '{opportunities,0,text}',to_jsonb($1::text)) WHERE story_id=501`, opportunity); err != nil {
		t.Fatal(err)
	}
	var id int64
	err := f.pool.QueryRow(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,model,prompt_version,payload)
		VALUES('C1','cfo',501,'h1','analyst','v1',jsonb_build_object('risks',jsonb_build_array(jsonb_build_object(
		'text',$1::text,'kind','model','sources',jsonb_build_array('news:501','feature:okved'))),'opportunities','[]'::jsonb))
		RETURNING id`, risk).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	read := func(expect bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", strconv.FormatInt(id, 10))
		w := httptest.NewRecorder()
		f.srv.getInsight(w, r, u)
		var v insightView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		if len(v.Insight.Risks) != 1 || v.Insight.Risks[0].Text != risk || (len(v.Insight.Opportunities) == 1) != expect {
			t.Fatalf("unexpected outcome categories: %+v", v.Insight)
		}
		if expect {
			if !slices.Equal(v.AssessmentOutcomeKinds, []string{"opportunity"}) || v.Insight.Opportunities[0].Text != opportunity {
				t.Fatal("missing provenance", v.AssessmentOutcomeKinds)
			}
			for _, ref := range v.Insight.Opportunities[0].Sources {
				if v.Sources[ref].Ref != ref {
					t.Fatal("missing source", ref)
				}
			}
		} else if len(v.AssessmentOutcomeKinds) != 0 {
			t.Fatal("unexpected preliminary category", v.AssessmentOutcomeKinds)
		}
	}
	read(true)
	var savedCount int
	if err := f.pool.QueryRow(ctx, `SELECT jsonb_array_length(payload->'opportunities') FROM insights WHERE id=$1`, id).Scan(&savedCount); err != nil || savedCount != 0 {
		t.Fatal("saved snapshot changed", savedCount, err)
	}
	for _, update := range []string{
		`UPDATE insights SET base_profile_hash='earlier-profile' WHERE story_id=501`,
		`UPDATE insights SET base_profile_hash='h1', applied_context='[{"ref":"feature:clarification.42","text":"Договор изменился"}]' WHERE story_id=501`,
		`UPDATE insights SET applied_context='[]' WHERE story_id=501; UPDATE news SET title='Поставщики уточнили условия' WHERE id=501`,
	} {
		if _, err := f.pool.Exec(ctx, update); err != nil {
			t.Fatal(err)
		}
		read(false)
	}
}

func assessmentFake(t *testing.T, f fixture, respond func(mlapi.AssessmentRequest) mlapi.AssessmentResponse) *atomic.Int32 {
	t.Helper()
	calls := &atomic.Int32{}
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req mlapi.AssessmentRequest
		if r.URL.Path != "/v1/assess" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Profile.CompanyID != "C1" || req.UserRole != "cfo" || req.RunID == 0 || req.Tools.Token == "" {
			t.Errorf("bad assessment request: %+v", req)
		}
		json.NewEncoder(w).Encode(respond(req))
	}))
	t.Cleanup(ml.Close)
	f.srv.ml = mlapi.NewClient(ml.URL)
	return calls
}

func defaultAssessmentResponse(req mlapi.AssessmentRequest) mlapi.AssessmentResponse {
	out := mlapi.AssessmentResponse{Results: []mlapi.QuickAssessment{}}
	for _, item := range req.Items {
		if item.StoryID == 501 {
			out.Results = append(out.Results, quickTestAssessment(501, 501))
		} else {
			out.Results = append(out.Results, mlapi.QuickAssessment{StoryID: item.StoryID, RelationStatus: "unconfirmed", Uncertainty: "relation_unconfirmed", Tone: "unknown", Reason: "Для оценки недостаточно данных.", Model: "source-check", PromptVersion: assessmentVersion})
		}
	}
	return out
}

func TestPrepareAssessmentBatchCacheAndBackdrop(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	calls := assessmentFake(t, f, defaultAssessmentResponse)
	ready, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items)
	if err != nil || !ready[501] || !ready[502] || calls.Load() != 1 {
		t.Fatalf("ready=%v calls=%d err=%v", ready, calls.Load(), err)
	}
	if _, err = f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err != nil || calls.Load() != 1 {
		t.Fatalf("cache miss: calls=%d err=%v", calls.Load(), err)
	}
	var insights, runs int
	if err = f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM insights),(SELECT count(*) FROM agent_runs WHERE kind='assessment' AND status='done')`).Scan(&insights, &runs); err != nil || insights != 0 || runs != 1 {
		t.Fatalf("insights=%d runs=%d err=%v", insights, runs, err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, body := call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
	var backdrop backdropView
	if code != 200 || json.Unmarshal([]byte(body), &backdrop) != nil || backdrop.Total != 2 || backdrop.Assessed != 1 || backdrop.Unknown != 1 || backdrop.Tone != "risk" {
		t.Fatalf("backdrop %d %s", code, body)
	}
	for _, e := range backdrop.Entries {
		if e.AssessmentKind != "quick" || e.InsightID != nil || (e.StoryID == 501 && (len(e.EvidenceSources) != 3 || e.Tone != "risk")) || (e.StoryID == 502 && (e.State != "insufficient" || len(e.EvidenceSources) != 2)) {
			t.Errorf("quick backdrop=%+v", e)
		}
	}
	code, body = call(t, f.srv.Handler(), "GET", "/api/feed", "", "", cookie)
	var feed []feedItem
	if code != 200 || json.Unmarshal([]byte(body), &feed) != nil || len(feed) != 1 || feed[0].StoryID != 501 || feed[0].Assessment == nil || feed[0].InsightID != nil {
		t.Fatalf("feed %d %s", code, body)
	}
	// A legacy disagreement cannot override the current applicability/impact decision.
	_, err = f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
	 VALUES('C1','cfo',501,'h1','{"opportunities":[{"text":"Полная возможность","sources":["news:501"]}]}','real-model','v1')`)
	if err != nil {
		t.Fatal(err)
	}
	code, body = call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
	if code != 200 || json.Unmarshal([]byte(body), &backdrop) != nil {
		t.Fatal(body)
	}
	for _, e := range backdrop.Entries {
		if e.StoryID == 501 && (e.AssessmentKind != "quick" || e.Tone != "risk") {
			t.Errorf("full precedence=%+v", e)
		}
	}
}

func TestAssessmentCacheInvalidation(t *testing.T) {
	for _, mutation := range []string{
		`UPDATE company_profiles SET profile_hash='changed' WHERE company_id='C1'`,
		`UPDATE news SET body='Changed publication' WHERE id=501`,
		`UPDATE feed_items SET news_id=502 WHERE company_id='C1' AND user_role='cfo' AND story_id=501`,
		`DELETE FROM feed_items WHERE company_id='C1' AND user_role='cfo' AND story_id=501`,
		`UPDATE impact_assessments SET payload=jsonb_set(payload,'{risks,0,news_quote}','"Выдуманная цитата"') WHERE story_id=501`,
		`UPDATE impact_assessments SET payload=jsonb_set(payload,'{risks,0,sources}','["news:502","feature:okved"]') WHERE story_id=501`,
	} {
		t.Run(mutation, func(t *testing.T) {
			f, u, key, items := quickAssessmentFixture(t)
			assessmentFake(t, f, defaultAssessmentResponse)
			if _, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err != nil {
				t.Fatal(err)
			}
			for _, other := range []User{{CompanyID: "C2", Role: "cfo"}, {CompanyID: "C1", Role: "treasurer"}} {
				views, err := f.srv.assessmentViews(t.Context(), other, []int64{501})
				if err != nil || len(views) != 0 {
					t.Fatalf("foreign scope=%+v err=%v", views, err)
				}
			}
			if _, err := f.pool.Exec(t.Context(), mutation); err != nil {
				t.Fatal(err)
			}
			views, err := f.srv.assessmentViews(t.Context(), u, []int64{501})
			if err != nil || len(views) != 0 {
				t.Fatalf("stale cache=%+v err=%v", views, err)
			}
		})
	}
}

func TestPrepareAssessmentRejectsBadBatchAtomically(t *testing.T) {
	for _, kind := range []string{"missing", "duplicate", "foreign", "ungrounded", "profile-change", "news-change", "feed-change"} {
		t.Run(kind, func(t *testing.T) {
			f, u, key, items := quickAssessmentFixture(t)
			assessmentFake(t, f, func(req mlapi.AssessmentRequest) mlapi.AssessmentResponse {
				out := defaultAssessmentResponse(req)
				switch kind {
				case "missing":
					out.Results = out.Results[:1]
				case "duplicate":
					out.Results[1] = out.Results[0]
				case "foreign":
					out.Results[0].StoryID = 9000
				case "ungrounded":
					for i := range out.Results {
						if len(out.Results[i].Risks) > 0 {
							out.Results[i].Risks[0].NewsQuote = "Нет такой цитаты"
						}
					}
				case "profile-change":
					if _, err := f.pool.Exec(t.Context(), `UPDATE company_profiles SET profile_hash='h-new' WHERE company_id='C1'`); err != nil {
						t.Error(err)
					}
				case "news-change":
					if _, err := f.pool.Exec(t.Context(), `UPDATE news SET body='Новые данные' WHERE id=501`); err != nil {
						t.Error(err)
					}
				case "feed-change":
					if _, err := f.pool.Exec(t.Context(), `DELETE FROM feed_items WHERE story_id=501`); err != nil {
						t.Error(err)
					}
				}
				return out
			})
			if _, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err == nil {
				t.Fatal("invalid batch was accepted")
			}
			var cached int
			if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM impact_assessments`).Scan(&cached); err != nil || cached != 0 {
				t.Fatalf("partial cache=%d err=%v", cached, err)
			}
			var status string
			if err := f.pool.QueryRow(t.Context(), `SELECT status FROM agent_runs WHERE kind='assessment'`).Scan(&status); err != nil || status != "failed" {
				t.Fatalf("run status=%s err=%v", status, err)
			}
		})
	}
}

func TestPrepareAssessmentDoesNotCacheMLFailure(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	ml := newMLTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "provider unavailable", http.StatusBadGateway)
	}))
	t.Cleanup(ml.Close)
	f.srv.ml = mlapi.NewClient(ml.URL)
	if _, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err == nil {
		t.Fatal("ML failure was accepted")
	}
	var cached int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM impact_assessments`).Scan(&cached); err != nil || cached != 0 {
		t.Fatalf("failure turned into cached unknown: %d, err %v", cached, err)
	}
}

func TestPrepareAssessmentChecksScopeBeforeML(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	calls := assessmentFake(t, f, defaultAssessmentResponse)
	for _, tc := range []struct {
		key   preparationKey
		items []preparationCandidate
	}{
		{preparationKey{company: "C2", role: "cfo", hash: "h2"}, items},
		{preparationKey{company: "C1", role: "treasurer", hash: "h1"}, items},
		{preparationKey{company: "C1", role: "cfo", hash: "old"}, items},
		{key, []preparationCandidate{{storyID: 501, newsID: 502}}},
		{key, []preparationCandidate{{storyID: 9000, newsID: 9000}}},
		{key, []preparationCandidate{items[0], items[0]}},
	} {
		if _, err := f.srv.prepareAssessmentBatch(t.Context(), tc.key, u, tc.items); err == nil {
			t.Errorf("accepted foreign/stale context %+v", tc)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid candidates reached ML: %d calls", calls.Load())
	}
}

func TestPrepareAssessmentDoesNotRegenerateCompletedFullAnalysis(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
	 VALUES('C1','cfo',501,'h1','{"risks":[{"text":"Риск компании","sources":["news:501","feature:okved"]}]}','real-model','v1'),('C1','cfo',502,'h1','{"opportunities":[{"text":"Возможность компании","sources":["news:502","feature:okved"]}]}','real-model','v1')`)
	if err != nil {
		t.Fatal(err)
	}
	calls := assessmentFake(t, f, defaultAssessmentResponse)
	ready, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items)
	if err != nil || !ready[501] || !ready[502] || calls.Load() != 1 {
		t.Fatalf("full report still needs short applicability check: ready=%v calls=%d err=%v", ready, calls.Load(), err)
	}
}

func TestCompletedUnknownAssessmentIsInsufficientRatherThanPending(t *testing.T) {
	v := backdropView{Entries: []backdropEntry{{State: "insufficient", Tone: "unknown", RelationStatus: "unconfirmed", Uncertainty: "relation_unconfirmed"}}}
	summarizeBackdrop(&v)
	if v.Label != "Пока нет значимых событий" || v.Tone != "unknown" || v.Assessed != 0 || v.Unknown != 1 {
		t.Fatalf("summary=%+v", v)
	}
}

func TestAssessmentRelationAndImpactAreIndependent(t *testing.T) {
	news := mlapi.ToolNews{ID: 1, Ref: "news:1", Title: "Поставщики повысили цены"}
	known := map[string]Source{"news:1": {Ref: "news:1", Kind: "news"}, "news:2": {Ref: "news:2", Kind: "news"}, "feature:okved": {Ref: "feature:okved", Kind: "feature", Text: "Торговля"}}
	cases := map[string]func(*mlapi.QuickAssessment){
		"no relation status":        func(a *mlapi.QuickAssessment) { a.RelationStatus = "" },
		"no relation basis":         func(a *mlapi.QuickAssessment) { a.RelationBasis = nil },
		"foreign basis publication": func(a *mlapi.QuickAssessment) { a.RelationBasis[0].Sources[0] = "news:2" },
		"invented feature quote": func(a *mlapi.QuickAssessment) {
			a.RelationBasis[0].FeatureQuote = "Производство стали"
		},
		"invented news quote":     func(a *mlapi.QuickAssessment) { a.RelationBasis[0].NewsQuote = "Цены упали" },
		"unconfirmed directional": func(a *mlapi.QuickAssessment) { a.RelationStatus = "unconfirmed" },
		"v2":                      func(a *mlapi.QuickAssessment) { a.PromptVersion = "impact-v2" },
		"determined with decisive unknown": func(a *mlapi.QuickAssessment) {
			a.Uncertainty = "conditions_unknown"
			a.MissingConditions = []string{"Ассортимент"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			a := quickTestAssessment(1, 1)
			mutate(&a)
			if validateAssessment(a, news, known) == nil {
				t.Fatal("accepted invalid v3 relationship")
			}
		})
	}
	a := quickTestAssessment(1, 1)
	a.Tone = "unknown"
	a.Risks = nil
	a.Uncertainty = "conditions_unknown"
	a.MissingConditions = []string{"Неизвестен ассортимент компании"}
	if err := validateAssessment(a, news, known); err != nil {
		t.Fatal(err)
	}
	e := backdropEntry{}
	applyQuickImpact(&e, makeAssessmentView(a, known))
	v := backdropView{Entries: []backdropEntry{e}}
	summarizeBackdrop(&v)
	if v.Related != 1 || v.NeedsClarification != 1 || v.Assessed != 0 || v.Unconfirmed != 0 || v.Label != "Влияние уточняется" {
		t.Fatalf("unknown consequence lost relevant event: %+v", v)
	}
	a.MissingConditions = nil
	if validateAssessment(a, news, known) == nil {
		t.Fatal("missing business conditions accepted")
	}
}

func TestOldAssessmentCacheIsRetainedButNotRelabelled(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO impact_assessments(company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload)
      SELECT 'C1','cfo','h1',501,501,md5(concat_ws(chr(31),title,summary,body)),'impact-v2','old-model','{"story_id":501,"tone":"unknown","reason":"Старая причина","model":"old-model","prompt_version":"impact-v2","risks":[],"opportunities":[]}' FROM news WHERE id=501`)
	if err != nil {
		t.Fatal(err)
	}
	cached, err := f.srv.assessmentViews(t.Context(), u, []int64{501})
	if err != nil || cached[501] != nil {
		t.Fatalf("legacy promoted: %v %v", cached, err)
	}
	calls := assessmentFake(t, f, defaultAssessmentResponse)
	if _, err = f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err != nil || calls.Load() != 1 {
		t.Fatalf("v3 preparation: %v calls=%d", err, calls.Load())
	}
	var versions int
	if err = f.pool.QueryRow(t.Context(), `SELECT count(DISTINCT prompt_version) FROM impact_assessments WHERE story_id=501`).Scan(&versions); err != nil || versions != 2 {
		t.Fatalf("old cache destroyed: %d %v", versions, err)
	}
}

func TestNewsOnlyFullReportGetsRelationCheckWithoutRegeneratingInsight(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
      VALUES('C1','cfo',501,'h1','{"risks":[{"text":"Последствие без профиля","sources":["news:501"]}]}','real-model','v1')`)
	if err != nil {
		t.Fatal(err)
	}
	calls := assessmentFake(t, f, defaultAssessmentResponse)
	ready, err := f.srv.prepareAssessmentBatch(t.Context(), key, u, items)
	if err != nil || !ready[501] || calls.Load() != 1 {
		t.Fatalf("relation assessment: %v %v %d", ready, err, calls.Load())
	}
	var insights int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM insights`).Scan(&insights)
	if insights != 1 {
		t.Fatalf("full insight regenerated: %d", insights)
	}
}

func TestAssessmentFeatureQuoteMatchesModelText(t *testing.T) {
	known := map[string]Source{"feature:profile": {Kind: "feature"}, "feature:products": {Kind: "feature"}, "feature:okved": {Kind: "feature"}, "feature:fts_countries": {Kind: "feature"}, "feature:exposure.fx": {Kind: "feature"}}
	f := profile.Features{OkvedCode: "46", OkvedName: "Торговля", Section: "G", SectionName: "Торговля", Products: []string{"loan", "leasing"}, FTSCountries: []string{"КИТАЙ"}, Exposures: []profile.Exposure{{Factor: "fx", Reasons: []string{"Есть внешняя торговля"}}}}
	assessmentFeatureTexts(known, f, "Полный бизнес-профиль компании")
	expected := map[string]string{"feature:profile": "Полный бизнес-профиль компании", "feature:products": "Продукты банка: кредиты, лизинг", "feature:okved": "ОКВЭД 46: Торговля; раздел G — Торговля", "feature:fts_countries": "Страны внешней торговли по ФТС (без направления и валюты): КИТАЙ"}
	for ref, want := range expected {
		if known[ref].Text != want {
			t.Errorf("%s = %q; want %q", ref, known[ref].Text, want)
		}
	}
	if strings.Contains(known["feature:exposure.fx"].Text, "вес") || !strings.HasSuffix(known["feature:exposure.fx"].Text, ": Есть внешняя торговля") {
		t.Fatal(known)
	}
}

// Explicit v3 applicability fixture. It is separate from a legacy full report.
func seedQuickFixture(t *testing.T, f fixture, role string, story int64, tone string) {
	t.Helper()
	var title string
	if err := f.pool.QueryRow(t.Context(), `SELECT n.title FROM feed_items f JOIN news n ON n.id=f.news_id WHERE f.company_id='C1' AND f.user_role=$1 AND f.story_id=$2`, role, story).Scan(&title); err != nil {
		t.Fatal(err)
	}
	a := quickTestAssessment(story, story)
	a.Tone = tone
	a.RelationBasis[0].NewsQuote = title
	a.Risks[0].NewsQuote = title
	switch tone {
	case "opportunity":
		a.Opportunities = a.Risks
		a.Risks = []mlapi.QuickClaim{}
	case "mixed":
		a.Opportunities = append([]mlapi.QuickClaim{}, a.Risks...)
	case "unknown":
		a.RelationStatus = "unconfirmed"
		a.RelationBasis = []mlapi.RelationBasis{}
		a.Risks = []mlapi.QuickClaim{}
		a.Uncertainty = "relation_unconfirmed"
	}
	raw, _ := json.Marshal(a)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO impact_assessments(company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload)
      SELECT 'C1',$1,'h1',$2,$2,md5(concat_ws(chr(31),title,summary,body)),$3,$4,$5 FROM news WHERE id=$2`, role, story, assessmentVersion, a.Model, raw)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLegacyFullCannotEraseNewUnknownConditions(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
      VALUES('C1','cfo',501,'h1','{"risks":[{"text":"Старый риск","sources":["news:501","feature:okved"]}]}','real-model','v1')`)
	if err != nil {
		t.Fatal(err)
	}
	assessmentFake(t, f, func(req mlapi.AssessmentRequest) mlapi.AssessmentResponse {
		out := defaultAssessmentResponse(req)
		for i := range out.Results {
			a := &out.Results[i]
			if a.StoryID == 501 {
				a.Tone = "unknown"
				a.Risks = []mlapi.QuickClaim{}
				a.Uncertainty = "conditions_unknown"
				a.MissingConditions = []string{"Тип ставки договора"}
			}
		}
		return out
	})
	if _, err = f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, body := call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
	var v backdropView
	if code != 200 || json.Unmarshal([]byte(body), &v) != nil {
		t.Fatal(body)
	}
	for _, e := range v.Entries {
		if e.StoryID == 501 && (e.Tone != "unknown" || e.Uncertainty != "conditions_unknown" || len(e.MissingConditions) != 1 || e.RelationStatus != "confirmed") {
			t.Fatalf("legacy overwrote v3 conditions: %+v", e)
		}
	}
	if v.Related != 1 || v.NeedsClarification != 1 || v.Assessed != 0 {
		t.Fatalf("summary %+v", v)
	}
}

func TestLegacyFullCannotProveApplicability(t *testing.T) {
	f, u, key, items := quickAssessmentFixture(t)
	_, err := f.pool.Exec(t.Context(), `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
      VALUES('C1','cfo',501,'h1','{"risks":[{"text":"Старый риск","sources":["news:501","feature:okved"]}]}','real-model','v1')`)
	if err != nil {
		t.Fatal(err)
	}
	assessmentFake(t, f, func(req mlapi.AssessmentRequest) mlapi.AssessmentResponse {
		out := defaultAssessmentResponse(req)
		for i := range out.Results {
			a := &out.Results[i]
			a.RelationStatus = "unconfirmed"
			a.RelationBasis = []mlapi.RelationBasis{}
			a.Tone = "unknown"
			a.Uncertainty = "relation_unconfirmed"
			a.Risks = []mlapi.QuickClaim{}
		}
		return out
	})
	if _, err = f.srv.prepareAssessmentBatch(t.Context(), key, u, items); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	code, body := call(t, f.srv.Handler(), "GET", "/api/backdrop", "", "", cookie)
	var v backdropView
	if code != 200 || json.Unmarshal([]byte(body), &v) != nil || v.Related != 0 || v.Unconfirmed != 2 || v.Assessed != 0 {
		t.Fatalf("legacy bypassed applicability: %d %s", code, body)
	}
	var count int
	f.pool.QueryRow(t.Context(), `SELECT count(*) FROM insights`).Scan(&count)
	if count != 1 {
		t.Fatal("full report was changed")
	}
}
