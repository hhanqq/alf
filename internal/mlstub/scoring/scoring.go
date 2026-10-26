// Package scoring считает релевантность новости для компании и роли без LLM.
//
// Логика — копия ml/app/scoring.py: сначала связь события с компанией (link: direct, conditional, none — разделы
// 7.1 и 8 спецификации), потом роль. Итоговый скор складывается из объяснимых компонент: совпадение факторов
// влияния с экспозициями компании (с весом роли), совпадение рынка или отрасли (своей, получателей и отправителей
// платежей, группы), страны ВЭД и предполагаемые валюты расчётов, семантическая близость новости к профилю.
// Затем умножается на важность события, доверие к источнику и свежесть. Разложение сохраняется
// в feed_items.score_breakdown — это блок «почему вам». Отличие от ML одно: нормировка semantic под e5.
package scoring

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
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
	MinScore = 0.15
	// Свежесть (как recency_of в ml/app/scoring.py): полураспад 96 ч; первую неделю не ниже 0,7, затем нижняя
	// граница плавно опускается до 0,5 к 30 дням — поздно загруженный старый материал не выглядит свежим.
	recencyHalfLife                    = 96.0
	recencyFloor                       = 0.7
	recencyOldFloor                    = 0.5
	recencyFloorFromH, recencyFloorToH = 7 * 24.0, 30 * 24.0
	// upcomingRecency — свежесть изменения, которое ещё не вступило в силу или вступило не позже upcomingAfter назад:
	// окно подготовки открыто, событие не затухает по дате публикации (раздел 7.1).
	upcomingRecency = 0.9
	upcomingAfter   = 14 * 24 * time.Hour
	// activityInputWeight — вес ресурса основной деятельности (топливо перевозчика), которого нет в профиле.
	activityInputWeight = 0.6
	// companyWideImportance — с этой важности общероссийское событие главного общего фактора видно всем ролям.
	companyWideImportance = 0.7
)

// Вклад признаков ФТС и общих причин в чувствительность компании — как в internal/profile/profile.go (exposures).
// Остальная часть веса фактора — предметные основания: ОКВЭД, продукты, платежи, персонал.
var (
	ftsWeight     = map[string]float64{taxonomy.FX: 0.9, taxonomy.TradeSanctions: 0.7, taxonomy.Logistics: 0.3, taxonomy.TaxRegulation: 0.3}
	genericWeight = map[string]float64{taxonomy.TaxRegulation: 0.3, taxonomy.Inflation: 0.2}
	subjectBasis  = []string{profile.BasisOkved, profile.BasisProduct, profile.BasisPayments, profile.BasisStaff}
	ftsUnknown    = map[string]string{
		taxonomy.FX:            "валюта расчётов в данных не указана: связь есть, если расчёты идут в иностранной валюте",
		taxonomy.TaxRegulation: "товары и направление внешней торговли в данных не указаны: связь есть, если требования касаются ваших поставок",
	}
	tradeEventTypes = []string{"trade", "tariffs"}
	// activityInputs — неотъемлемый ресурс основной деятельности: топливо для перевозчика и для тепло- и электрогенерации.
	activityInputs = map[string][]string{taxonomy.OilFuel: {"49.3", "49.4", "50", "51", "35.1", "35.3"}}
)

const ftsUnknownDefault = "направление внешней торговли, товар и маршрут в данных не указаны"

// Input — новость с разметкой.
type Input struct {
	Enrichment  mlapi.Enrichment
	Semantic    float64 // косинус эмбеддингов новости и профиля
	Trust       float64 // вес источника
	PublishedAt time.Time
}

// Breakdown — разложение скора. Сериализуется в score_breakdown и отдаётся инструментом relevance.
type Breakdown = mlapi.ToolRelevance

