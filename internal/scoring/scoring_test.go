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

// Отрасли контрагентов называются по направлению платежей, валюта — предполагаемой.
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
		"касается предполагаемой валюты расчётов: EUR",
	}
	if !slices.Equal(b.Reasons, want) {
		t.Errorf("reasons = %q", b.Reasons)
	}
}
