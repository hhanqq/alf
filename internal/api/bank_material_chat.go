package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"alf/internal/mlapi"
	"alf/internal/production"
	"github.com/jackc/pgx/v5"
)

// handleBankMaterialChat discusses a stored bank document directly. The request
// carries a question and optional UI session history, never trusted document text.
func (s *Server) handleBankMaterialChat(w http.ResponseWriter, r *http.Request, u User) {
	id := r.PathValue("id")
	if strings.TrimSpace(id) == "" || len(id) > 200 {
		httpError(w, http.StatusBadRequest, "неверный идентификатор материала")
		return
	}
	var req struct {
		Question string              `json:"question"`
		History  []mlapi.ChatMessage `json:"history"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || strings.TrimSpace(req.Question) == "" || utf8.RuneCountInString(req.Question) > 4000 {
		httpError(w, http.StatusBadRequest, "вопрос должен содержать от 1 до 4000 символов")
		return
	}
	// Distinguish an unavailable company profile from an unknown bank document.
	if _, _, err := s.companyFeatures(r.Context(), u.CompanyID); errors.Is(err, pgx.ErrNoRows) {
		httpError(w, http.StatusUnprocessableEntity, "профиль выбранной компании недоступен")
		return
	} else if err != nil {
		s.serverError(w, r, err)
		return
	}
	res, err := s.answerBankMaterialChat(r.Context(), u, id, strings.TrimSpace(req.Question), sanitizeHistory(req.History))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpError(w, http.StatusNotFound, "материал банка не найден")
	case errors.Is(err, errBankMaterialTooLarge), errors.Is(err, errChatContext):
		httpError(w, http.StatusUnprocessableEntity, "материал слишком объёмный для одного ответа; текст сохранён без сокращений")
	case errors.Is(err, errChatML):
		httpError(w, http.StatusBadGateway, "ML-сервис не ответил, попробуйте позже")
	case err != nil:
		s.serverError(w, r, err)
	default:
		writeJSON(w, res)
	}
}

func (s *Server) answerBankMaterialChat(ctx context.Context, u User, id, question string, history []mlapi.ChatMessage) (res chatResult, retErr error) {
	view, err := s.loadBankMaterial(ctx, u, id)
	if err != nil {
		return res, err
	}
	if view.Material == nil || len(view.Material.Fragments) == 0 {
		return res, pgx.ErrNoRows
	}
	f, _, err := s.companyFeatures(ctx, u.CompanyID)
	if err != nil {
		return res, err
	}
	// A chat run needs no story, news, generated insight or artificial collection.
	err = s.db.QueryRow(ctx, `INSERT INTO agent_runs (company_id,user_id,user_role,kind) VALUES ($1,$2,$3,'chat') RETURNING id`, u.CompanyID, u.ID, u.Role).Scan(&res.RunID)
	if err != nil {
		return res, err
	}
	defer func() { s.finishRun(res.RunID, retErr) }()
	resp, err := s.ml.Chat(ctx, mlapi.ChatRequest{
		RunID: res.RunID, CompanyID: u.CompanyID, UserRole: u.Role, AnalyticsDocID: id,
		Question: question, History: history,
		Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(res.RunID)},
	})
	if err == nil && !production.ModelAllowed(resp.Model) {
		err = errLegacyOutput
	}
	if err != nil {
		s.log.Error("bank material chat", "run", res.RunID, "err", err)
		if contextCapacityMessage(err) != "" {
			return res, errChatContext
		}
		return res, errChatML
	}
	// Resolve only current-company feature refs and the actual selected passages.
	// A valid ref to another bank document is still outside this discussion.
	var refs []string
	for _, claim := range resp.Claims {
		for _, ref := range claim.Sources {
			if strings.HasPrefix(ref, "feature:") {
				refs = append(refs, ref)
			}
		}
	}
	known, err := s.resolve(ctx, refs, f, u.Role)
	if err != nil {
		return res, err
	}
	material := view.Material
	for _, fragment := range material.Fragments {
		text := fragment.Text
		if fragment.Origin == "digest" {
			text = "Пересказ команды по материалу банка, не прямая цитата. " + text
		}
		known[fragment.Ref] = Source{Ref: fragment.Ref, Kind: "analytics", Title: material.Title, Text: text, Date: material.PublishedOn, Page: fragment.Page, Stale: material.Stale}
	}
	check := mlapi.Insight{WhatHappened: resp.Claims}
	res.Validation = filterClaims(&check, known)
	resp.Claims = check.WhatHappened
	res.Sources = map[string]Source{}
	for _, claim := range resp.Claims {
		for _, ref := range claim.Sources {
			res.Sources[ref] = known[ref]
		}
	}
	res.Response = resp
	return res, nil
}
