// Package profile строит бизнес-контекст компании из данных кейса: отрасль, продукты банка,
// внешняя торговля, контрагенты по платежам, группа и связи через физлиц.
// Профиль — основа персонализации: из него берутся факторы влияния и текст для эмбеддинга.
package profile

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alf/internal/taxonomy"
)

// Features — признаки компании. Хранятся в company_profiles.features.
type Features struct {
	CompanyID   string  `json:"company_id"`
	OkvedCode   string  `json:"okved_code"`
	OkvedName   string  `json:"okved_name"`
	Section     string  `json:"okved_section"`
	SectionName string  `json:"okved_section_name"`
	Division    int     `json:"okved_division"`
	RevenueRub  float64 `json:"revenue_rub"`
	Workers     string  `json:"workers,omitzero"`
	ClientType  string  `json:"client_type"`
	Stage       string  `json:"eco_stage,omitzero"`
	Age         string  `json:"age,omitzero"`
	Region      string  `json:"region,omitzero"`
	City        string  `json:"city,omitzero"`

	Products     []string `json:"products"`      // продукты банка: loan, deposit, leasing ...
	FTSCountries []string `json:"fts_countries"` // страны внешней торговли по ФТС: без направления (импорт или экспорт) и валюты
	// AssumedCurrencies — гипотеза о валютах расчётов по странам ФТС (taxonomy.CountryCurrency): в данных валюты нет.
	// Не признак компании: совпадение по ней даёт только условную связь «если расчёты идут в этой валюте».
	AssumedCurrencies []string `json:"assumed_currencies"`

	// Контрагенты по платежам. Платёж подтверждает денежное взаимодействие, но не тип отношений:
	// получатель платежа не обязательно поставщик, отправитель — не обязательно покупатель.
	PaymentRecipients []Counterparty     `json:"payment_recipients"` // кому компания платит
	PaymentSenders    []Counterparty     `json:"payment_senders"`    // кто платит компании
	RecipientSections map[string]float64 `json:"recipient_sections"` // доля платежей по разделам ОКВЭД получателей
	SenderSections    map[string]float64 `json:"sender_sections"`    // доля поступлений по разделам ОКВЭД отправителей
	TopRecipientShare float64            `json:"top_recipient_share"`
	TopSenderShare    float64            `json:"top_sender_share"`

	GroupID         string   `json:"group_id,omitzero"`
	GroupSize       int      `json:"group_size"`
	GroupSections   []string `json:"group_sections"`
	LinkedCompanies int      `json:"linked_companies"` // компании с общими физлицами

	Exposures []Exposure `json:"exposures"`
}

type Counterparty struct {
	ID        string  `json:"id"`
	OkvedName string  `json:"okved_name,omitzero"`
	Section   string  `json:"okved_section,omitzero"`
	Region    string  `json:"region,omitzero"`
	AmountRub float64 `json:"amount_rub"`
	Share     float64 `json:"share"`
}

// Exposure — чувствительность компании к фактору с объяснением, откуда она взялась.
// Basis[i] — признак, из которого взята причина Reasons[i]: okved, product, fts, payments, staff или generic.
// Generic — у фактора только общие причины («касается любой компании»): это не предметная связь события
// с компанией, и ролевой множитель на неё не опирается.
type Exposure struct {
	Factor  string   `json:"factor"`
	Weight  float64  `json:"weight"`
	Reasons []string `json:"reasons"`
	Basis   []string `json:"basis"`
	Generic bool     `json:"generic,omitzero"`
}

// Признаки, из которых выведена чувствительность.
const (
	BasisOkved    = "okved"
	BasisProduct  = "product"
	BasisFTS      = "fts"
	BasisPayments = "payments"
	BasisStaff    = "staff"
	BasisGeneric  = "generic"
)

var productTitles = map[string]string{
	"loan": "кредиты", "deposit": "депозиты", "leasing": "лизинг", "guarantee": "банковские гарантии",
	"factoring": "факторинг", "salary_project": "зарплатный проект", "rko": "расчётно-кассовое обслуживание",
}

