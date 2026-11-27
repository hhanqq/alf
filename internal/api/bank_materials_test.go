package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"alf/internal/profile"
	"github.com/jackc/pgx/v5"
)

func bankMaterialFixture(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	_, err := f.pool.Exec(t.Context(), `
	 UPDATE company_profiles SET features=features||'{"exposures":[
	 {"factor":"key_rate","weight":1,"reasons":["есть кредит"],"basis":["product"]},
	 {"factor":"labor_market","weight":1,"reasons":["численность 101–250"],"basis":["staff"]},
	 {"factor":"inflation","weight":0.2,"reasons":["касается всех"],"basis":["generic"],"generic":true}]}'::jsonb WHERE company_id='C1';
	 UPDATE company_profiles SET features=features||'{"exposures":[{"factor":"logistics","weight":1,"reasons":["ОКВЭД перевозок"],"basis":["okved"]}]}'::jsonb WHERE company_id='C2';
	 INSERT INTO analytics_docs(id,title,published_on,topic,factors,file_name,pages,stale) VALUES
	 ('rates','Ставка','2026-09-11','key_rate','{key_rate}','rates.pdf',2,false),
	 ('labor','Рынок труда','2026-09-01','labor_market','{labor_market}','labor.pdf',1,false),
	 ('generic','Инфляция','2026-10-25','inflation','{inflation}','generic.pdf',1,false),
	 ('shipping','Логистика','2026-10-20','logistics','{logistics}','shipping.pdf',1,false),
	 ('old-rates','Архивная ставка','2026-10-24','key_rate','{key_rate}','old.pdf',1,true);
	 INSERT INTO analytics_chunks(doc_id,page,kind,origin,content) VALUES
	 ('rates',1,'thesis','digest','Пересказ команды, не цитата банка.'),
	 ('rates',2,'text','ocr','Дословный текст страницы 2. Последняя фраза сохранена.'),
	 ('rates',1,'chart','ocr','Диаграмма не является текстовым отрывком.'),
	 ('labor',1,'text','ocr','Текст о рынке труда.'),
	 ('generic',1,'text','ocr','Общий текст.'),
	 ('shipping',1,'text','ocr','Текст о логистике.'),
	 ('old-rates',1,'text','ocr','Архивный текст.');`)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestBankMaterialIndependentSelectionRoleScopeAndProvenance(t *testing.T) {
	f := bankMaterialFixture(t)
	get := func(company, role, id string) bankMaterialView {
		t.Helper()
		v, err := f.srv.loadBankMaterial(t.Context(), User{CompanyID: company, Role: role}, id)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := get("C1", "treasurer", "")
	if first.Material == nil || first.Material.ID != "rates" || first.CompanyID != "C1" || first.UserRole != "treasurer" || first.ProfileHash != "h1" || first.CorpusVersion == "" {
		t.Fatalf("first=%+v", first)
	}
	if !slices.Equal(first.Material.SelectionReasons, []string{"есть кредит"}) {
		t.Fatalf("reasons=%v", first.Material.SelectionReasons)
	}
	fragments := first.Material.Fragments
	if len(fragments) != 2 || fragments[0].Origin != "ocr" || fragments[0].Page != 2 || fragments[0].Text != "Дословный текст страницы 2. Последняя фраза сохранена." || fragments[1].Origin != "digest" {
		t.Fatalf("fragments=%+v", fragments)
	}
	for _, fragment := range fragments {
		var content string
		if err := f.pool.QueryRow(t.Context(), `SELECT content FROM analytics_chunks WHERE id=$1`, strings.TrimPrefix(fragment.Ref, "chunk:")).Scan(&content); err != nil || content != fragment.Text {
			t.Fatalf("unresolvable source %+v err=%v", fragment, err)
		}
	}
	if v := get("C1", "hr_director", ""); v.Material.ID != "labor" {
		t.Fatalf("HR=%+v", v)
	}
	if v := get("C1", "hr", ""); v.Material.ID != "labor" {
		t.Fatalf("legacy HR=%+v", v)
	}
	if v := get("C2", "treasurer", ""); v.Material.ID != "shipping" || v.ProfileHash != "h2" {
		t.Fatalf("other company=%+v", v)
	}
	if v := get("C1", "treasurer", ""); v.CorpusVersion != first.CorpusVersion {
		t.Fatal("version changed without corpus mutation")
	}
	var insights, usage int
	if err := f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM insights),(SELECT count(*) FROM llm_usage)`).Scan(&insights, &usage); err != nil || insights != 0 || usage != 0 {
		t.Fatalf("insights=%d usage=%d err=%v", insights, usage, err)
	}
	// Opening an existing public document keeps the active profile, never accepts
	// another company's query parameter as an alternate profile or role.
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/analytics/docs/shipping?company_id=C2&user_role=hr", nil)
	req.SetPathValue("id", "shipping")
	rec := httptest.NewRecorder()
	f.srv.bankMaterialDetail(rec, req, User{CompanyID: "C1", Role: "treasurer"})
	var detail bankMaterialView
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &detail) != nil || detail.CompanyID != "C1" || detail.UserRole != "treasurer" || detail.ProfileHash != "h1" || detail.Material.ID != "shipping" {
		t.Fatalf("detail=%s", rec.Body.String())
	}
}

func TestBankMaterialFreshnessEmptyAndVersion(t *testing.T) {
	f := bankMaterialFixture(t)
	u := User{CompanyID: "C1", Role: "treasurer"}
	before, err := f.srv.loadBankMaterial(t.Context(), u, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(t.Context(), `UPDATE analytics_docs SET stale=true WHERE id='rates';UPDATE analytics_docs SET published_on='2026-10-25' WHERE id='old-rates';`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.srv.loadBankMaterial(t.Context(), u, "")
	if err != nil || v.Material.ID != "labor" || v.CorpusVersion == before.CorpusVersion {
		t.Fatalf("prefer nonstale=%+v err=%v", v, err)
	}
	// Among equally relevant archive documents use publication date, then id;
	// an unrelated fresh report cannot displace a matching archive document.
	_, err = f.pool.Exec(t.Context(), `UPDATE analytics_docs SET stale=true WHERE id='labor';
	 INSERT INTO analytics_docs(id,title,published_on,topic,factors,file_name,pages,stale)
	 VALUES('a-rates','Равная дата','2026-10-25','key_rate','{key_rate}','a.pdf',1,true);
	 INSERT INTO analytics_chunks(doc_id,page,kind,origin,content) VALUES('a-rates',1,'text','ocr','Текст равной даты.')`)
	if err != nil {
		t.Fatal(err)
	}
	v, err = f.srv.loadBankMaterial(t.Context(), u, "")
	if err != nil || v.Material.ID != "a-rates" || !v.Material.Stale || v.Material.PublishedOn != "2026-10-25" {
		t.Fatalf("stable archive ordering=%+v err=%v", v, err)
	}
	_, err = f.pool.Exec(t.Context(), `UPDATE company_profiles SET features='{"exposures":[{"factor":"inflation","weight":10,"basis":["generic"],"reasons":["общая причина"]}]}' WHERE company_id='C1'`)
	if err != nil {
		t.Fatal(err)
	}
	v, err = f.srv.loadBankMaterial(t.Context(), u, "")
	if err != nil || v.Material != nil || v.CorpusVersion == "" {
		t.Fatalf("empty=%+v err=%v", v, err)
	}
	for _, tc := range []struct {
		u  User
		id string
	}{{u, "missing"}, {User{CompanyID: "missing", Role: "cfo"}, ""}} {
		if _, err = f.srv.loadBankMaterial(t.Context(), tc.u, tc.id); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("missing err=%v", err)
		}
	}
}

func TestBankMaterialCompleteContentAndExplicitLimit(t *testing.T) {
	f := bankMaterialFixture(t)
	u := User{CompanyID: "C1", Role: "treasurer"}
	long := strings.Repeat("Полный текст. ", 1000) + "ФИНАЛЬНАЯ ФРАЗА"
	_, err := f.pool.Exec(t.Context(), `UPDATE analytics_chunks SET content=$1 WHERE doc_id='rates' AND origin='ocr' AND kind='text'`, long)
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.srv.loadBankMaterial(t.Context(), u, "rates")
	if err != nil || v.Material.Fragments[0].Text != long {
		t.Fatalf("full passage len=%d err=%v", len(long), err)
	}
	version := v.CorpusVersion
	_, err = f.pool.Exec(t.Context(), `UPDATE analytics_chunks SET page=3 WHERE doc_id='rates' AND origin='ocr' AND kind='text'`)
	if err != nil {
		t.Fatal(err)
	}
	v, err = f.srv.loadBankMaterial(t.Context(), u, "rates")
	if err != nil || v.CorpusVersion == version {
		t.Fatalf("provenance must change version err=%v", err)
	}
	_, err = f.pool.Exec(t.Context(), `UPDATE analytics_chunks SET content=repeat('X',$1) WHERE doc_id='rates' AND origin='ocr' AND kind='text'`, bankMaterialMaxBytes+1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.srv.loadBankMaterial(t.Context(), u, "rates"); !errors.Is(err, errBankMaterialTooLarge) {
		t.Fatalf("oversized err=%v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/analytics/docs/rates", nil)
	req.SetPathValue("id", "rates")
	rec := httptest.NewRecorder()
	f.srv.bankMaterialDetail(rec, req, u)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "bank_material_too_large") {
		t.Fatalf("limit status=%d %s", rec.Code, rec.Body.String())
	}
}

func TestBankMaterialFactorsRequireCompanyMatch(t *testing.T) {
	f := profile.Features{Exposures: []profile.Exposure{{Factor: "logistics", Weight: 1, Reasons: []string{"отрасль"}, Basis: []string{"okved"}}, {Factor: "inflation", Weight: 1, Reasons: []string{"любая компания"}, Basis: []string{"generic"}}}}
	if score, reasons := bankMaterialRelevance(f, "hr_director", []string{"labor_market", "inflation"}); score != 0 || len(reasons) != 0 {
		t.Fatalf("role or generic-only creates relevance: %v %v", score, reasons)
	}
	a, _ := bankMaterialRelevance(f, "logistics_head", []string{"logistics"})
	b, _ := bankMaterialRelevance(f, "cfo", []string{"logistics"})
	if a <= b || b <= 0 {
		t.Fatalf("matched role priority a=%v b=%v", a, b)
	}
}

func TestBankMaterialAuthenticatedRoutesWithoutNewsOrInsight(t *testing.T) {
	f := bankMaterialFixture(t)
	h := f.srv.Handler()
	cookie := &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, "c1_cfo")}
	for _, path := range []string{"/api/analytics/recommended", "/api/analytics/docs/rates"} {
		if code, body := call(t, h, http.MethodGet, path, "", "", nil); code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated route %s=%d %s", path, code, body)
		}
		code, body := call(t, h, http.MethodGet, path+"?company_id=C2&user_role=hr_director", "", "", cookie)
		var v bankMaterialView
		if code != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil || v.CompanyID != "C1" || v.UserRole != "cfo" || v.Material == nil || v.Material.ID != "rates" {
			t.Fatalf("authenticated route %s=%d %s", path, code, body)
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.AddCookie(cookie)
		req.Header.Set("X-Alfa-Company", "C2")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "session_context_changed") {
			t.Fatalf("bound company context %s=%d %s", path, rec.Code, rec.Body.String())
		}
	}
	// The complete HTTP path can render the material with no news or analysis.
	var news, insights, usage int
	if err := f.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM news),(SELECT count(*) FROM insights),(SELECT count(*) FROM llm_usage)`).Scan(&news, &insights, &usage); err != nil || news != 0 || insights != 0 || usage != 0 {
		t.Fatalf("unexpected generation: news=%d insights=%d usage=%d err=%v", news, insights, usage, err)
	}
}
