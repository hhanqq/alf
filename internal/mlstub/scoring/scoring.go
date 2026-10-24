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
		"treasurer":        {factor: 0.55, sector: 0.10, geo: 0.15, semantic: 0.20},
		"cfo":              {factor: 0.45, sector: 0.20, geo: 0.15, semantic: 0.20},
		"chief_accountant": {factor: 0.60, sector: 0.10, geo: 0.10, semantic: 0.20},
		"ceo":              {factor: 0.30, sector: 0.35, geo: 0.15, semantic: 0.20},
		"owner":            {factor: 0.30, sector: 0.35, geo: 0.15, semantic: 0.20},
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

// Score считает релевантность. ok=false — у связи нет объяснимой причины (ни фактора, ни отрасли, ни географии).
func Score(in Input, f profile.Features, role string, now time.Time) (Breakdown, bool) {
	b := Breakdown{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{}}

	exposure := map[string]profile.Exposure{}
	for _, e := range f.Exposures {
		exposure[e.Factor] = e
	}
	var factorSum float64
	for i, factor := range in.Enrichment.Factors {
		e, ok := exposure[factor]
		if !ok {
			continue
		}
		// Факторы упорядочены по значимости: главный — первый, упомянутые вскользь весят меньше.
		w := e.Weight * taxonomy.RoleWeight(role, factor) * positionWeight(i)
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
	case slices.Contains(in.Enrichment.OkvedDivisions, f.Division):
		sectorScore = 1
		b.Reasons = append(b.Reasons, "событие касается вашей отрасли: "+f.OkvedName)
	case slices.Contains(in.Enrichment.OkvedSections, f.Section):
		sectorScore = 0.7
		b.Reasons = append(b.Reasons, "событие касается вашего сектора: "+f.SectionName)
	default:
		for _, s := range in.Enrichment.OkvedSections {
			if share := f.RecipientSections[s]; share >= 0.15 {
				sectorScore = max(sectorScore, 0.5)
				b.Reasons = append(b.Reasons, fmt.Sprintf("затрагивает отрасль получателей ваших платежей (%.0f%% платежей)", share*100))
			}
			if share := f.SenderSections[s]; share >= 0.15 {
				sectorScore = max(sectorScore, 0.5)
				b.Reasons = append(b.Reasons, fmt.Sprintf("затрагивает отрасль отправителей платежей вам (%.0f%% поступлений)", share*100))
			}
			if slices.Contains(f.GroupSections, s) {
				sectorScore = max(sectorScore, 0.3)
				b.Reasons = append(b.Reasons, "затрагивает отрасль компаний вашей группы")
			}
		}
	}

	geoScore := 0.0
	for _, c := range in.Enrichment.Countries {
		if slices.Contains(f.FTSCountries, c) {
			geoScore = 1
			b.Reasons = append(b.Reasons, "касается страны, с которой вы торгуете: "+c)
			break
		}
	}
	if geoScore == 0 {
		for _, c := range in.Enrichment.Currencies {
			if slices.Contains(f.AssumedCurrencies, c) {
				geoScore = 0.8
				b.Reasons = append(b.Reasons, "касается предполагаемой валюты расчётов: "+c)
				break
			}
		}
	}

	// e5 даёт косинус в узком диапазоне: 0.75 — далеко, 0.90 — очень близко.
	semantic := clamp((in.Semantic - 0.75) / 0.15)

	w, ok := roleWeights[role]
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

	explainable := factorScore > 0 || sectorScore > 0 || geoScore > 0
	return b, explainable && b.Score >= MinScore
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
