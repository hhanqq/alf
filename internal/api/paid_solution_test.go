package api

import (
	"alf/internal/mlapi"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestPaidSolutionRequiresPublishedEventAndFullCompanyFact(t *testing.T) {
	const news = "Центральный банк сохранил ключевую ставку."
	const fact = "По действующему рублёвому кредиту в российском банке плавающая ставка."
	for _, tc := range []struct {
		name, source, quote, event, id string
		want                           bool
	}{
		{"confirmed", fact, fact, "news:7", "rate-option", true},
		{"fixed", "По рублёвому кредиту ставка фиксирована.", "По рублёвому кредиту ставка фиксирована.", "news:7", "rate-option", false},
		{"hypothesis", "Если у нас есть рублёвый кредит с плавающей ставкой.", "Если у нас есть рублёвый кредит с плавающей ставкой.", "news:7", "rate-option", false},
		{"partial", "Не подтверждено: " + fact, fact, "news:7", "rate-option", false},
		{"foreign event", fact, fact, "news:8", "rate-option", false},
		{"foreign product", fact, fact, "news:7", "https://example.org", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := "feature:clarification.1"
			known := map[string]Source{ref: {Kind: "feature", Text: tc.source}, "news:7": {Kind: "news", Text: news}}
			c := mlapi.Claim{Kind: mlapi.KindModel, Text: "Процентные расходы связаны со ставкой.", Sources: []string{ref, "news:7"},
				PaidSolution: &mlapi.PaidSolution{ProductID: tc.id, Event: mlapi.ProductProof{Ref: tc.event, Quote: news}, Company: []mlapi.ProductProof{{Ref: ref, Quote: tc.quote}}}}
			ins := mlapi.Insight{Risks: []mlapi.Claim{c}}
			got := filterPaidProducts(&ins, "news:7", known)
			if (got != nil) != tc.want || (ins.Risks[0].PaidSolution != nil) != tc.want {
				t.Fatal("wrong product decision", got)
			}
		})
	}
}

func TestSavedProductDisappearsWhenCompanyContextChanges(t *testing.T) {
	f := newInsightFixture(t)
	ctx := t.Context()
	const event = "ЦБ сохранил ключевую ставку."
	const statement = "По действующему рублёвому кредиту в российском банке плавающая ставка."
	if _, err := f.srv.db.Exec(ctx, "UPDATE news SET title=$1 WHERE id=7", event); err != nil {
		t.Fatal(err)
	}
	_, err := f.srv.db.Exec(ctx, `INSERT INTO insight_clarifications(company_id,user_id,user_role,story_id,request_id,topic,subject,statement)
		VALUES('C1',$1,'cfo',1,'00000000-0000-0000-0000-000000000019','key_rate','Кредит',$2)`, f.user.ID, statement)
	if err != nil {
		t.Fatal(err)
	}
	current, err := currentClarifications(ctx, f.srv.db, f.user, 1, 7)
	if err != nil || len(current.Facts) != 1 {
		t.Fatal(current, err)
	}
	ref := current.Facts[0].Ref
	c := mlapi.Claim{Kind: mlapi.KindModel, Text: "Компании требуется ограничить рост процентных платежей.", Sources: []string{"news:7", ref},
		PaidSolution: &mlapi.PaidSolution{ProductID: "rate-option", Event: mlapi.ProductProof{Ref: "news:7", Quote: event}, Company: []mlapi.ProductProof{{Ref: ref, Quote: statement}}}}
	ins := mlapi.Insight{Model: "analyst", Risks: []mlapi.Claim{c}}
	result, err := f.srv.db.Exec(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,model,prompt_version,payload,applied_context,context_key)
		VALUES('C1','cfo',1,'h1','analyst','insight-v8',$1,$2,$3)`, ins, current.Facts, current.Key)
	if err != nil || result.RowsAffected() != 1 {
		t.Fatal(err)
	}
	var id int64
	if err = f.srv.db.QueryRow(ctx, "SELECT id FROM insights").Scan(&id); err != nil {
		t.Fatal(err)
	}
	read := func() *mlapi.PaidSolution {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", strconv.FormatInt(id, 10))
		w := httptest.NewRecorder()
		f.srv.getInsight(w, r, f.user)
		var view insightView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Insight.Risks) != 1 {
			t.Fatal(w.Code, w.Body.String())
		}
		return view.Insight.Risks[0].PaidSolution
	}
	if got := read(); got == nil || got.ProductID != "rate-option" {
		t.Fatal("missing supported offer", got)
	}
	_, err = f.srv.db.Exec(ctx, `INSERT INTO insight_clarifications(company_id,user_id,user_role,story_id,request_id,topic,subject,statement)
		VALUES('C1',$1,'cfo',1,'00000000-0000-0000-0000-000000000020','key_rate','Кредит','Ставка фиксирована до погашения.')`, f.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(); got != nil {
		t.Fatal("outdated offer", got)
	}
}
