// Package demo describes company logins and the roles available in the demonstration.
// A role is a personalization context, never an additional user or financial permission.
package demo

import "slices"

const BankLogin = "alfa-demo"
const PublicLogin = "alphapublic"
const BankCompanyID = "U_9250"

type Company struct {
	ID, Login, Title string
	Roles            []string
}

var Companies = []Company{
	{"U_9250", "infra", "Инфраструктурное строительство", []string{"ceo", "cfo", "chief_accountant", "procurement_head"}},
	{"U_2222", "parts", "Оптовая торговля автозапчастями", []string{"owner", "commercial_director", "procurement_head", "foreign_trade_head"}},
	{"U_102920", "food", "Оптовая торговля продуктами", []string{"ceo", "commercial_director", "logistics_head", "hr_director"}},
	{"U_26030", "fuel", "Оптовая торговля топливом", []string{"cfo", "treasurer", "procurement_head", "foreign_trade_head"}},
	{"U_3263", "logistics", "Грузоперевозки", []string{"owner", "cfo", "logistics_head", "hr_director"}},
}

func CompanyByID(id string) (Company, bool) {
	for _, c := range Companies {
		if c.ID == id {
			return c, true
		}
	}
	return Company{}, false
}

// RolesFor returns the four company contexts. Legacy cookies keep their original
// role until an explicit selection; the original user row is never rewritten.
func RolesFor(companyID, originalRole string) []string {
	if c, ok := CompanyByID(companyID); ok {
		return slices.Clone(c.Roles)
	}
	return []string{originalRole}
}

var RoleDescription = map[string]string{
	"owner":               "Рынки, инвестиционные условия и направления развития бизнеса.",
	"ceo":                 "Спрос, условия работы и существенные обязательства компании.",
	"cfo":                 "Финансирование, цены, издержки и финансовый план.",
	"chief_accountant":    "Учёт, документы, отчётность и применимые периоды.",
	"treasurer":           "Расчёты, ставки и условия денежных операций.",
	"commercial_director": "Спрос, цены, условия продажи и предложения покупателям.",
	"procurement_head":    "Стоимость, доступность и условия закупки товаров и ресурсов.",
	"logistics_head":      "Перевозки, тарифы, ограничения, доставка и хранение.",
	"foreign_trade_head":  "Правила внешней торговли, ограничения и условия операций.",
	"hr_director":         "Рынок труда, условия найма и расходы на персонал.",
	"c_level":             "События, влияющие на решения вашего направления.",
	"other":               "События и условия, значимые для решений компании.",
}
