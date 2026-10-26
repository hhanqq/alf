// Package scoring считает релевантность новости для компании и роли без LLM.
//
// Итоговый скор складывается из объяснимых компонент: совпадение факторов влияния с экспозициями
// компании (с весом роли), совпадение отрасли (своей, получателей и отправителей платежей, группы), страны ВЭД
// и предполагаемые валюты расчётов, семантическая близость новости к профилю. Затем умножается на важность
// события, доверие к источнику и свежесть. Разложение сохраняется в feed_items.score_breakdown — это блок «почему вам».
package scoring

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"alf/internal/mlapi"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

// weights — веса компонент. Казначею и финдиректору важнее макрофакторы,
// гендиректору и собственнику — события в своей отрасли.
type weights struct{ factor, sector, geo, semantic float64 }

var (
	defaultWeights = weights{factor: 0.40, sector: 0.25, geo: 0.15, semantic: 0.20}
	roleWeights    = map[string]weights{
		"treasurer":           {factor: 0.55, sector: 0.10, geo: 0.15, semantic: 0.20},
		"cfo":                 {factor: 0.45, sector: 0.20, geo: 0.15, semantic: 0.20},
		"chief_accountant":    {factor: 0.60, sector: 0.10, geo: 0.10, semantic: 0.20},
		"ceo":                 {factor: 0.30, sector: 0.35, geo: 0.15, semantic: 0.20},
		"owner":               {factor: 0.30, sector: 0.35, geo: 0.15, semantic: 0.20},
		"commercial_director": {factor: 0.35, sector: 0.35, geo: 0.10, semantic: 0.20},
		"procurement_head":    {factor: 0.45, sector: 0.20, geo: 0.15, semantic: 0.20},
		"logistics_head":      {factor: 0.45, sector: 0.15, geo: 0.20, semantic: 0.20},
		"foreign_trade_head":  {factor: 0.40, sector: 0.10, geo: 0.30, semantic: 0.20},
		"hr_director":         {factor: 0.50, sector: 0.15, geo: 0.05, semantic: 0.30},
	}
)

const (
	// MinScore — порог попадания в ленту.
	MinScore = 0.22
	// recencyHalfLife — через сколько часов свежесть падает вдвое.
	recencyHalfLife = 48.0
)

// Input — новость с разметкой.
type Input struct {
	Enrichment  mlapi.Enrichment
	Semantic    float64 // косинус эмбеддингов новости и профиля
	Trust       float64 // вес источника
	PublishedAt time.Time
}

// Breakdown — разложение скора. Сериализуется в score_breakdown и отдаётся инструментом relevance.
type Breakdown = mlapi.ToolRelevance

