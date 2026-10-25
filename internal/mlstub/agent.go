package mlstub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"alf/internal/mlapi"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

// Agent — детерминированный агент заглушки: план → инструменты и поиск → разбор → самопроверка.
// Данные компании — через Tool API, аналитика банка — через собственный индекс Search.
type Agent struct {
	Search     *Search
	NewsSearch *NewsSearch
}

// state — общий контекст запуска: результаты шагов, на которые опираются следующие шаги.
type state struct {
	news       mlapi.ToolNews
	related    []mlapi.ToolNews
	profile    mlapi.ToolProfile
	features   profile.Features
	relevance  mlapi.ToolRelevance
	factors    []string
	chunks     []mlapi.ToolChunk
	forecasts  []mlapi.ToolForecast
	markets    []mlapi.ToolMarket
	recipients []mlapi.ToolCounterparty
}

// Run выполняет запуск. emit получает шаги для SSE-потока.
func (a Agent) Run(ctx context.Context, req mlapi.InsightRequest, emit func(mlapi.Step)) (mlapi.Insight, error) {
	t := newTools(req.Tools)
	seq := 0
	step := func(kind, title, detail string) {
		seq++
		emit(mlapi.Step{Seq: seq, Kind: kind, Title: title, Detail: detail})
		if kind != "tool" { // вызовы инструментов backend журналирует сам
			t.logStep(ctx, mlapi.LogStep{Kind: kind, Title: title, Detail: detail, Model: stubModel})
		}
	}

	var (
		s   state
		err error
	)
	step("plan", "План анализа",
		"1) прочитать новость и её разметку; 2) загрузить профиль компании и причины релевантности; "+
			"3) найти позицию Альфа-Банка и прогнозы по затронутым факторам; 4) проверить рыночные данные; "+
			"5) собрать разбор и проверить, что у каждого вывода есть источник")

	if s.news, err = toolGet[mlapi.ToolNews](ctx, t, "news", nil); err != nil {
		return mlapi.Insight{}, err
	}
	step("tool", "Новость", s.news.Title)
	if s.related, err = relatedPublications(ctx, t); err != nil {
		return mlapi.Insight{}, err
	}
	if len(s.related) > 0 {
		step("tool", "Связанные публикации", fmt.Sprintf("Найдено публикаций для контекста: %d", len(s.related)))
	}

	if s.profile, err = toolGet[mlapi.ToolProfile](ctx, t, "company_profile", nil); err != nil {
		return mlapi.Insight{}, err
	}
	if err := json.Unmarshal(s.profile.Features, &s.features); err != nil {
		return mlapi.Insight{}, fmt.Errorf("profile features: %w", err)
	}
	step("tool", "Профиль компании", s.profile.Text)

	if s.relevance, err = toolGet[mlapi.ToolRelevance](ctx, t, "relevance", nil); err != nil {
		return mlapi.Insight{}, err
	}
	for _, m := range s.relevance.Matched {
		s.factors = append(s.factors, m.Factor)
	}
	if len(s.factors) == 0 && s.news.Enrichment != nil {
		s.factors = s.news.Enrichment.Factors
	}
	s.factors = s.factors[:min(3, len(s.factors))]
	step("tool", "Причины релевантности", fmt.Sprintf("скор %.2f; факторы: %s", s.relevance.Score, factorTitles(s.factors)))

	for _, f := range s.factors[:min(2, len(s.factors))] {
		chunks, err := a.Search.Find(ctx, t, s.news.Title, f, 2)
		if err != nil {
			return mlapi.Insight{}, err
		}
		s.chunks = appendChunks(s.chunks, chunks)
		for _, ind := range factorIndicators[f] {
			fc, err := toolGet[[]mlapi.ToolForecast](ctx, t, "bank_forecasts", url.Values{"indicator": {ind}})
			if err != nil {
				return mlapi.Insight{}, err
			}
			s.forecasts = append(s.forecasts, fc...)
		}
	}
	step("search", "Аналитика Альфа-Банка", fmt.Sprintf("найдено фрагментов: %d, прогнозов: %d", len(s.chunks), len(s.forecasts)))

	for _, ind := range marketIndicators(s.factors, s.features.AssumedCurrencies) {
		m, err := toolGet[mlapi.ToolMarket](ctx, t, "market_data", url.Values{"indicator": {ind}, "days": {"30"}})
		if err != nil {
			return mlapi.Insight{}, err
		}
		if len(m.Points) > 0 {
			s.markets = append(s.markets, m)
		}
	}
	if len(s.markets) > 0 {
		step("tool", "Рыночные данные ЦБ", fmt.Sprintf("показателей: %d", len(s.markets)))
	}

	if slices.ContainsFunc(s.factors, func(f string) bool {
		return f == taxonomy.Logistics || f == taxonomy.TradeSanctions || f == taxonomy.OilFuel || f == taxonomy.Metals
	}) {
		if s.recipients, err = toolGet[[]mlapi.ToolCounterparty](ctx, t, "counterparties",
			url.Values{"direction": {"recipients"}, "limit": {"3"}}); err != nil {
			return mlapi.Insight{}, err
		}
		step("tool", "Контрагенты по платежам", fmt.Sprintf("крупнейших получателей платежей: %d", len(s.recipients)))
	}

	ins := compose(s)

	// Самопроверка: если по факторам позиции банка не нашлось — расширяем поиск. Не нашлось и так —
	// bank_view остаётся пустым, а в ограничениях прямо сказано, что материалов банка по теме нет.
	if len(ins.BankView) == 0 {
		step("check", "Самопроверка: нет позиции Альфа-Банка", "повторный поиск в аналитике без фильтра по фактору")
		chunks, err := a.Search.Find(ctx, t, s.news.Title+". "+s.profile.Text, "", 3)
		if err != nil {
			return mlapi.Insight{}, err
		}
		for _, c := range chunks {
			if c.Score >= 0.8 {
				s.chunks = appendChunks(s.chunks, []mlapi.ToolChunk{c})
			}
		}
		step("search", "Повторный поиск в аналитике без фильтра по фактору", fmt.Sprintf("подходящих фрагментов: %d", len(s.chunks)))
		ins = compose(s)
	}
	switch problems := check(ins); {
	case len(problems) > 0:
		ins.Limitations = append(ins.Limitations, problems...)
		step("check", "Самопроверка: остались ограничения", strings.Join(problems, "; "))
	case len(ins.BankView) == 0:
		step("check", "Самопроверка пройдена", "у каждого вывода есть источник; материалов Альфа-Банка по теме нет — это указано в ограничениях")
	default:
		step("check", "Самопроверка пройдена", "у каждого вывода есть источник, позиция банка подтверждена материалами")
	}
	step("final", "Разбор готов", ins.Headline)
	return ins, nil
}

