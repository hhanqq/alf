package profile

import (
	"slices"
	"strings"
	"testing"
)

// Причины чувствительности говорят только то, что есть в данных: без валют, направления торговли и текущих платежей.
func TestExposuresStayWithinData(t *testing.T) {
	f := Features{OkvedCode: "46.71.2", OkvedName: "Торговля оптовая моторным топливом", Section: "G",
		Products: []string{"leasing", "loan"}, FTSCountries: []string{"ГРУЗИЯ"}, AssumedCurrencies: []string{"GEL"}}
	byFactor := map[string]Exposure{}
	for _, e := range exposures(f) {
		if len(e.Basis) != len(e.Reasons) {
			t.Errorf("%s: %d reasons, %d basis", e.Factor, len(e.Reasons), len(e.Basis))
		}
		for _, r := range e.Reasons {
			for _, banned := range []string{"предположительно", "GEL", "импорт", "платежи зависят", "определяет стоимость долга"} {
				if strings.Contains(r, banned) {
					t.Errorf("%s: reason %q claims %q", e.Factor, r, banned)
				}
			}
		}
		byFactor[e.Factor] = e
	}
	if e := byFactor["key_rate"]; e.Generic || !slices.Equal(e.Basis, []string{BasisProduct, BasisProduct}) {
		t.Errorf("key_rate = %+v", e)
	}
	if e := byFactor["fx"]; e.Generic || !slices.Equal(e.Basis, []string{BasisFTS}) {
		t.Errorf("fx = %+v", e)
	}
	// Налоги у компании без ВЭД — только общая причина; у компании с ВЭД есть и предметная.
	if e := byFactor["tax_regulation"]; e.Generic {
		t.Errorf("tax_regulation with FTS is not generic: %+v", e)
	}
	for _, e := range exposures(Features{OkvedCode: "62.01", Section: "J"}) {
		if e.Factor == "tax_regulation" && !e.Generic {
			t.Errorf("tax_regulation without other basis must be generic: %+v", e)
		}
	}
}