// Builder строит профили по данным в БД.
type Builder struct {
	db *pgxpool.Pool
}

func NewBuilder(db *pgxpool.Pool) *Builder { return &Builder{db: db} }

// Build собирает признаки одной компании.
func (b *Builder) Build(ctx context.Context, companyID string) (Features, error) {
	f := Features{CompanyID: companyID}
	var (
		revenue                                                   *float64
		workers, stage, age, region, city, group                  *string
		loan, deposit, leasing, guarantee, factoring, salary, rko *bool
	)
	err := b.db.QueryRow(ctx, `
		SELECT coalesce(c.okved_code, ''), coalesce(c.okved_name, ''), coalesce(c.okved_section, ''), coalesce(s.name, ''),
			coalesce(c.okved_division, 0), c.revenue::float8, c.workers_fns, coalesce(c.client_type, ''), c.eco_stage, c.age_gradation, c.region, c.city, c.group_id,
			c.has_loan, c.has_deposit, c.has_leasing, c.has_guarantee, c.has_factoring, c.has_salary_project, c.has_rko,
			c.fts_countries
		FROM companies c LEFT JOIN okved_sections s ON s.code = c.okved_section
		WHERE c.id = $1`, companyID).Scan(
		&f.OkvedCode, &f.OkvedName, &f.Section, &f.SectionName, &f.Division, &revenue,
		&workers, &f.ClientType, &stage, &age, &region, &city, &group,
		&loan, &deposit, &leasing, &guarantee, &factoring, &salary, &rko,
		&f.FTSCountries)
	if err != nil {
		return f, fmt.Errorf("company %s: %w", companyID, err)
	}
	f.RevenueRub = deref(revenue)
	f.Workers, f.Stage, f.Age = deref(workers), deref(stage), deref(age)
	f.Region, f.City, f.GroupID = deref(region), deref(city), deref(group)

	f.Products = []string{}
	for name, has := range map[string]*bool{
		"loan": loan, "deposit": deposit, "leasing": leasing, "guarantee": guarantee,
		"factoring": factoring, "salary_project": salary, "rko": rko,
	} {
		if deref(has) {
			f.Products = append(f.Products, name)
		}
	}
	slices.Sort(f.Products)
	f.AssumedCurrencies = taxonomy.Currencies(f.FTSCountries)
	if f.AssumedCurrencies == nil {
		f.AssumedCurrencies = []string{}
	}

	if f.PaymentRecipients, f.RecipientSections, err = b.counterparties(ctx, companyID, "payer_id", "beneficiary_id"); err != nil {
		return f, err
	}
	if f.PaymentSenders, f.SenderSections, err = b.counterparties(ctx, companyID, "beneficiary_id", "payer_id"); err != nil {
		return f, err
	}
	if len(f.PaymentRecipients) > 0 {
		f.TopRecipientShare = f.PaymentRecipients[0].Share
	}
	if len(f.PaymentSenders) > 0 {
		f.TopSenderShare = f.PaymentSenders[0].Share
	}

	f.GroupSections = []string{}
	if f.GroupID != "" {
		err = b.db.QueryRow(ctx, `
			SELECT count(*), coalesce(array_agg(DISTINCT okved_section) FILTER (WHERE id <> $2), '{}')
			FROM companies WHERE group_id = $1`, f.GroupID, companyID).Scan(&f.GroupSize, &f.GroupSections)
		if err != nil {
			return f, fmt.Errorf("group %s: %w", f.GroupID, err)
		}
	}
	err = b.db.QueryRow(ctx, `
		SELECT count(DISTINCT l2.company_id) FROM person_links l1
		JOIN person_links l2 ON l2.person_id = l1.person_id AND l2.company_id <> l1.company_id
		WHERE l1.company_id = $1`, companyID).Scan(&f.LinkedCompanies)
	if err != nil {
		return f, fmt.Errorf("person links: %w", err)
	}

	f.Exposures = exposures(f)
	return f, nil
}