func appendChunks(dst, src []mlapi.ToolChunk) []mlapi.ToolChunk {
	for _, c := range src {
		if !slices.ContainsFunc(dst, func(d mlapi.ToolChunk) bool { return d.Ref == c.Ref }) {
			dst = append(dst, c)
		}
	}
	return dst
}

// marketIndicators — данные ЦБ для разбора. Курс выбирается по предполагаемой валюте расчётов (assumed_currencies):
// в данных ФТС валюты нет, она выведена из страны.
func marketIndicators(factors, assumedCurrencies []string) []string {
	var out []string
	if slices.Contains(factors, taxonomy.KeyRate) || slices.Contains(factors, taxonomy.Finance) {
		out = append(out, "key_rate")
	}
	if slices.Contains(factors, taxonomy.FX) || slices.Contains(factors, taxonomy.TradeSanctions) {
		switch {
		case slices.Contains(assumedCurrencies, "CNY"):
			out = append(out, "cny_rub")
		case slices.Contains(assumedCurrencies, "EUR"):
			out = append(out, "eur_rub")
		default:
			out = append(out, "usd_rub")
		}
	}
	return out
}

func compose(s state) mlapi.Insight {
	newsRef := s.news.Ref
	ins := mlapi.Insight{Model: stubModel, PromptVersion: promptVersion, Limitations: []string{}}

	ins.Headline = s.news.Title
	if len(s.factors) > 0 {
		ins.Headline = "Что это значит для вас: " + taxonomy.FactorTitle[s.factors[0]]
	}

	facts := []string{s.news.Title}
	if s.news.Enrichment != nil && len(s.news.Enrichment.KeyFacts) > 0 {
		facts = s.news.Enrichment.KeyFacts
	}
	for _, f := range facts {
		ins.WhatHappened = append(ins.WhatHappened, mlapi.Claim{Text: f, Kind: mlapi.KindFact, Sources: []string{newsRef}})
	}
	for _, related := range s.related {
		ins.WhatHappened = append(ins.WhatHappened, relatedPublicationClaim(related))
	}
	if len(s.related) > 0 {
		ins.Limitations = append(ins.Limitations, "Связанные публикации найдены по смысловой близости. Их совпадение по теме не подтверждает каждое утверждение основной новости.")
	}
	for _, m := range s.markets {
		ins.WhatHappened = append(ins.WhatHappened, mlapi.Claim{Text: marketFact(m), Kind: mlapi.KindFact, Sources: []string{m.Ref}})
	}

	for _, m := range s.relevance.Matched {
		if !slices.Contains(s.factors, m.Factor) {
			continue
		}
		ins.WhyItMatters = append(ins.WhyItMatters, mlapi.Claim{
			Text:    capitalize(m.Title) + ": " + strings.Join(m.Reasons, "; ") + ".",
			Kind:    mlapi.KindModel,
			Sources: []string{m.Ref, newsRef},
		})
	}
	for _, r := range s.relevance.Reasons {
		ins.WhyItMatters = append(ins.WhyItMatters, mlapi.Claim{Text: capitalize(r) + ".", Kind: mlapi.KindModel,
			Sources: []string{"feature:okved", newsRef}})
	}
	if len(s.recipients) > 0 {
		var names []string
		for _, c := range s.recipients {
			if c.OkvedName != "" {
				names = append(names, fmt.Sprintf("%s (%.0f%%)", c.OkvedName, c.Share*100))
			}
		}
		if len(names) > 0 {
			refs := []string{newsRef}
			for _, c := range s.recipients {
				refs = append(refs, c.Ref)
			}
			ins.WhyItMatters = append(ins.WhyItMatters, mlapi.Claim{
				Text: "Крупнейшие получатели ваших платежей: " + strings.Join(names, "; ") + " — изменения в их отраслях могут сказаться на ваших расходах.",
				Kind: mlapi.KindModel, Sources: refs,
			})
		}
	}

	for _, f := range s.factors[:min(2, len(s.factors))] {
		tpl, ok := templates[f]
		if !ok {
			continue
		}
		refs := []string{"feature:exposure." + f, newsRef}
		ins.Risks = append(ins.Risks, mlapi.Claim{Text: tpl.risk, Kind: mlapi.KindModel, Sources: refs})
		ins.Opportunities = append(ins.Opportunities, mlapi.Claim{Text: tpl.opportunity, Kind: mlapi.KindModel, Sources: refs})
		ins.Actions = append(ins.Actions, mlapi.Claim{Text: tpl.action, Kind: mlapi.KindModel, Sources: refs, Product: tpl.product})
	}

	for _, c := range s.chunks {
		text := fmt.Sprintf("«%s» (%s, с. %d): %s", c.DocTitle, ruDate(c.PublishedOn), c.Page, c.Content)
		if c.Stale {
			text += " Материал устарел — используем только как исторический контекст."
			stale := fmt.Sprintf("Материал Альфа-Банка «%s» от %s устарел и использован только как исторический контекст.", c.DocTitle, ruDate(c.PublishedOn))
			if !slices.Contains(ins.Limitations, stale) {
				ins.Limitations = append(ins.Limitations, stale)
			}
		}
		ins.BankView = append(ins.BankView, mlapi.Claim{Text: text, Kind: mlapi.KindAnalytics, Sources: []string{c.Ref}})
	}
	seen := map[string]bool{}
	for _, fc := range s.forecasts {
		if seen[fc.Ref] {
			continue
		}
		seen[fc.Ref] = true
		text := fmt.Sprintf("Прогноз Альфа-Банка: %s %s — %s.", taxonomy.IndicatorTitle[fc.Indicator], fc.Period, formatValue(fc.Value, fc.Unit))
		ins.BankView = append(ins.BankView, mlapi.Claim{Text: text, Kind: mlapi.KindAnalytics, Sources: []string{fc.Ref}})
	}

	if len(ins.BankView) == 0 {
		ins.BankView = []mlapi.Claim{}
		ins.Limitations = append(ins.Limitations, noBankViewLimitation)
	}

	// Уверенность — полнота оснований (эвристика по числу материалов банка и релевантности), не вероятность.
	ins.Confidence = 0.4 + 0.1*float64(min(3, len(ins.BankView))) + 0.2*min(1, s.relevance.Score*2)
	ins.Confidence = float64(int(min(0.95, ins.Confidence)*100)) / 100
	ins.Limitations = append(ins.Limitations, "Разбор собран заглушкой ML по шаблонам без генеративной модели.")
	if s.news.Body == "" {
		ins.Limitations = append(ins.Limitations, "Лента отдала только заголовок и лид — полный текст новости не анализировался.")
	}
	return ins
}

