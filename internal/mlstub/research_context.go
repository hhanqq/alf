package mlstub

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"alf/internal/mlapi"
)

// Absence of the new tool on an older host is compatible; other failures remain visible.
func relatedPublications(ctx context.Context, t *tools) ([]mlapi.ToolNews, error) {
	items, err := toolGet[[]mlapi.ToolNews](ctx, t, "related_news", nil)
	if err != nil {
		if strings.Contains(err.Error(), "status 404:") {
			return []mlapi.ToolNews{}, nil
		}
		return nil, err
	}
	out := make([]mlapi.ToolNews, 0, min(4, len(items)))
	for _, item := range items {
		if item.ID <= 0 || item.Ref != fmt.Sprintf("news:%d", item.ID) || strings.TrimSpace(item.Title) == "" || slices.ContainsFunc(out, func(other mlapi.ToolNews) bool { return other.Ref == item.Ref }) {
			continue
		}
		out = append(out, item)
		if len(out) == 4 {
			break
		}
	}
	return out, nil
}
func relatedPublicationClaim(item mlapi.ToolNews) mlapi.Claim {
	date := ""
	if !item.PublishedAt.IsZero() {
		date = ", " + item.PublishedAt.Format("02.01.2006")
	}
	return mlapi.Claim{Text: fmt.Sprintf("Публикация по теме: «%s» (%s%s).", item.Title, item.Source, date), Kind: mlapi.KindFact, Sources: []string{item.Ref}}
}

func reportQuestion(query string) bool {
	return containsAny(query, "разберите найденную", "разобрать новость", "общий разбор", "подготовь отч", "подготовьте отч", "что произошло", "что изменилось", "что стоит проверить", "что проверить", "как это повлияет", "какое влияние", "что это значит")
}

// A rules-stub report uses its existing, sourced interpretation, not an unrelated bank excerpt.
func insightReport(ctx context.Context, t *tools, req mlapi.ChatRequest) (mlapi.ChatResponse, error) {
	resp := mlapi.ChatResponse{Claims: []mlapi.Claim{}, SuggestedQuestions: []string{"Какие условия компании стоит проверить?", "На каких источниках основан разбор?", "Что известно, а что пока требует подтверждения?"}}
	blocks := []struct {
		title  string
		claims []mlapi.Claim
	}{{"Что произошло", req.Insight.WhatHappened}, {"Значение для компании", req.Insight.WhyItMatters}, {"Риски", req.Insight.Risks}, {"Возможности", req.Insight.Opportunities}, {"Что стоит проверить", req.Insight.Actions}, {"Позиция Альфа-Банка", req.Insight.BankView}}
	var sections []string
	for _, block := range blocks {
		var lines []string
		for _, claim := range block.claims {
			if strings.TrimSpace(claim.Text) == "" || len(claim.Sources) == 0 {
				continue
			}
			if !slices.ContainsFunc(resp.Claims, func(existing mlapi.Claim) bool {
				return existing.Kind == claim.Kind && existing.Text == claim.Text && slices.Equal(existing.Sources, claim.Sources)
			}) {
				resp.Claims = append(resp.Claims, claim)
			}
			lines = append(lines, claim.Text)
		}
		if len(lines) > 0 {
			sections = append(sections, block.title+"\n"+strings.Join(lines, "\n"))
		}
	}
	related, err := relatedPublications(ctx, t)
	if err != nil {
		return resp, err
	}
	var relatedLines []string
	for _, item := range related {
		claim := relatedPublicationClaim(item)
		if !slices.ContainsFunc(resp.Claims, func(existing mlapi.Claim) bool { return slices.Equal(existing.Sources, claim.Sources) }) {
			resp.Claims = append(resp.Claims, claim)
			relatedLines = append(relatedLines, claim.Text)
		}
	}
	if len(relatedLines) > 0 {
		sections = append(sections, "Публикации для контекста\n"+strings.Join(relatedLines, "\n")+"\nБлизость публикаций по теме не подтверждает каждое утверждение исходной новости.")
	}
	if len(req.Insight.Limitations) > 0 {
		sections = append(sections, "Ограничения\n"+strings.Join(req.Insight.Limitations, "\n"))
	}
	if len(sections) == 0 {
		resp.Answer = "Недостаточно материалов для разбора. Уточните новость или выберите другую публикацию."
	} else {
		resp.Answer = strings.Join(sections, "\n\n")
	}
	t.logStep(ctx, mlapi.LogStep{Kind: "check", Title: "Основания ответа", Detail: fmt.Sprintf("Утверждений с источниками: %d. Ответ собран правилами из найденной публикации и подготовленного разбора", len(resp.Claims)), Model: stubModel})
	return resp, nil
}