// counterparties — топ контрагентов по сумме без платежей самой себе и распределение оборота по отраслям.
func (b *Builder) counterparties(ctx context.Context, companyID, selfCol, otherCol string) ([]Counterparty, map[string]float64, error) {
	rows, err := b.db.Query(ctx, fmt.Sprintf(`
		WITH p AS (
			SELECT %[2]s AS id, amount FROM payments WHERE %[1]s = $1 AND NOT is_self
		), total AS (SELECT sum(amount) AS s FROM p)
		SELECT p.id, coalesce(c.okved_name, ''), coalesce(c.okved_section, ''), coalesce(c.region, ''),
			p.amount::float8, (p.amount / nullif(total.s, 0))::float8
		FROM p CROSS JOIN total LEFT JOIN companies c ON c.id = p.id
		ORDER BY p.amount DESC`, selfCol, otherCol), companyID)
	if err != nil {
		return nil, nil, fmt.Errorf("counterparties: %w", err)
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Counterparty, error) {
		var c Counterparty
		err := r.Scan(&c.ID, &c.OkvedName, &c.Section, &c.Region, &c.AmountRub, &c.Share)
		return c, err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("counterparties: %w", err)
	}

	sections := map[string]float64{}
	for _, c := range all {
		sections[cmp.Or(c.Section, "?")] += c.Share
	}
	top := all[:min(5, len(all))]
	if top == nil {
		top = []Counterparty{}
	}
	return top, sections, nil
}

// exposures выводит чувствительность к факторам из признаков. Каждой оценке — объяснение и признак-основание.
// Причины говорят только то, что есть в данных: флаг продукта — отметка в срезе, а не сумма и условия договора;
// страна ФТС — внешнеторговая связь без направления, товара, маршрута и валюты.
func exposures(f Features) []Exposure {
	acc := map[string]*Exposure{}
	add := func(factor string, w float64, basis, reason string) {
		e, ok := acc[factor]
		if !ok {
			e = &Exposure{Factor: factor}
			acc[factor] = e
		}
		e.Weight = min(1, e.Weight+w)
		e.Reasons = append(e.Reasons, reason)
		e.Basis = append(e.Basis, basis)
	}

	for _, factor := range taxonomy.OkvedFactors(f.OkvedCode) {
		add(factor, 1, BasisOkved, "основной вид деятельности: "+f.OkvedName)
	}
	for _, p := range f.Products {
		switch p {
		case "loan":
			add(taxonomy.KeyRate, 0.8, BasisProduct, "есть отметка о кредитных продуктах; сумма, ставка и сроки долга в данных не указаны")
		case "leasing":
			add(taxonomy.KeyRate, 0.4, BasisProduct, "есть отметка о лизинге; предмет лизинга и зависимость платежей от ставки в данных не указаны")
		case "factoring":
			add(taxonomy.KeyRate, 0.3, BasisProduct, "есть отметка о факторинге; объём и условия в данных не указаны")
		case "deposit":
			add(taxonomy.KeyRate, 0.3, BasisProduct, "есть отметка о депозитах; размер размещённых средств в данных не указан")
		case "salary_project":
			add(taxonomy.LaborMarket, 0.4, BasisProduct, "есть отметка о зарплатном проекте; состав и расходы на персонал в данных не указаны")
		}
	}
	if len(f.FTSCountries) > 0 {
		countries := strings.Join(f.FTSCountries, ", ")
		add(taxonomy.FX, 0.9, BasisFTS, "страны внешней торговли по ФТС: "+countries+
			"; направление торговли и валюта расчётов в данных не указаны")
		add(taxonomy.TradeSanctions, 0.7, BasisFTS, "внешнеторговая связь по данным ФТС: "+countries)
		add(taxonomy.Logistics, 0.3, BasisFTS, "внешнеторговая связь по данным ФТС; способ и маршрут доставки в данных не указаны")
		add(taxonomy.TaxRegulation, 0.3, BasisFTS, "внешнеторговая связь по данным ФТС: возможны таможенные требования")
	}
	if f.Section == "G" {
		add(taxonomy.Inflation, 0.4, BasisOkved, "торговля: цены закупки и продажи")
	}
	if f.Section == "F" || f.Section == "L" {
		add(taxonomy.KeyRate, 0.4, BasisOkved, "строительство и операции с недвижимостью: стоимость финансирования отрасли зависит от ставки")
	}
	for section, share := range f.SenderSections {
		if section == "O" && share > 0.1 {
			add(taxonomy.BudgetGov, 0.6, BasisPayments, fmt.Sprintf("отправители платежей из госсектора — %.0f%% поступлений", share*100))
		}
	}
	if f.TopSenderShare > 0.3 {
		add(taxonomy.Finance, 0.2, BasisPayments, fmt.Sprintf("доля поступлений от одного отправителя — %.0f%%", f.TopSenderShare*100))
	}
	if f.Workers == "Более 251" || f.Workers == "101-250" {
		add(taxonomy.LaborMarket, 0.3, BasisStaff, "численность по ФНС: категория «"+f.Workers+"»")
	}
	add(taxonomy.TaxRegulation, 0.3, BasisGeneric, "налоги и регулирование касаются любой компании")
	add(taxonomy.Inflation, 0.2, BasisGeneric, "инфляция влияет на издержки любой компании")

	out := make([]Exposure, 0, len(acc))
	for _, e := range acc {
		e.Generic = !slices.ContainsFunc(e.Basis, func(b string) bool { return b != BasisGeneric })
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b Exposure) int {
		return cmp.Or(cmp.Compare(b.Weight, a.Weight), cmp.Compare(a.Factor, b.Factor))
	})
	return out
}

