// Package mlstub — заглушка ML-сервиса по контракту mlapi без генеративной модели.
//
// Разметка — по словарю основ слов, агент — детерминированный сценарий над Tool API с шаблонами.
// Нужна, чтобы backend и фронт работали end-to-end до готовности настоящего ML-сервиса,
// и как эталон контракта: настоящий сервис должен отдавать те же структуры.
//
// Только для разработки и проверки контракта: метки по основам слов хуже LLM, по ним нельзя судить о качестве
// ленты и разборов, и в compose стенда заглушка не запускается.
package mlstub

import (
	"slices"
	"strings"
	"unicode"

	"alf/internal/mlapi"
	"alf/internal/taxonomy"
)

const (
	stubModel     = "rules-stub"
	promptVersion = "stub-v1"
)

// rule срабатывает, если в тексте есть слова со всеми префиксами хотя бы одной группы.
type rule [][]string

var factorRules = map[string]rule{
	taxonomy.KeyRate:        {{"ключев", "ставк"}, {"денежно-кредитн"}, {"ставк", "цб"}, {"ставк", "регулятор"}},
	taxonomy.FX:             {{"курс"}, {"юан"}, {"доллар"}, {"валют"}, {"рубль", "ослаб"}, {"рубля"}},
	taxonomy.Inflation:      {{"инфляц"}, {"дефляц"}, {"подорож"}, {"цены"}, {"цен", "рост"}},
	taxonomy.ConsumerDemand: {{"розничн"}, {"потребител"}, {"ритейл"}, {"общепит"}, {"ресторан"}, {"продаж", "автомоб"}},
	taxonomy.Construction:   {{"строител"}, {"застройщ"}, {"девелопер"}, {"ипотек"}, {"новострой"}},
	taxonomy.RealEstate:     {{"недвижим"}, {"аренд"}},
	taxonomy.OilFuel:        {{"нефт"}, {"бензин"}, {"дизел"}, {"топлив"}, {"нпз"}, {"азс"}},
	taxonomy.Metals:         {{"металлург"}, {"сталь"}, {"сталел"}, {"арматур"}, {"металлопрокат"}, {"прокат"}, {"золот"}, {"алюмини"}, {"никел"}},
	taxonomy.AgroFood:       {{"зерн"}, {"пшениц"}, {"урожа"}, {"сельхоз"}, {"агро"}, {"продовольств"}, {"плодоовощ"}},
	taxonomy.Energy:         {{"электроэнерг"}, {"энергосистем"}, {"газпром"}, {"угольн"}, {"энергетик"}},
	taxonomy.Logistics:      {{"ржд"}, {"перевоз"}, {"перевозк"}, {"логист"}, {"грузо"}, {"фрахт"}, {"контейнер"}},
	taxonomy.TradeSanctions: {{"санкц"}, {"экспорт"}, {"импорт"}, {"пошлин"}, {"внешнеэконом"}},
	taxonomy.TaxRegulation:  {{"налог"}, {"фнс"}, {"ндс"}, {"отчётност"}, {"отчетност"}, {"законопроект"}, {"госдум"}},
	taxonomy.LaborMarket:    {{"зарплат"}, {"безработ"}, {"рынок", "труда"}, {"вакансий"}},
	taxonomy.BudgetGov:      {{"бюджет"}, {"госзаказ"}, {"госконтракт"}, {"нацпроект"}, {"субсиди"}},
	taxonomy.Finance:        {{"облигац"}, {"офз"}, {"биржа"}, {"биржи"}, {"дивиденд"}, {"кредитован"}, {"выручк"}, {"прибыл"}, {"рсбу"}, {"мсфо"}},
}

