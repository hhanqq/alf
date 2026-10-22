package mlstub

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"alf/internal/mlapi"
	"alf/internal/taxonomy"
)

// Chat отвечает на уточняющий вопрос: выбирает инструмент по ключевым словам вопроса.
func (Agent) Chat(ctx context.Context, req mlapi.ChatRequest) (mlapi.ChatResponse, error) {
	t := newTools(req.Tools)
	q := strings.ToLower(req.Question)
	resp := mlapi.ChatResponse{
		Claims: []mlapi.Claim{},
		SuggestedQuestions: []string{
			"Как менялся курс юаня за последний месяц?",
			"Какой прогноз ключевой ставки у банка?",
			"Кто мои крупнейшие поставщики?",
			"На какие источники опирается вывод?",
		},
	}
	t.logStep(ctx, mlapi.LogStep{Kind: "plan", Title: "Вопрос пользователя", Detail: req.Question, Model: stubModel})

	switch {
	case containsAny(q, "курс", "валют", "юан", "доллар", "евро"):
		indicator := "usd_rub"
		switch {
		case containsAny(q, "юан"):
			indicator = "cny_rub"
		case containsAny(q, "евро"):
			indicator = "eur_rub"
		}
		m, err := toolGet[mlapi.ToolMarket](ctx, t, "market_data", url.Values{"indicator": {indicator}, "days": {"30"}})
		if err != nil {
			return resp, err
		}
		if len(m.Points) == 0 {
			resp.Answer = "Рыночных данных по этой валюте пока нет."
			return resp, nil
		}
		fact := marketFact(m)
		resp.Answer = fact
		resp.Claims = append(resp.Claims, mlapi.Claim{Text: fact, Kind: mlapi.KindFact, Sources: []string{m.Ref}})
		fc, err := toolGet[[]mlapi.ToolForecast](ctx, t, "bank_forecasts", url.Values{"indicator": {strings.Replace(indicator, "_rub", "_rub_eop", 1)}})
		if err != nil {
			return resp, err
		}
		for _, f := range fc {
			text := fmt.Sprintf("Прогноз Альфа-Банка: %s %s — %s.", taxonomy.IndicatorTitle[f.Indicator], f.Period, formatValue(f.Value, f.Unit))
			resp.Answer += " " + text
			resp.Claims = append(resp.Claims, mlapi.Claim{Text: text, Kind: mlapi.KindAnalytics, Sources: []string{f.Ref}})
		}

	case containsAny(q, "ставк"):
		m, err := toolGet[mlapi.ToolMarket](ctx, t, "market_data", url.Values{"indicator": {"key_rate"}, "days": {"90"}})
		if err != nil {
			return resp, err
		}
		if len(m.Points) > 0 {
			fact := marketFact(m)
			resp.Answer = fact
			resp.Claims = append(resp.Claims, mlapi.Claim{Text: fact, Kind: mlapi.KindFact, Sources: []string{m.Ref}})
		}
		for _, ind := range []string{"key_rate_eop", "key_rate_avg"} {
			fc, err := toolGet[[]mlapi.ToolForecast](ctx, t, "bank_forecasts", url.Values{"indicator": {ind}})
			if err != nil {
				return resp, err
			}
			for _, f := range fc {
				text := fmt.Sprintf("Прогноз Альфа-Банка: %s %s — %s.", taxonomy.IndicatorTitle[f.Indicator], f.Period, formatValue(f.Value, f.Unit))
				resp.Answer += " " + text
				resp.Claims = append(resp.Claims, mlapi.Claim{Text: text, Kind: mlapi.KindAnalytics, Sources: []string{f.Ref}})
			}
		}

	case containsAny(q, "поставщ", "покупат", "контрагент", "клиент"):
		direction := "suppliers"
		if containsAny(q, "покупат", "клиент") {
			direction = "customers"
		}
		cps, err := toolGet[[]mlapi.ToolCounterparty](ctx, t, "counterparties", url.Values{"direction": {direction}, "limit": {"5"}})
		if err != nil {
			return resp, err
		}
		if len(cps) == 0 {
			resp.Answer = "По данным платежей контрагенты не найдены."
			return resp, nil
		}
		title := map[string]string{"suppliers": "Крупнейшие поставщики", "customers": "Крупнейшие покупатели"}[direction]
		var lines []string
		for _, c := range cps {
			line := fmt.Sprintf("%s — %s, %.0f%% оборота", c.ID, cmp(c.OkvedName, "отрасль неизвестна"), c.Share*100)
			lines = append(lines, line)
			resp.Claims = append(resp.Claims, mlapi.Claim{Text: line, Kind: mlapi.KindFact, Sources: []string{c.Ref}})
		}
		resp.Answer = title + " по данным платежей: " + strings.Join(lines, "; ") + "."

	case containsAny(q, "источник", "основан", "откуда"):
		var parts []string
		for _, block := range [][]mlapi.Claim{req.Insight.WhatHappened, req.Insight.BankView} {
			for _, c := range block {
				parts = append(parts, strings.Join(c.Sources, ", "))
				resp.Claims = append(resp.Claims, c)
			}
		}
		resp.Answer = "Вывод опирается на новость, признаки вашей компании и материалы Альфа-Банка. Источники: " + strings.Join(parts, "; ") + "."

	default:
		chunks, err := toolGet[[]mlapi.ToolChunk](ctx, t, "search_analytics", url.Values{"q": {req.Question}, "limit": {"2"}})
		if err != nil {
			return resp, err
		}
		if len(chunks) == 0 || chunks[0].Score < 0.78 {
			resp.Answer = "В аналитике банка нет материалов, отвечающих на этот вопрос. Попробуйте спросить про курс, ставку, контрагентов или источники вывода."
			return resp, nil
		}
		c := chunks[0]
		resp.Answer = fmt.Sprintf("По материалу «%s» (%s): %s", c.DocTitle, ruDate(c.PublishedOn), c.Content)
		resp.Claims = append(resp.Claims, mlapi.Claim{Text: c.Content, Kind: mlapi.KindAnalytics, Sources: []string{c.Ref}})
	}
	resp.Answer = strings.TrimSpace(resp.Answer)
	return resp, nil
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
