package api

import (
	"encoding/json"
	"net/http"

	"alf/internal/backgroundwork"
)

func (s *Server) backgroundWork(w http.ResponseWriter, r *http.Request, _ User) {
	w.Header().Set("Cache-Control", "no-store")
	status, err := backgroundwork.Read(r.Context(), s.db)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, status)
}

func (s *Server) changeBackgroundWork(w http.ResponseWriter, r *http.Request, _ User) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || input.Enabled == nil {
		httpError(w, http.StatusBadRequest, "Укажите, включена ли фоновая обработка")
		return
	}
	status, err := backgroundwork.Set(r.Context(), s.db, *input.Enabled)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, status)
}
