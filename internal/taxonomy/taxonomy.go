// Package taxonomy — общий словарь факторов влияния для профиля компании, разметки новостей и скоринга.
package taxonomy

import (
	"math"
	"slices"
	"strings"
)

// Факторы влияния: через них новость связывается с бизнесом клиента.
const (
	KeyRate        = "key_rate"        // ключевая ставка, стоимость долга
	FX             = "fx"              // курсы валют
	Inflation      = "inflation"       // инфляция, цены
	ConsumerDemand = "consumer_demand" // потребительский спрос, розница
	Construction   = "construction"    // стройка, ипотека, девелопмент
	RealEstate     = "real_estate"     // коммерческая недвижимость, аренда
	OilFuel        = "oil_fuel"        // нефть, топливо
	Metals         = "metals"          // металлы, сталь
	AgroFood       = "agro_food"       // агро и продукты
	Energy         = "energy"          // электроэнергия, газ, тарифы
	Logistics      = "logistics"       // перевозки, логистика
	TradeSanctions = "trade_sanctions" // ВЭД, санкции, пошлины
	TaxRegulation  = "tax_regulation"  // налоги, регулирование, отчётность
	LaborMarket    = "labor_market"    // рынок труда, зарплаты
	BudgetGov      = "budget_gov"      // бюджет, госзаказ
	Finance        = "finance"         // банки, облигации, фондовый рынок
)

// Factors — все факторы в порядке вывода.
var Factors = []string{
	KeyRate, FX, Inflation, ConsumerDemand, Construction, RealEstate, OilFuel, Metals, AgroFood,
	Energy, Logistics, TradeSanctions, TaxRegulation, LaborMarket, BudgetGov, Finance,
}

// FactorTitle — подписи для интерфейса и промптов.
var FactorTitle = map[string]string{
	KeyRate:        "ключевая ставка и стоимость долга",
	FX:             "курсы валют",
	Inflation:      "инфляция и цены",
	ConsumerDemand: "потребительский спрос",
	Construction:   "строительство и ипотека",
	RealEstate:     "недвижимость",
	OilFuel:        "нефть и топливо",
	Metals:         "металлы",
	AgroFood:       "агропром и продовольствие",
	Energy:         "энергетика и тарифы",
	Logistics:      "логистика и перевозки",
	TradeSanctions: "внешняя торговля и санкции",
	TaxRegulation:  "налоги и регулирование",
	LaborMarket:    "рынок труда",
	BudgetGov:      "бюджет и госзаказ",
	Finance:        "финансовые рынки и банки",
}

// Roles — роли пользователей: десять конкретных из спецификации и две общие (c_level, other) для совместимости.
var Roles = []string{
	"owner", "ceo", "cfo", "chief_accountant", "treasurer",
	"commercial_director", "procurement_head", "logistics_head", "foreign_trade_head", "hr_director",
	"c_level", "other",
}

var RoleTitle = map[string]string{
	"owner":               "Собственник",
	"ceo":                 "Генеральный директор",
	"cfo":                 "Финансовый директор",
	"chief_accountant":    "Главный бухгалтер",
	"treasurer":           "Руководитель казначейства",
	"commercial_director": "Коммерческий директор",
	"procurement_head":    "Руководитель закупок",
	"logistics_head":      "Руководитель логистики",
	"foreign_trade_head":  "Руководитель ВЭД",
	"hr_director":         "HR-директор",
	"c_level":             "Руководитель направления",
	"other":               "Сотрудник",
}

// RoleSummary — приоритетные темы роли для экрана выбора.
var RoleSummary = map[string]string{
	"owner":               "Рынки, инвестиционные условия, развитие",
	"ceo":                 "Спрос, ограничения, условия работы",
	"cfo":                 "Финансирование, цены, издержки",
	"chief_accountant":    "Учёт, документы, отчётность",
	"treasurer":           "Расчёты, ставки, валютные условия",
	"commercial_director": "Спрос, цены, условия продажи",
	"procurement_head":    "Стоимость и доступность закупаемого",
	"logistics_head":      "Перевозки, тарифы, ограничения",
	"foreign_trade_head":  "Внешнеторговые правила и ограничения",
	"hr_director":         "Рынок труда, условия найма, расходы на персонал",
	"c_level":             "Влияние на своё направление",
	"other":               "Общее влияние на компанию",
}

