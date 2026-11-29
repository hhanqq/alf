package api

import (
	"context"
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

func (s *Server) setUserMode(ctx context.Context, u *User, mode string) error {
	if mode == modeSaved && u.SavedAt == nil {
		// Feed and publication timestamps are written by PostgreSQL. Capture the
		// cutoff on that same clock so a committed row cannot appear to be future.
		var cutoff time.Time
		if err := s.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&cutoff); err != nil {
			return err
		}
		cutoff = cutoff.UTC()
		u.SavedAt = &cutoff
	}
	if mode != modeSaved {
		u.SavedAt = nil
	}
	u.Mode = mode
	return nil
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
	if err := s.setUserMode(r.Context(), &u, input.Mode); err != nil {
		s.serverError(w, r, err)
		return
	}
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
	return r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/insights/") && (strings.HasSuffix(r.URL.Path, "/feedback") || strings.HasSuffix(r.URL.Path, "/clarifications"))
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