// divisionRules — отрасли ОКВЭД, которых касается событие.
var divisionRules = []struct {
	r         rule
	divisions []int
}{
	{rule{{"бензин"}, {"топлив"}, {"дизел"}, {"нефтепродукт"}}, []int{19, 46, 47}},
	{rule{{"зерн"}, {"пшениц"}}, []int{1, 46}},
	{rule{{"арматур"}, {"сталь"}, {"металлопрокат"}, {"прокат"}}, []int{24, 46, 41, 42}},
	{rule{{"новострой"}, {"застройщ"}, {"девелопер"}, {"ипотек"}}, []int{41, 68}},
	{rule{{"ресторан"}, {"общепит"}}, []int{56}},
	{rule{{"одежд"}}, []int{14, 47}},
	{rule{{"ржд"}, {"перевоз"}, {"перевозк"}, {"грузоперевоз"}}, []int{49, 52}},
	{rule{{"импортёр"}, {"импортер"}, {"оптов"}}, []int{46}},
	{rule{{"розничн"}, {"ритейл"}}, []int{47}},
	{rule{{"автомоб", "продаж"}}, []int{45}},
	{rule{{"электроник"}, {"бытов"}}, []int{46, 47}},
	{rule{{"дорожн"}, {"инфраструктур"}}, []int{42}},
}

var countryRules = map[string]rule{
	"КИТАЙ": {{"китай"}, {"китая"}, {"кнр"}, {"китайск"}}, "ТУРЦИЯ": {{"турци"}, {"турецк"}},
	"ОАЭ": {{"оаэ"}, {"эмират"}}, "ИНДИЯ": {{"индия"}, {"индии"}, {"индию"}, {"индией"}, {"индийск"}}, "КАЗАХСТАН": {{"казахстан"}},
	"ГРУЗИЯ": {{"грузия"}, {"грузии"}, {"грузию"}, {"грузией"}, {"грузинск"}}, "БЕЛАРУСЬ": {{"беларус"}, {"белорус"}},
	"УЗБЕКИСТАН": {{"узбекистан"}}, "США": {{"сша"}, {"американск"}}, "ГЕРМАНИЯ": {{"германи"}},
}

var currencyRules = map[string]rule{
	"CNY": {{"юан"}}, "USD": {{"доллар"}}, "EUR": {{"евро"}}, "TRY": {{"лир"}},
}

var eventTypes = map[string]string{
	taxonomy.KeyRate: "monetary_policy", taxonomy.FX: "fx", taxonomy.Inflation: "prices",
	taxonomy.OilFuel: "commodity_prices", taxonomy.Metals: "commodity_prices", taxonomy.AgroFood: "commodity_prices",
	taxonomy.TaxRegulation: "regulation", taxonomy.TradeSanctions: "trade", taxonomy.Logistics: "tariffs",
	taxonomy.ConsumerDemand: "demand", taxonomy.Construction: "industry", taxonomy.BudgetGov: "budget",
	taxonomy.LaborMarket: "labor", taxonomy.Finance: "markets",
}

var regulators = []struct {
	r      rule
	entity mlapi.Entity
}{
	{rule{{"банк", "россии"}, {"цб"}}, mlapi.Entity{Name: "Банк России", Type: "regulator"}},
	{rule{{"правительств"}}, mlapi.Entity{Name: "Правительство РФ", Type: "government"}},
	{rule{{"минфин"}}, mlapi.Entity{Name: "Минфин России", Type: "government"}},
	{rule{{"фнс"}}, mlapi.Entity{Name: "ФНС России", Type: "regulator"}},
	{rule{{"фас"}}, mlapi.Entity{Name: "ФАС России", Type: "regulator"}},
	{rule{{"ржд"}}, mlapi.Entity{Name: "РЖД", Type: "company"}},
}

func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-'
	})
}