// RoleFactorWeight — насколько роль чувствительна к фактору. По умолчанию 1. Это стартовые настройки, а не
// откалиброванные значения. Закупкам товарный фактор задан для всех товарных рынков: вес работает только
// при чувствительности компании к фактору, то есть по её отрасли.
var RoleFactorWeight = map[string]map[string]float64{
	"treasurer":           {KeyRate: 1.6, FX: 1.6, Finance: 1.4, Inflation: 1.1},
	"cfo":                 {KeyRate: 1.4, FX: 1.3, TaxRegulation: 1.5, Inflation: 1.2, Finance: 1.2},
	"chief_accountant":    {TaxRegulation: 3.0, LaborMarket: 1.3, KeyRate: 0.8, FX: 0.9},
	"ceo":                 {ConsumerDemand: 1.2, Construction: 1.2, TradeSanctions: 1.2, Logistics: 1.1},
	"owner":               {ConsumerDemand: 1.2, Construction: 1.2, TradeSanctions: 1.2, BudgetGov: 1.1},
	"commercial_director": {ConsumerDemand: 1.6, Inflation: 1.3, FX: 1.2},
	"procurement_head": {OilFuel: 1.5, Metals: 1.5, AgroFood: 1.5, Energy: 1.5,
		FX: 1.4, TradeSanctions: 1.4, Logistics: 1.2},
	"logistics_head":     {Logistics: 1.8, OilFuel: 1.4, TradeSanctions: 1.2},
	"foreign_trade_head": {TradeSanctions: 1.8, FX: 1.6, Logistics: 1.3},
	"hr_director":        {LaborMarket: 2.0, TaxRegulation: 1.3, Inflation: 1.2},
}

// RoleWeightPower — откалиброванная степень ролевых множителей: m → m^1,5 (rank_lab на разметке rank-v6,
// 26.10.2026). Как ROLE_WEIGHT_POWER в ml/app/taxonomy.py.
const RoleWeightPower = 1.5

func RoleWeight(role, factor string) float64 {
	if w, ok := RoleFactorWeight[role][factor]; ok {
		return math.Pow(w, RoleWeightPower)
	}
	return 1
}

