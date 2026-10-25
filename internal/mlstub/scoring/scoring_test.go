package scoring

import (
	"slices"
	"testing"
	"time"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

func fuelTrader() profile.Features {
	return profile.Features{
		OkvedCode: "46.71.2", OkvedName: "Торговля оптовая моторным топливом", Section: "G", Division: 46,
		FTSCountries: []string{"ГРУЗИЯ", "ПОЛЬША"}, AssumedCurrencies: []string{"GEL", "EUR"},
		RecipientSections: map[string]float64{"C": 0.6}, SenderSections: map[string]float64{"H": 0.4},
		Exposures: []profile.Exposure{
			{Factor: "key_rate", Weight: 1, Reasons: []string{"есть кредиты"}},
			{Factor: "oil_fuel", Weight: 1, Reasons: []string{"торговля топливом"}},
			{Factor: "fx", Weight: 0.9, Reasons: []string{"ВЭД"}},
			{Factor: "tax_regulation", Weight: 0.3, Reasons: []string{"налоги"}},
		},
	}
}

func TestScoreRanksRelevantAboveIrrelevant(t *testing.T) {
	now := time.Now()
	f := fuelTrader()

	keyRate := Input{
		Enrichment: mlapi.Enrichment{Factors: []string{"key_rate", "inflation"}, Importance: 0.9},
		Semantic:   0.82, Trust: 1.2, PublishedAt: now.Add(-2 * time.Hour),
	}
	gasoline := Input{
		Enrichment: mlapi.Enrichment{Factors: []string{"oil_fuel", "trade_sanctions"}, OkvedDivisions: []int{46, 19},
			Countries: []string{"ГРУЗИЯ"}, Importance: 0.8},
		Semantic: 0.86, Trust: 1, PublishedAt: now.Add(-3 * time.Hour),
	}
	wheat := Input{
		Enrichment: mlapi.Enrichment{Factors: []string{"agro_food"}, OkvedDivisions: []int{1}, Importance: 0.6},
		Semantic:   0.78, Trust: 1, PublishedAt: now.Add(-3 * time.Hour),
	}

	kr, okKR := Score(keyRate, f, "treasurer", now)
	gas, okGas := Score(gasoline, f, "ceo", now)
	wh, okWheat := Score(wheat, f, "ceo", now)

	if !okKR || !okGas {
		t.Fatalf("relevant news rejected: key rate %+v, gasoline %+v", kr, gas)
	}
	if okWheat {
		t.Errorf("unrelated news accepted: %+v", wh)
	}
	if gas.Score <= kr.Score {
		t.Errorf("gasoline export ban (sector+geo+factor) should outrank key rate for fuel trader CEO: %v <= %v", gas.Score, kr.Score)
	}
	if len(gas.Matched) == 0 || gas.Matched[0].Factor != "oil_fuel" {
		t.Errorf("matched factors = %+v", gas.Matched)
	}
	if len(gas.Reasons) == 0 {
		t.Error("no human-readable reasons")
	}
}

func TestScoreRoleWeights(t *testing.T) {
	now := time.Now()
	in := Input{Enrichment: mlapi.Enrichment{Factors: []string{"key_rate"}, Importance: 0.8}, Semantic: 0.8, PublishedAt: now}
	treasurer, _ := Score(in, fuelTrader(), "treasurer", now)
	accountant, _ := Score(in, fuelTrader(), "chief_accountant", now)
	if treasurer.Score <= accountant.Score {
		t.Errorf("key rate should matter more to treasurer: %v <= %v", treasurer.Score, accountant.Score)
	}
}

func TestScoreRecency(t *testing.T) {
	now := time.Now()
	in := Input{Enrichment: mlapi.Enrichment{Factors: []string{"oil_fuel"}, Importance: 0.8}, Semantic: 0.8, PublishedAt: now}
	fresh, _ := Score(in, fuelTrader(), "cfo", now)
	in.PublishedAt = now.Add(-96 * time.Hour)
	old, _ := Score(in, fuelTrader(), "cfo", now)
	if old.Score >= fresh.Score {
		t.Errorf("old news should score lower: %v >= %v", old.Score, fresh.Score)
	}
}

// Отрасли контрагентов называются по направлению платежей, валюта — как валюта страны ФТС, а не установленная.
func TestScorePaymentReasons(t *testing.T) {
	now := time.Now()
	f := fuelTrader()
	f.FTSCountries = nil
	in := Input{Enrichment: mlapi.Enrichment{OkvedSections: []string{"C", "H"}, Currencies: []string{"EUR"}, Importance: 0.8},
		Semantic: 0.8, PublishedAt: now}
	b, _ := Score(in, f, "ceo", now)
	want := []string{
		"затрагивает отрасль получателей ваших платежей (60% платежей)",
		"затрагивает отрасль отправителей платежей вам (40% поступлений)",
		"касается валюты страны из ваших данных ФТС: EUR",
	}
	if !slices.Equal(b.Reasons, want) {
		t.Errorf("reasons = %q", b.Reasons)
	}
}

// Контрольный расчёт из спецификации (раздел 8): узкое отраслевое изменение про рынок автозапчастей
// не попадает в ленту компании-разработчика ПО только из-за общего налогового фактора и множителя главбуха.
func TestScoreNarrowEventNeedsSubjectLink(t *testing.T) {
	now := time.Now()
	generic := profile.Exposure{Factor: "tax_regulation", Weight: 0.3, Reasons: []string{"налоги и регулирование касаются любой компании"},
		Basis: []string{profile.BasisGeneric}, Generic: true}
	software := profile.Features{OkvedCode: "62.01", Division: 62, Section: "J", Exposures: []profile.Exposure{generic}}
	autoparts := profile.Features{OkvedCode: "45.31.1", OkvedName: "Торговля оптовая автозапчастями", Division: 45, Section: "G",
		Exposures: []profile.Exposure{generic}}
	narrow := Input{
		Enrichment: mlapi.Enrichment{Factors: []string{"tax_regulation"}, Markets: []string{"auto"}, OkvedDivisions: []int{45}, Importance: 0.8},
		Semantic:   0.8, Trust: 1, PublishedAt: now,
	}

	if b, ok := Score(narrow, software, "chief_accountant", now); ok || b.Link != mlapi.LinkNone {
		t.Errorf("software company, chief accountant: ok=%v %+v", ok, b)
	}
	if b, ok := Score(narrow, autoparts, "ceo", now); !ok || b.Link != mlapi.LinkDirect {
		t.Errorf("autoparts company, CEO: ok=%v %+v", ok, b)
	}

	// Общее событие без отрасли касается всех, но множитель роли к общему фактору не применяется.
	broad := narrow
	broad.Enrichment = mlapi.Enrichment{Factors: []string{"tax_regulation"}, Importance: 0.8}
	accountant, _ := Score(broad, software, "chief_accountant", now)
	ceo, _ := Score(broad, software, "ceo", now)
	if accountant.Link != mlapi.LinkDirect || accountant.Components["factor"] != ceo.Components["factor"] {
		t.Errorf("broad event: accountant %+v, ceo %+v", accountant, ceo)
	}
}

// Связь только через страны ФТС и предполагаемую валюту — условная, с названным неизвестным условием.
func TestScoreConditionalLink(t *testing.T) {
	now := time.Now()
	f := profile.Features{OkvedCode: "62.01", Division: 62, Section: "J", FTSCountries: []string{"КИТАЙ"}, AssumedCurrencies: []string{"CNY"},
		Exposures: []profile.Exposure{{Factor: "fx", Weight: 0.9, Reasons: []string{"страны ФТС: КИТАЙ"}, Basis: []string{profile.BasisFTS}}}}
	in := Input{Enrichment: mlapi.Enrichment{Factors: []string{"fx"}, Currencies: []string{"CNY"}, Importance: 0.9}, Semantic: 0.8, Trust: 1, PublishedAt: now}
	b, ok := Score(in, f, "treasurer", now)
	if !ok || b.Link != mlapi.LinkConditional || len(b.Unknowns) == 0 {
		t.Errorf("conditional link: ok=%v %+v", ok, b)
	}
}