// Score считает релевантность. ok=false — нет связи события с компанией (Link = none): совпала только общая тема.
//
// Сначала определяется связь с компанией, потом применяется роль: ролевой множитель усиливает только фактор
// с предметным основанием. Общий фактор («налоги касаются любой компании») не связывает компанию с узким
// отраслевым событием чужой отрасли.
func Score(in Input, f profile.Features, role string, now time.Time) (Breakdown, bool) {
	b := Breakdown{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{}}
	en := in.Enrichment
	narrow := len(en.OkvedSections) > 0 || len(en.OkvedDivisions) > 0 || len(en.Markets) > 0
	ownSector := slices.Contains(en.OkvedDivisions, f.Division) || slices.Contains(en.OkvedSections, f.Section)
	var link linkState

	exposure := map[string]profile.Exposure{}
	for _, e := range f.Exposures {
		exposure[e.Factor] = e
	}
	var factorSum float64
	for i, factor := range en.Factors {
		e, ok := exposure[factor]
		if !ok || (e.Generic && narrow && !ownSector) {
			continue
		}
		roleW := taxonomy.RoleWeight(role, factor)
		if e.Generic {
			roleW = 1
			link.direct("событие касается всех компаний: " + taxonomy.FactorTitle[factor])
		} else {
			link.exposure(e)
		}
		// Факторы упорядочены по значимости: главный — первый, упомянутые вскользь весят меньше.
		w := e.Weight * roleW * positionWeight(i)
		factorSum += w
		b.Matched = append(b.Matched, mlapi.MatchedFactor{
			Factor:  factor,
			Title:   taxonomy.FactorTitle[factor],
			Weight:  round(w),
			Reasons: e.Reasons,
			Ref:     "feature:exposure." + factor,
		})
	}
	slices.SortFunc(b.Matched, func(a, b mlapi.MatchedFactor) int { return cmp.Compare(b.Weight, a.Weight) })
	factorScore := min(1, factorSum/2)

	sectorScore := 0.0
	switch {
	case slices.Contains(en.OkvedDivisions, f.Division):
		sectorScore = 1
		b.Reasons = append(b.Reasons, "событие касается вашей отрасли: "+f.OkvedName)
		link.direct("основной вид деятельности: " + f.OkvedName)
	case slices.Contains(en.OkvedSections, f.Section):
		sectorScore = 0.7
		b.Reasons = append(b.Reasons, "событие касается вашего сектора: "+f.SectionName)
		link.direct("сектор по ОКВЭД: " + f.SectionName)
	default:
		for _, s := range en.OkvedSections {
			if share := f.RecipientSections[s]; share >= 0.15 {
				sectorScore = max(sectorScore, 0.5)
				b.Reasons = append(b.Reasons, fmt.Sprintf("затрагивает отрасль получателей ваших платежей (%.0f%% платежей)", share*100))
				link.conditional(fmt.Sprintf("получатели платежей из этой отрасли — %.0f%% платежей", share*100),
					"характер отношений с получателями платежей в данных не указан")
			}
			if share := f.SenderSections[s]; share >= 0.15 {
				sectorScore = max(sectorScore, 0.5)
				b.Reasons = append(b.Reasons, fmt.Sprintf("затрагивает отрасль отправителей платежей вам (%.0f%% поступлений)", share*100))
				link.conditional(fmt.Sprintf("отправители платежей из этой отрасли — %.0f%% поступлений", share*100),
					"характер отношений с отправителями платежей в данных не указан")
			}
			if slices.Contains(f.GroupSections, s) {
				sectorScore = max(sectorScore, 0.3)
				b.Reasons = append(b.Reasons, "затрагивает отрасль компаний вашей группы")
				link.conditional("компании вашей группы работают в этой отрасли",
					"как событие в отрасли группы отражается на компании, в данных не указано")
			}
		}
	}

	geoScore := 0.0
	for _, c := range en.Countries {
		if slices.Contains(f.FTSCountries, c) {
			geoScore = 1
			b.Reasons = append(b.Reasons, "касается страны из ваших данных ФТС: "+c)
			link.direct("страна внешней торговли по ФТС: " + c)
			break
		}
	}
	if geoScore == 0 {
		for _, c := range en.Currencies {
			if slices.Contains(f.AssumedCurrencies, c) {
				geoScore = 0.8
				b.Reasons = append(b.Reasons, "касается валюты страны из ваших данных ФТС: "+c)
				link.conditional("валюта стран внешней торговли по ФТС: "+c,
					"валюта расчётов в данных не указана: связь есть, если расчёты идут в "+c)
				break
			}
		}
	}

	// e5 даёт косинус в узком диапазоне: 0.75 — далеко, 0.90 — очень близко.
	semantic := clamp((in.Semantic - 0.75) / 0.15)

	w, ok := roleWeights[taxonomy.CanonicalRole(role)]
	if !ok {
		w = defaultWeights
	}
	base := w.factor*factorScore + w.sector*sectorScore + w.geo*geoScore + w.semantic*semantic
	importance := 0.6 + 0.4*clamp(in.Enrichment.Importance)
	trust := cmp.Or(in.Trust, 1)
	ageH := max(0, now.Sub(in.PublishedAt).Hours())
	recency := math.Pow(0.5, ageH/recencyHalfLife)
	recency = 0.5 + 0.5*recency // старые важные события не исчезают совсем

	b.Score = round(base * importance * trust * recency)
	b.Components["factor"] = round(factorScore)
	b.Components["sector"] = round(sectorScore)
	b.Components["geo"] = round(geoScore)
	b.Components["semantic"] = round(semantic)
	b.Components["importance"] = round(importance)
	b.Components["trust"] = round(trust)
	b.Components["recency"] = round(recency)

	b.Link, b.LinkBasis, b.Unknowns = link.result()
	return b, b.Link != mlapi.LinkNone && b.Score >= MinScore
}

// linkState собирает основания связи события с компанией. Предметное основание сильнее условного:
// если есть хотя бы одно, связь direct, а неизвестные условия условных оснований всё равно показываются.
type linkState struct {
	hasDirect, hasConditional bool
	basis, unknowns           []string
}

func (l *linkState) direct(basis string) {
	l.hasDirect = true
	l.basis = appendNew(l.basis, basis)
}

func (l *linkState) conditional(basis, unknown string) {
	l.hasConditional = true
	l.basis = appendNew(l.basis, basis)
	l.unknowns = appendNew(l.unknowns, unknown)
}

// exposure — основание из чувствительности компании. Только ФТС — связь условная: направление,
// товар и валюта в данных не указаны. Профиль без Basis (старый формат) считается предметным.
func (l *linkState) exposure(e profile.Exposure) {
	reason := taxonomy.FactorTitle[e.Factor]
	if len(e.Reasons) > 0 {
		reason = e.Reasons[0]
	}
	onlyFTS := len(e.Basis) > 0 && !slices.ContainsFunc(e.Basis, func(b string) bool {
		return b != profile.BasisFTS && b != profile.BasisGeneric
	})
	if onlyFTS {
		l.conditional(reason, "направление внешней торговли, товар и валюта в данных не указаны")
		return
	}
	l.direct(reason)
}

func (l *linkState) result() (string, []string, []string) {
	switch {
	case l.hasDirect:
		return mlapi.LinkDirect, l.basis, l.unknowns
	case l.hasConditional:
		return mlapi.LinkConditional, l.basis, l.unknowns
	default:
		return mlapi.LinkNone, nil, nil
	}
}

func appendNew(s []string, v string) []string {
	if slices.Contains(s, v) {
		return s
	}
	return append(s, v)
}

func clamp(x float64) float64 { return max(0, min(1, x)) }

func round(x float64) float64 { return math.Round(x*1000) / 1000 }

// positionWeight — вес фактора по месту в разметке новости.
func positionWeight(i int) float64 {
	switch i {
	case 0:
		return 1
	case 1:
		return 0.7
	default:
		return 0.4
	}
}
