package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestInsightFeedbackCanBeCleared(t *testing.T) {
	f := newFixture(t)
	_, id := realSavedPublication(t, f, "Материал с сохранённым разбором", 0.5, true)
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO users(login, display_name, role, company_id) VALUES
		('colleague', 'Коллега', 'cfo', 'C1'), ('other_company', 'Другой пользователь', 'cfo', 'C2')`); err != nil {
		t.Fatal(err)
	}
	cookie := func(login string) *http.Cookie {
		return &http.Cookie{Name: sessionCookie, Value: f.srv.seal(purposeSession, login)}
	}
	user, colleague := cookie("c1_cfo"), cookie("colleague")
	path := fmt.Sprintf("/api/insights/%d", id)
	handler := f.srv.Handler()
	post := func(path, payload string, cookie *http.Cookie, want int) {
		t.Helper()
		if code, raw := call(t, handler, http.MethodPost, path+"/feedback", "", payload, cookie); code != want {
			t.Fatalf("POST %s/feedback %s: got %d, want %d, body %s", path, payload, code, want, raw)
		}
	}
	feedback := func(cookie *http.Cookie) insightView {
		t.Helper()
		code, raw := call(t, handler, http.MethodGet, path, "", "", cookie)
		var view insightView
		if code != http.StatusOK || json.Unmarshal([]byte(raw), &view) != nil {
			t.Fatalf("GET %s: %d %s", path, code, raw)
		}
		return view
	}

	post(path, `{"rating":1,"reason":"useful"}`, colleague, http.StatusNoContent)
	post(path, `{"rating":-1,"reason":"wrong_facts"}`, user, http.StatusNoContent)
	post(path, `{"rating":1,"reason":"useful"}`, user, http.StatusNoContent)
	post(path, `{}`, user, http.StatusBadRequest)
	post(path, `{"rating":null}`, user, http.StatusBadRequest)
	if view := feedback(user); view.Feedback == nil || *view.Feedback != 1 || view.FeedbackReason != "useful" {
		t.Fatalf("expected latest positive rating and reason, got %+v", view)
	}
	post(path, `{"rating":0}`, cookie("other_company"), http.StatusNotFound)

	status, _, saved := modeRequest(t, f, http.MethodPost, "/api/session/mode", `{"mode":"saved"}`, user, nil)
	if status != http.StatusOK || saved == nil {
		t.Fatalf("open saved mode: %d", status)
	}
	_, lateID := realSavedPublication(t, f, "Материал вне снимка", 0.5, true)
	if _, err := f.pool.Exec(t.Context(), `UPDATE insights SET created_at=now()+interval '1 day' WHERE id=$1`, lateID); err != nil {
		t.Fatal(err)
	}
	post(fmt.Sprintf("/api/insights/%d", lateID), `{"rating":0}`, saved, http.StatusNotFound)
	post(path, `{"rating":0}`, saved, http.StatusNoContent)
	post(path, `{"rating":0}`, saved, http.StatusNoContent)
	if view := feedback(saved); view.Feedback != nil || view.FeedbackReason != "" {
		t.Fatalf("clearing rating left feedback: %+v", view)
	}
	if view := feedback(colleague); view.Feedback == nil || *view.Feedback != 1 || view.FeedbackReason != "useful" {
		t.Fatalf("clearing rating changed the colleague's feedback: %+v", view)
	}
}