// CountryCurrency — предполагаемая валюта расчётов с контрагентами страны: национальная валюта, для стран ЕС — евро,
// для Гонконга и Макао — юань. Пустая строка — расчёты в рублях (иностранной валюты нет). Страны вне таблицы валюты
// не дают: прежнее «неизвестная — значит доллар» давало ложную условную связь с новостями о долларе. Таблица
// покрывает все страны ФТС из выгрузки клиентов (df_Uid_data_hack.csv, 128 стран).
var CountryCurrency = map[string]string{
	"КИТАЙ": "CNY", "ГОНКОНГ": "CNY", "МАКАО": "CNY", "ТАЙВАНЬ": "TWD", "ТУРЦИЯ": "TRY", "ОАЭ": "AED", "ИНДИЯ": "INR",
	"КАЗАХСТАН": "KZT", "УЗБЕКИСТАН": "UZS", "КИРГИЗИЯ": "KGS", "БЕЛАРУСЬ": "BYN", "БЕЛОРУССИЯ": "BYN",
	"АРМЕНИЯ": "AMD", "ТАДЖИКИСТАН": "TJS", "АЗЕРБАЙДЖАН": "AZN", "ГРУЗИЯ": "GEL", "МОНГОЛИЯ": "MNT",
	"ТУРКМЕНИСТАН": "TMT", "МОЛДОВА": "MDL", "АБХАЗИЯ": "", "ЮЖНАЯ ОСЕТИЯ": "",
	"США": "USD", "ВЕЛИКОБРИТАНИЯ": "GBP", "ЯПОНИЯ": "JPY", "КОРЕЯ, РЕСПУБЛИКА": "KRW", "ЮЖНАЯ КОРЕЯ": "KRW",
	"СЕВЕРНАЯ КОРЕЯ": "KPW", "КАНАДА": "CAD", "АВСТРАЛИЯ": "AUD", "ШВЕЙЦАРИЯ": "CHF", "ЛИХТЕНШТЕЙН": "CHF",
	"НОРВЕГИЯ": "NOK", "СЕРБИЯ": "RSD", "БОСНИЯ И ГЕРЦЕГОВИНА": "BAM", "СЕВЕРНАЯ МАКЕДОНИЯ": "MKD",
	"ГЕРМАНИЯ": "EUR", "ИТАЛИЯ": "EUR", "ФРАНЦИЯ": "EUR", "ИСПАНИЯ": "EUR", "НИДЕРЛАНДЫ": "EUR",
	"ЛАТВИЯ": "EUR", "ЛИТВА": "EUR", "ЭСТОНИЯ": "EUR", "ФИНЛЯНДИЯ": "EUR", "АВСТРИЯ": "EUR",
	"БЕЛЬГИЯ": "EUR", "ПОЛЬША": "EUR", "ЧЕХИЯ": "EUR", "СЛОВАКИЯ": "EUR", "ГРЕЦИЯ": "EUR", "КИПР": "EUR",
	"ДАНИЯ": "EUR", "БОЛГАРИЯ": "EUR", "ВЕНГРИЯ": "EUR", "СЛОВЕНИЯ": "EUR", "ПОРТУГАЛИЯ": "EUR", "ШВЕЦИЯ": "EUR",
	"РУМЫНИЯ": "EUR", "ХОРВАТИЯ": "EUR", "ИРЛАНДИЯ": "EUR", "ЛЮКСЕМБУРГ": "EUR", "АНДОРРА": "EUR", "САН-МАРИНО": "EUR",
	"ВЬЕТНАМ": "VND", "ТАИЛАНД": "THB", "МАЛАЙЗИЯ": "MYR", "ИНДОНЕЗИЯ": "IDR", "СИНГАПУР": "SGD", "ФИЛИППИНЫ": "PHP",
	"МЬЯНМА": "MMK", "ЛАОС": "LAK", "КАМБОДЖА": "KHR", "БАНГЛАДЕШ": "BDT", "ПАКИСТАН": "PKR", "ШРИ-ЛАНКА": "LKR",
	"НЕПАЛ": "NPR", "БУТАН": "BTN", "МАЛЬДИВЫ": "MVR", "АФГАНИСТАН": "AFN", "ИРАН": "IRR", "ИРАК": "IQD",
	"ИЗРАИЛЬ": "ILS", "ЛИВАН": "LBP", "ИОРДАНИЯ": "JOD", "САУДОВСКАЯ АРАВИЯ": "SAR", "КАТАР": "QAR", "КУВЕЙТ": "KWD",
	"БАХРЕЙН": "BHD", "ОМАН": "OMR", "ЙЕМЕН": "YER",
	"ЕГИПЕТ": "EGP", "ЛИВИЯ": "LYD", "ТУНИС": "TND", "АЛЖИР": "DZD", "МАРОККО": "MAD", "ЭФИОПИЯ": "ETB",
	"КЕНИЯ": "KES", "ТАНЗАНИЯ": "TZS", "УГАНДА": "UGX", "РУАНДА": "RWF", "ЗАМБИЯ": "ZMW", "НАМИБИЯ": "NAD",
	"ЮЖНАЯ АФРИКА": "ZAR", "НИГЕРИЯ": "NGN", "ГАНА": "GHS", "ГВИНЕЯ": "GNF", "ДЖИБУТИ": "DJF", "СЕЙШЕЛЫ": "SCR",
	"МАЛИ": "XOF", "НИГЕР": "XOF", "СЕНЕГАЛ": "XOF", "БУРКИНА-ФАСО": "XOF", "КОТ Д'ИВУАР": "XOF",
	"КАМЕРУН": "XAF", "ГАБОН": "XAF", "КОНГО": "XAF",
	"БРАЗИЛИЯ": "BRL", "АРГЕНТИНА": "ARS", "ЧИЛИ": "CLP", "ПЕРУ": "PEN", "КОЛУМБИЯ": "COP", "ЭКВАДОР": "USD",
	"БОЛИВИЯ": "BOB", "ПАРАГВАЙ": "PYG", "УРУГВАЙ": "UYU", "МЕКСИКА": "MXN", "КОСТА-РИКА": "CRC", "ПАНАМА": "USD",
	"ОСТРОВА КАЙМАН": "KYD", "МАРШАЛЛОВЫ ОСТРОВА": "USD",
}

