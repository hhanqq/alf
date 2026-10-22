package mlstub

import (
	"slices"
	"testing"

	"alf/internal/mlapi"
)

func TestEnrich(t *testing.T) {
	keyRate := Enrich(mlapi.NewsItem{
		Title:   "Банк России сохранил ключевую ставку на уровне 14% годовых",
		Summary: "Регулятор указал на ускорение роста цен в устойчивых компонентах.",
		Source:  "cbr-press",
	})
	if !keyRate.Relevant || keyRate.Factors[0] != "key_rate" || keyRate.EventType != "monetary_policy" {
		t.Errorf("key rate: %+v", keyRate)
	}
	if keyRate.Importance < 0.6 {
		t.Errorf("regulator news importance = %v", keyRate.Importance)
	}

	gasoline := Enrich(mlapi.NewsItem{
		Title:   "Правительство продлило запрет на экспорт бензина до конца года",
		Summary: "Поставки в страны ЕАЭС и Грузию под запрет не попадают.",
	})
	if !slices.Contains(gasoline.Factors, "oil_fuel") || !slices.Contains(gasoline.Factors, "trade_sanctions") {
		t.Errorf("gasoline factors: %v", gasoline.Factors)
	}
	if !slices.Contains(gasoline.OkvedDivisions, 46) || !slices.Contains(gasoline.Countries, "ГРУЗИЯ") {
		t.Errorf("gasoline divisions %v countries %v", gasoline.OkvedDivisions, gasoline.Countries)
	}

	football := Enrich(mlapi.NewsItem{Title: "Сборная завершила сбор матчем с командой из Азии"})
	if football.Relevant || len(football.Factors) != 0 {
		t.Errorf("football should be irrelevant: %+v", football)
	}

	// «стало» не должно давать фактор «металлы» (префикс «сталь», а не «стал»).
	if e := Enrich(mlapi.NewsItem{Title: "Стало известно о переносе сроков"}); slices.Contains(e.Factors, "metals") {
		t.Errorf("false metals match: %v", e.Factors)
	}
}

func TestSentences(t *testing.T) {
	got := sentences("Первое. Второе! Третье?", 2)
	if !slices.Equal(got, []string{"Первое.", "Второе!"}) {
		t.Errorf("got %q", got)
	}
}
