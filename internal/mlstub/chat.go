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
func (a Agent) Chat(ctx context.Context, req mlapi.ChatRequest) (mlapi.ChatResponse, error) {
	t := newTools(req.Tools)
	q := strings.ToLower(req.Question)
	resp := mlapi.ChatResponse{
		Claims: []mlapi.Claim{},
		SuggestedQuestions: []string{
			"Как менялся курс юаня за последний месяц?",
			"Какой прогноз ключевой ставки у банка?",
			"Кто крупнейшие получатели моих платежей?",
			"На какие источники опирается вывод?",
		},
	}
	t.logStep(ctx, mlapi.LogStep{Kind: "plan", Title: "Вопрос пользователя", Detail: req.Question, Model: stubModel})

	switch {
	case reportQuestion(q):
		return insightReport(ctx, t, req)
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

	// Платежи показывают денежное взаимодействие, а не тип отношений: вопрос про поставщиков отвечаем
	// получателями платежей, про покупателей и клиентов — отправителями, и говорим об этом прямо.
	case paymentDirection(q) != "":
		direction := paymentDirection(q)
		cps, err := toolGet[[]mlapi.ToolCounterparty](ctx, t, "counterparties", url.Values{"direction": {direction}, "limit": {"5"}})
		if err != nil {
			return resp, err
		}
		if len(cps) == 0 {
			resp.Answer = "По данным платежей контрагенты не найдены."
			return resp, nil
		}
		title, share := "Крупнейшие получатели ваших платежей", "платежей"
		if direction == "senders" {
			title, share = "Крупнейшие отправители платежей вам", "поступлений"
		}
		var lines []string
		for _, c := range cps {
			line := fmt.Sprintf("%s — %s, %.0f%% %s", c.ID, cmp(c.OkvedName, "отрасль неизвестна"), c.Share*100, share)
			lines = append(lines, line)
			resp.Claims = append(resp.Claims, mlapi.Claim{Text: line, Kind: mlapi.KindFact, Sources: []string{c.Ref}})
		}
		resp.Answer = title + " (без переводов самой компании): " + strings.Join(lines, "; ") +
			". Платёж подтверждает денежное взаимодействие, но не говорит о характере отношений (поставка, аренда, заём и т. п.)."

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
		if len(req.Insight.WhatHappened) > 0 {
			return insightReport(ctx, t, req)
		}
		chunks, err := a.Search.Find(ctx, t, req.Question, "", 2)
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

// paymentDirection — список контрагентов для вопроса: senders для покупателей, клиентов и отправителей,
// recipients для поставщиков, получателей и контрагентов вообще; пусто — вопрос не о контрагентах.
func paymentDirection(q string) string {
	switch {
	case containsAny(q, "покупат", "клиент", "отправител"):
		return "senders"
	case containsAny(q, "поставщ", "получател", "контрагент"):
		return "recipients"
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