func (r rule) match(ws []string) bool {
	for _, group := range r {
		all := true
		for _, prefix := range group {
			if !slices.ContainsFunc(ws, func(w string) bool { return strings.HasPrefix(w, prefix) }) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// Enrich размечает новость по словарю.
func Enrich(n mlapi.NewsItem) mlapi.Enrichment {
	// Смысл новости — в заголовке и начале текста; длинные интервью иначе набирают случайные факторы.
	ws := words(n.Title + " " + n.Summary + " " + leadOf(n.Body, 1500))
	e := mlapi.Enrichment{
		Factors: []string{}, OkvedSections: []string{}, OkvedDivisions: []int{}, Countries: []string{},
		Currencies: []string{}, Commodities: []string{}, Entities: []mlapi.Entity{}, KeyFacts: []string{},
		Model: stubModel, PromptVersion: promptVersion,
	}
	// Заголовок определяет главный фактор: проверяем его первым.
	titleWords := words(n.Title)
	for _, factor := range taxonomy.Factors {
		if factorRules[factor].match(titleWords) {
			e.Factors = append(e.Factors, factor)
		}
	}
	titleFactors := len(e.Factors)
	// Факторы из текста — по убыванию числа упоминаний: контракт требует порядок по значимости.
	var bodyFactors []string
	for _, factor := range taxonomy.Factors {
		if factorRules[factor].match(ws) && !slices.Contains(e.Factors, factor) {
			bodyFactors = append(bodyFactors, factor)
		}
	}
	slices.SortStableFunc(bodyFactors, func(a, b string) int {
		return factorRules[b].mentions(ws) - factorRules[a].mentions(ws)
	})
	e.Factors = append(e.Factors, bodyFactors...)
	for _, dr := range divisionRules {
		if dr.r.match(ws) {
			for _, d := range dr.divisions {
				if !slices.Contains(e.OkvedDivisions, d) {
					e.OkvedDivisions = append(e.OkvedDivisions, d)
				}
			}
		}
	}
	for country, r := range countryRules {
		if r.match(ws) {
			e.Countries = append(e.Countries, country)
		}
	}
	for cur, r := range currencyRules {
		if r.match(ws) {
			e.Currencies = append(e.Currencies, cur)
		}
	}
	slices.Sort(e.Countries)
	slices.Sort(e.Currencies)
	for _, reg := range regulators {
		if reg.r.match(ws) {
			e.Entities = append(e.Entities, reg.entity)
		}
	}

	// Деловая новость: фактор в заголовке или несколько факторов в тексте. Иначе это упоминание вскользь.
	e.Relevant = titleFactors > 0 || len(e.Factors) >= 4
	if len(e.Factors) > 0 {
		e.EventType = eventTypes[e.Factors[0]]
	}
	e.EventType = cmp(e.EventType, "other")
	e.Importance = min(0.9, 0.3+0.2*float64(titleFactors)+0.05*float64(len(e.Factors)-titleFactors))
	if n.Source == "cbr-press" || n.Source == "cbr-events" || n.Source == "government" {
		e.Importance = min(1, e.Importance+0.2)
	}
	if slices.ContainsFunc(e.Entities, func(en mlapi.Entity) bool { return en.Type == "regulator" || en.Type == "government" }) {
		e.Importance = min(1, e.Importance+0.1)
	}
	e.KeyFacts = sentences(cmp(n.Summary, n.Title), 2)
	return e
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sentences — первые n предложений текста.
func sentences(text string, n int) []string {
	var out []string
	for len(out) < n {
		text = strings.TrimSpace(text)
		if text == "" {
			break
		}
		i := strings.IndexAny(text, ".!?")
		if i < 0 {
			out = append(out, text)
			break
		}
		out = append(out, strings.TrimSpace(text[:i+1]))
		text = text[i+1:]
	}
	return out
}

// mentions — сколько слов текста начинается с префиксов правила.
func (r rule) mentions(ws []string) int {
	n := 0
	for _, w := range ws {
		if slices.ContainsFunc(r, func(group []string) bool {
			return slices.ContainsFunc(group, func(p string) bool { return strings.HasPrefix(w, p) })
		}) {
			n++
		}
	}
	return n
}

func leadOf(s string, runes int) string {
	r := []rune(s)
	return string(r[:min(runes, len(r))])
}