// Text — описание компании для эмбеддинга и промптов.
func Text(f Features) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Компания: %s (ОКВЭД %s, отрасль: %s). ", f.OkvedName, f.OkvedCode, f.SectionName)
	if f.RevenueRub > 0 {
		fmt.Fprintf(&b, "Годовая выручка %.1f млрд руб. ", f.RevenueRub/1e9)
	}
	if f.Region != "" {
		fmt.Fprintf(&b, "Регион: %s. ", f.Region)
	}
	if len(f.Products) > 0 {
		titles := make([]string, len(f.Products))
		for i, p := range f.Products {
			titles[i] = productTitles[p]
		}
		fmt.Fprintf(&b, "Продукты банка: %s. ", strings.Join(titles, ", "))
	}
	if len(f.FTSCountries) > 0 {
		fmt.Fprintf(&b, "Страны внешней торговли по ФТС: %s (направление и валюта не указаны). ", strings.Join(f.FTSCountries, ", "))
	}
	if names := counterpartyNames(f.PaymentRecipients); names != "" {
		fmt.Fprintf(&b, "Основные получатели платежей: %s. ", names)
	}
	if names := counterpartyNames(f.PaymentSenders); names != "" {
		fmt.Fprintf(&b, "Основные отправители платежей: %s. ", names)
	}
	var factors []string
	for _, e := range f.Exposures {
		if e.Weight >= 0.5 {
			factors = append(factors, taxonomy.FactorTitle[e.Factor])
		}
	}
	if len(factors) > 0 {
		fmt.Fprintf(&b, "Чувствительна к факторам: %s.", strings.Join(factors, ", "))
	}
	return strings.TrimSpace(b.String())
}

func counterpartyNames(cs []Counterparty) string {
	var names []string
	for _, c := range cs[:min(3, len(cs))] {
		if c.OkvedName != "" && !slices.Contains(names, c.OkvedName) {
			names = append(names, c.OkvedName)
		}
	}
	return strings.Join(names, "; ")
}

// Hash — ключ кэша инсайтов: меняется вместе с признаками.
func Hash(f Features) string {
	raw, _ := json.Marshal(f)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