// Currencies — валюты по списку стран без повторов. Страны вне таблицы и рублёвые валюты не дают.
func Currencies(countries []string) []string {
	var out []string
	for _, c := range countries {
		if cur := CountryCurrency[c]; cur != "" && !slices.Contains(out, cur) {
			out = append(out, cur)
		}
	}
	return out
}

// okvedFactor — фактор, заданный префиксом кода ОКВЭД. Более длинный префикс точнее.
type okvedFactor struct {
	prefix string
	factor string
}

var okvedFactors = []okvedFactor{
	{"06", OilFuel}, {"09.1", OilFuel}, {"19", OilFuel}, {"46.71", OilFuel}, {"47.3", OilFuel}, {"49.5", OilFuel},
	{"07", Metals}, {"24", Metals}, {"25", Metals}, {"46.72", Metals},
	{"01", AgroFood}, {"03", AgroFood}, {"10", AgroFood}, {"11", AgroFood}, {"46.2", AgroFood}, {"46.3", AgroFood}, {"46.17", AgroFood},
	{"05", Energy}, {"35", Energy}, {"36", Energy},
	{"23", Construction}, {"41", Construction}, {"42", Construction}, {"43", Construction}, {"46.73", Construction},
	{"68", RealEstate},
	{"45", ConsumerDemand}, {"47", ConsumerDemand}, {"55", ConsumerDemand}, {"56", ConsumerDemand}, {"13", ConsumerDemand}, {"14", ConsumerDemand},
	{"49", Logistics}, {"50", Logistics}, {"51", Logistics}, {"52", Logistics}, {"53", Logistics},
	{"64", Finance}, {"65", Finance}, {"66", Finance},
	{"42.1", BudgetGov}, {"84", BudgetGov},
}

// OkvedFactors — отраслевые факторы для кода ОКВЭД.
func OkvedFactors(code string) []string {
	var out []string
	for _, of := range okvedFactors {
		if strings.HasPrefix(code, of.prefix) && !slices.Contains(out, of.factor) {
			out = append(out, of.factor)
		}
	}
	return out
}

// IndicatorTitle — названия показателей прогнозов банка.
var IndicatorTitle = map[string]string{
	"key_rate_eop":      "ключевая ставка на конец года",
	"key_rate_avg":      "средняя ключевая ставка за год",
	"cpi_dec_dec":       "инфляция (дек./дек.)",
	"usd_rub_eop":       "курс доллара на конец года",
	"cny_rub_eop":       "курс юаня на конец года",
	"gdp_yoy":           "рост ВВП",
	"investment_yoy":    "динамика инвестиций",
	"consumption_yoy":   "рост потребления",
	"imports_yoy":       "рост импорта",
	"unemployment_eop":  "безработица на конец года",
	"nominal_wages_yoy": "рост номинальных зарплат",
	"retail_yoy":        "рост розничного оборота",
}

// legacyRoles — короткие коды четырёх ролей из первой версии backend. Они остались в старых cookie
// и в данных до миграции 00021; везде используются длинные коды, как в интерфейсе и ML.
var legacyRoles = map[string]string{
	"commercial": "commercial_director", "procurement": "procurement_head",
	"foreign_trade": "foreign_trade_head", "hr": "hr_director",
}

// CanonicalRole переводит устаревший короткий код роли в действующий; остальные коды не меняет.
func CanonicalRole(role string) string {
	if r, ok := legacyRoles[role]; ok {
		return r
	}
	return role
}