// noBankViewLimitation — ограничение разбора, когда в материалах банка ничего по теме не нашлось.
const noBankViewLimitation = "В материалах Альфа-Банка нет данных по теме события: разбор основан только на внешних источниках"

// check — самопроверка: связь с бизнесом компании и источники у каждого утверждения.
// Отсутствие позиции банка — не ошибка: compose оговаривает его в ограничениях.
func check(ins mlapi.Insight) []string {
	var problems []string
	if len(ins.WhyItMatters) == 0 {
		problems = append(problems, "не объяснена связь с бизнесом компании")
	}
	for _, block := range [][]mlapi.Claim{ins.WhatHappened, ins.WhyItMatters, ins.Risks, ins.Opportunities, ins.Actions, ins.BankView} {
		for _, c := range block {
			if len(c.Sources) == 0 {
				problems = append(problems, "утверждение без источника: "+c.Text)
			}
		}
	}
	return problems
}

func marketFact(m mlapi.ToolMarket) string {
	last := m.Points[len(m.Points)-1]
	first := m.Points[0]
	switch m.Indicator {
	case "key_rate":
		return fmt.Sprintf("Ключевая ставка Банка России на %s — %s.", ruDate(last.Date), formatValue(last.Value, "pct"))
	default:
		name := map[string]string{"usd_rub": "доллара", "eur_rub": "евро", "cny_rub": "юаня"}[m.Indicator]
		change := (last.Value/first.Value - 1) * 100
		return fmt.Sprintf("Официальный курс %s на %s — %s ₽, за 30 дней %s%%.", name, ruDate(last.Date),
			strings.ReplaceAll(strconv.FormatFloat(last.Value, 'f', 2, 64), ".", ","),
			strings.ReplaceAll(strconv.FormatFloat(change, 'f', 1, 64), ".", ","))
	}
}

func formatValue(v float64, unit string) string {
	s := strings.ReplaceAll(strconv.FormatFloat(v, 'f', -1, 64), ".", ",")
	if unit == "pct" {
		return s + "%"
	}
	return s + " ₽"
}

func factorTitles(factors []string) string {
	titles := make([]string, len(factors))
	for i, f := range factors {
		titles[i] = taxonomy.FactorTitle[f]
	}
	return strings.Join(titles, ", ")
}

func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ruDate: 2026-10-22 → 22.10.2026.
func ruDate(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02.01.2006")
}
