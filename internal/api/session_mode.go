package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type requestModeKey struct{}

const modeLive = "live"
const modeSaved = "saved"

func sessionMode(value string) (string, bool) {
	if value == "" {
		return modeLive, true
	}
	return value, value == modeLive || value == modeSaved
}

func setUserMode(u *User, mode string) {
	u.Mode = mode
	if mode == modeSaved {
		if u.SavedAt == nil {
			now := time.Now().UTC()
			u.SavedAt = &now
		}
	} else {
		u.SavedAt = nil
	}
}

func (s *Server) selectSessionMode(w http.ResponseWriter, r *http.Request, u User) {
	var input struct {
		Mode string `json:"mode"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || (input.Mode != modeSaved && input.Mode != modeLive) {
		httpError(w, 400, "Выберите режим сохранённых материалов или живых источников")
		return
	}
	setUserMode(&u, input.Mode)
	s.setSession(w, u)
	writeJSON(w, u)
}

// Saved mode disables external retrieval/generation, not local bookmarking or feedback.
func savedModeAllows(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	switch r.URL.Path {
	case "/api/background-work", "/api/subscriptions/email", "/api/subscriptions/key-news", "/api/subscriptions/competitor", "/api/subscriptions/telegram", "/api/session/company", "/api/session/role", "/api/session/mode", "/api/session", "/api/collections", "/api/conversations":
		return true
	}
	return r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/insights/") && strings.HasSuffix(r.URL.Path, "/feedback")
}

func savedAtHeader(u User) string {
	if u.SavedAt == nil {
		return ""
	}
	return u.SavedAt.UTC().Format(time.RFC3339Nano)
}

func modeUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	writeJSON(w, map[string]string{"code": "mode_unavailable", "error": "В режиме сохранённых материалов модели и загрузка новых источников выключены. Переключитесь на живые источники."})
}

// The signed cutoff excludes newly ingested rows; it is not an immutable snapshot of scores.
func savedNewsSQL(alias string, u User) string {
	if u.Mode != modeSaved || u.SavedAt == nil {
		return ""
	}
	cutoff := u.SavedAt.UTC().Format(time.RFC3339Nano)
	return " AND " + alias + ".fetched_at<='" + cutoff + "'::timestamptz AND coalesce(" + alias + ".published_at," + alias + ".fetched_at)<='" + cutoff + "'::timestamptz "
}
func savedCreatedSQL(alias string, u User) string {
	if u.Mode != modeSaved || u.SavedAt == nil {
		return ""
	}
	return " AND " + alias + ".created_at<='" + u.SavedAt.UTC().Format(time.RFC3339Nano) + "'::timestamptz "
}