// Score считает релевантность. ok=false — нет связи события с компанией (Link = none) или скор ниже порога.
// Существенное общероссийское событие проходит порог при любой роли.
//
// Связь до роли: признак ФТС связывает компанию с событием, только если страна события есть в её ФТС (прямая
// связь) или событие без стран касается внешнеторгового канала (условная); общий фактор («налоги касаются любой
// компании») считается только на общероссийском событии вне чужого рынка, и тогда с множителем роли.
func Score(in Input, f profile.Features, role string, now time.Time) (Breakdown, bool) {
	role = taxonomy.CanonicalRole(role)
	b := Breakdown{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{}, Reasons: []string{}}
	en := in.Enrichment
	var link linkState

	ftsHit := ""
	for _, c := range en.Countries {
		if slices.Contains(f.FTSCountries, c) {
			ftsHit = c
			break
		}
	}
	var ownMarkets []string
	if len(en.Markets) > 0 {
		ownMarkets = marketMatches(f.OkvedCode, en.Markets)
	}
	narrowForeign := len(en.Markets) > 0 && len(ownMarkets) == 0 // узкое событие чужого рынка
	tradeEvent := slices.Contains(tradeEventTypes, en.EventType) || slices.Contains(en.Factors, taxonomy.TradeSanctions)
	domestic := len(en.Countries) == 0 // классификатор пишет только иностранные государства
	companyWide := false

	exposure := map[string]profile.Exposure{}
	for _, e := range f.Exposures {
		exposure[e.Factor] = e
	}
	var factorSum float64
	for i, factor := range en.Factors {
		x, ok := exposure[factor]
		if !ok {
			x = profile.Exposure{Factor: factor, Basis: []string{"none"}}
		}
		ref := "feature:exposure." + factor
		subject, ftsW, genericW := exposureParts(x)
		if subject == 0 && activityInput(f.OkvedCode, factor) {
			reason := taxonomy.FactorTitle[factor] + " — ресурс основной деятельности: " + f.OkvedName
			x.Weight = activityInputWeight
			x.Reasons = append([]string{reason}, x.Reasons...)
			x.Basis = append([]string{profile.BasisOkved}, x.Basis...)
			ref = "feature:okved"
			subject = activityInputWeight
		}
		ftsOn := ftsW > 0 && (ftsHit != "" || (domestic && (factor != taxonomy.TaxRegulation || tradeEvent)))
		genericOn := genericW > 0 && domestic && !narrowForeign

		var kept []string
		subjectReason := ""
		for j, r := range x.Reasons {
			basis := ""
			if j < len(x.Basis) {
				basis = x.Basis[j]
			}
			subj := basis == "" || slices.Contains(subjectBasis, basis)
			if subj && subjectReason == "" {
				subjectReason = r
			}
			if subj || (basis == profile.BasisFTS && ftsOn) || (basis == profile.BasisGeneric && genericOn) {
				kept = append(kept, r)
			}
		}
		counted := 0.0
		if subject > 0 {
			counted += subject
			link.direct(cmp.Or(subjectReason, taxonomy.FactorTitle[factor], factor))
		}
		if ftsOn {
			counted += ftsW
			if ftsHit != "" {
				link.direct("страна внешней торговли по ФТС: " + ftsHit)
			} else {
				link.conditional("внешнеторговая связь по данным ФТС: "+strings.Join(f.FTSCountries, ", "),
					cmp.Or(ftsUnknown[factor], ftsUnknownDefault))
			}
		}
		if genericOn {
			counted += genericW
			link.direct("событие касается всех компаний: " + cmp.Or(taxonomy.FactorTitle[factor], factor))
			if i == 0 && en.Importance >= companyWideImportance {
				companyWide = true
			}
		}
		if counted <= 0 {
			continue
		}
		// Факторы упорядочены по значимости: главный первый, упомянутые вскользь весят меньше.
		w := min(1, counted) * taxonomy.RoleWeight(role, factor) * positionWeight(i)
		factorSum += w
		b.Matched = append(b.Matched, mlapi.MatchedFactor{
			Factor:  factor,
			Title:   cmp.Or(taxonomy.FactorTitle[factor], factor),
			Weight:  round(w),
			Reasons: nonNil(kept),
			Ref:     ref,
		})
	}
	slices.SortStableFunc(b.Matched, func(a, b mlapi.MatchedFactor) int { return cmp.Compare(b.Weight, a.Weight) })
	factorScore := min(1, factorSum/2)

	sectorScore := 0.0
	switch {
	case en.Markets != nil:
		// Разметка с рынками (rank-v5): совпадение по группе ОКВЭД компании, без широкого совпадения по разделу.
		if len(ownMarkets) > 0 {
			sectorScore = 1
			b.Reasons = append(b.Reasons, fmt.Sprintf("событие на рынке «%s»: ваш вид деятельности — %s",
				markets[ownMarkets[0]].title, f.OkvedName))
			link.direct("основной вид деятельности: " + f.OkvedName)
		}
	case slices.Contains(en.OkvedDivisions, f.Division):
		sectorScore = 1
		b.Reasons = append(b.Reasons, "событие касается вашей отрасли: "+f.OkvedName)
		link.direct("основной вид деятельности: " + f.OkvedName)
	case slices.Contains(en.OkvedSections, f.Section):
		sectorScore = 0.7
		b.Reasons = append(b.Reasons, "событие касается вашего сектора: "+f.SectionName)
		link.direct("сектор по ОКВЭД: " + f.SectionName)
	}
	if sectorScore == 0 {
		// У контрагентов известен только раздел: для разметки с рынками — раздел, целиком занятый рынком.
		sections := en.OkvedSections
		if en.Markets != nil {
			sections = wholeSections(en.Markets)
		}
		for _, s := range sections {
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
	if ftsHit != "" {
		geoScore = 1
		b.Reasons = append(b.Reasons, "касается страны из ваших данных ФТС: "+ftsHit)
		link.direct("страна внешней торговли по ФТС: " + ftsHit)
	} else {
		for _, c := range en.Currencies {
			if slices.Contains(f.AssumedCurrencies, c) {
				// Валюта выведена из стран ФТС — гипотеза, а не признак компании: связь только условная.
				geoScore = 0.8
				b.Reasons = append(b.Reasons, fmt.Sprintf("касается валюты стран из ваших данных ФТС (%s) — если расчёты идут в ней", c))
				link.conditional("валюта стран внешней торговли по ФТС: "+c,
					"валюта расчётов в данных не указана: связь есть, если расчёты идут в "+c)
				break
			}
		}
	}
	if companyWide {
		b.Reasons = append(b.Reasons, "существенное событие для всех компаний: "+taxonomy.FactorTitle[en.Factors[0]])
	}

	// e5 даёт косинус в узком диапазоне: 0.75 — далеко, 0.90 — очень близко.
	semantic := clamp((in.Semantic - 0.75) / 0.15)

	w, ok := roleWeights[role]
	if !ok {
		w = defaultWeights
	}
	base := w.factor*factorScore + w.sector*sectorScore + w.geo*geoScore + w.semantic*semantic
	importance := 0.6 + 0.4*clamp(en.Importance)
	trust := cmp.Or(in.Trust, 1)
	ageH := max(0, now.Sub(in.PublishedAt).Hours())
	recency := recencyOf(ageH) // старые важные события не исчезают совсем
	if eff, err := time.Parse(time.DateOnly, en.EffectiveDate); err == nil {
		published := in.PublishedAt.UTC().Truncate(24 * time.Hour)
		today := now.UTC().Truncate(24 * time.Hour)
		if !published.After(eff) && !today.After(eff.Add(upcomingAfter)) {
			recency = max(recency, upcomingRecency)
			if today.Before(eff) {
				b.Reasons = append(b.Reasons, "изменение вступает в силу "+eff.Format("02.01.2006")+": время на подготовку ещё есть")
			} else {
				b.Reasons = append(b.Reasons, "изменение действует с "+eff.Format("02.01.2006"))
			}
		}
	}

	// trust бывает до 1.2: без ограничения скор выйдет за 1, и backend отбросит строку.
	b.Score = round(min(1, base*importance*trust*recency))
	if companyWide {
		b.Score = max(b.Score, MinScore) // в ленте у любой роли, но не выше событий, связанных с ней предметно
	}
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

// recencyOf — свежесть по возрасту публикации в часах.
func recencyOf(ageH float64) float64 {
	k := clamp((ageH - recencyFloorFromH) / (recencyFloorToH - recencyFloorFromH))
	floor := recencyFloor + (recencyOldFloor-recencyFloor)*k
	return floor + (1-floor)*math.Pow(0.5, ageH/recencyHalfLife)
}

// exposureParts — вес фактора по основаниям: предметные (ОКВЭД, продукты, платежи, персонал), ФТС, общие.
// Профиль без Basis (старый формат) — весь вес предметный.
func exposureParts(x profile.Exposure) (subject, fts, generic float64) {
	if len(x.Basis) == 0 {
		return x.Weight, 0, 0
	}
	if slices.Contains(x.Basis, profile.BasisFTS) {
		fts = ftsWeight[x.Factor]
	}
	if slices.Contains(x.Basis, profile.BasisGeneric) {
		generic = genericWeight[x.Factor]
	}
	if slices.ContainsFunc(x.Basis, func(b string) bool { return slices.Contains(subjectBasis, b) }) {
		subject = max(0, x.Weight-fts-generic)
	}
	return subject, fts, generic
}

func activityInput(okvedCode, factor string) bool {
	return slices.ContainsFunc(activityInputs[factor], func(p string) bool { return strings.HasPrefix(okvedCode, p) })
}

// linkState собирает основания связи события с компанией. Предметное основание сильнее условного:
// если есть хотя бы одно, связь direct, а неизвестные условия условных оснований всё равно показываются.
type linkState struct {
	hasDirect, hasConditional bool
	basis, unknowns           []string
}

func (l *linkState) direct(basis string) {
	l.hasDirect = true
	if basis != "" {
		l.basis = appendNew(l.basis, basis)
	}
}

func (l *linkState) conditional(basis, unknown string) {
	l.hasConditional = true
	l.basis = appendNew(l.basis, basis)
	l.unknowns = appendNew(l.unknowns, unknown)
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

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func clamp(x float64) float64 { return max(0, min(1, x)) }

func round(x float64) float64 { return math.Floor(x*1000+0.5) / 1000 }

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
