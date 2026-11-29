package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"alf/internal/mlapi"
)

func TestClarificationScopeAndRebuild(t *testing.T) {
	f := newInsightFixture(t)
	ctx := t.Context()
	var original int64
	err := f.srv.db.QueryRow(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version) VALUES('C1','cfo',1,'h1','{"risks":[{"text":"Прежний риск"}],"opportunities":[]}', 'analyst','v') RETURNING id`).Scan(&original)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.srv.db.Exec(ctx, `INSERT INTO news_enrichment(news_id,factors) VALUES(7,'{key_rate}')`)
	if err != nil {
		t.Fatal(err)
	}
	send := func(u User, seq int, topic, statement string, previous ...string) int {
		replaces := ""
		if len(previous) > 0 {
			replaces = previous[0]
		}
		body := fmt.Sprintf(`{"request_id":"00000000-0000-0000-0000-%012d","subject":"Кредит","statement":%q,"topic":%q,"replaces":%q}`, seq, statement, topic, replaces)
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.SetPathValue("id", strconv.FormatInt(original, 10))
		w := httptest.NewRecorder()
		f.srv.saveClarification(w, req, u)
		return w.Code
	}
	other := f.user
	other.Role = "ceo"
	if got := send(other, 1, "", "Один платёж"); got != 404 {
		t.Fatalf("foreign role: %d", got)
	}
	for _, submission := range []struct {
		seq         int
		topic, text string
		want        int
	}{
		{1, "", "Один платёж", 200}, {1, "", "Один платёж", 200}, {1, "", "Другая сумма", 409},
		{2, "key_rate", "Ставка фиксирована по договору А", 200},
	} {
		if got := send(f.user, submission.seq, submission.topic, submission.text); got != submission.want {
			t.Fatalf("submission %+v: %d", submission, got)
		}
	}
	facts, err := currentClarifications(ctx, f.srv.db, f.user, 1, 7)
	if err != nil || len(facts.Facts) != 2 {
		t.Fatalf("facts %+v, %v", facts, err)
	}
	others, err := currentClarifications(ctx, f.srv.db, other, 2, 7)
	if err != nil || len(others.Facts) != 1 || others.Facts[0].Topic != "key_rate" {
		t.Fatalf("future matching event %+v, %v", others, err)
	}
	unrelated, err := currentClarifications(ctx, f.srv.db, other, 2, 8)
	if err != nil || len(unrelated.Facts) != 0 {
		t.Fatalf("unrelated %+v, %v", unrelated, err)
	}
	other.CompanyID = "C2"
	foreign, err := currentClarifications(ctx, f.srv.db, other, 1, 7)
	if err != nil || len(foreign.Facts) != 0 {
		t.Fatalf("foreign facts %+v, %v", foreign, err)
	}
	close(f.ml.release)
	result := f.open(ctx)
	if !strings.Contains(result, "event: done") {
		t.Fatal(result)
	}
	var revised int64
	var applied []mlapi.ConfirmedFact
	err = f.srv.db.QueryRow(ctx, "SELECT id,applied_context FROM insights WHERE context_key<>''").Scan(&revised, &applied)
	if err != nil || revised == original || len(applied) != 2 {
		t.Fatalf("revision %d: %+v %v", revised, applied, err)
	}
	for _, id := range []int64{original, revised} {
		req := httptest.NewRequest("GET", "/", nil)
		req.SetPathValue("id", strconv.FormatInt(id, 10))
		w := httptest.NewRecorder()
		f.srv.getInsight(w, req, f.user)
		var view insightView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.CurrentContext) != 2 {
			t.Fatalf("read %d: %s", id, w.Body.String())
		}
		if id == original && len(view.AppliedContext) != 0 {
			t.Fatal("archive was rewritten")
		}
		if id == revised && (len(view.AppliedContext) != 2 || len(view.PreviousImpact) != 1 || view.Sources[facts.Facts[0].Ref].Text != facts.Facts[0].Statement) {
			t.Fatal("missing comparison or provenance", view)
		}
	}
	// A previous release can still upsert its own cache entry after an application rollback.
	var legacyID int64
	err = f.srv.db.QueryRow(ctx, `INSERT INTO insights(company_id,user_role,story_id,profile_hash,payload,model,prompt_version)
		VALUES('C1','cfo',1,'h1','{}','analyst','legacy') ON CONFLICT(story_id,profile_hash,user_role)
		DO UPDATE SET payload=excluded.payload RETURNING id`).Scan(&legacyID)
	if err != nil || legacyID != original {
		t.Fatalf("legacy cache write: %d, %v", legacyID, err)
	}
	var readable bool
	err = f.srv.db.QueryRow(ctx, "SELECT applied_context <> '[]'::jsonb FROM insights WHERE id=$1", revised).Scan(&readable)
	if err != nil || !readable {
		t.Fatalf("revised analysis after legacy write: %v, %v", readable, err)
	}
	old := applied[1].Ref
	if got := send(f.user, 3, "key_rate", "Ставка меняется раз в год"); got != 409 {
		t.Fatalf("unconfirmed replacement: %d", got)
	}
	if got := send(f.user, 4, "key_rate", "Ставка меняется раз в год", old); got != 200 {
		t.Fatalf("replacement: %d", got)
	}
	if got := send(f.user, 5, "key_rate", "Устаревшая правка", old); got != 409 {
		t.Fatalf("lost update: %d", got)
	}
	now, err := currentClarifications(ctx, f.srv.db, f.user, 1, 7)
	if err != nil || len(now.Facts) != 2 || now.Facts[1].Statement != "Ставка меняется раз в год" {
		t.Fatalf("current: %+v %v", now, err)
	}
	_, err = f.srv.db.Exec(ctx, "UPDATE insight_clarifications SET valid_until=CURRENT_DATE-1 WHERE 'feature:clarification.'||id=$1", now.Facts[1].Ref)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := currentClarifications(ctx, f.srv.db, f.user, 1, 7)
	if err != nil || len(expired.Facts) != 1 || expired.Facts[0].Topic != "" || expired.Key == now.Key {
		t.Fatalf("expired: %+v %v", expired, err)
	}

}

func TestChangedClarificationRejectsInFlightInsight(t *testing.T) {
	f := newInsightFixture(t)
	ctx := t.Context()
	result := make(chan string, 1)
	go func() { result <- f.open(ctx) }()
	<-f.ml.started
	_, err := f.srv.db.Exec(ctx, `INSERT INTO insight_clarifications(company_id,user_id,user_role,story_id,request_id,subject,statement)
		VALUES('C1',$1,'cfo',1,'00000000-0000-0000-0000-000000000001','Кредит','Ставка фиксирована')`, f.user.ID)
	close(f.ml.release)
	if err != nil {
		t.Fatal(err)
	}
	if got := <-result; !strings.Contains(got, "Уточнения изменились") || strings.Contains(got, "event: done") {
		t.Fatal(got)
	}
	var count int
	if err := f.srv.db.QueryRow(ctx, "SELECT count(*) FROM insights").Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale insights: %d, %v", count, err)
	}
}
