package mlstub

import (
	"slices"
	"strings"
	"testing"

	"alf/internal/mlapi"
)

func TestComposeBankView(t *testing.T) {
	base := state{
		news:    mlapi.ToolNews{Ref: "news:1", Title: "ЦБ сохранил ставку", Body: "текст"},
		factors: []string{"key_rate"},
		relevance: mlapi.ToolRelevance{Score: 0.5, Matched: []mlapi.MatchedFactor{
			{Factor: "key_rate", Title: "ключевая ставка", Reasons: []string{"есть кредиты"}, Ref: "feature:exposure.key_rate"},
		}},
	}

	// Материалов банка нет — bank_view пустой массив, ограничение говорит об этом прямо.
	ins := compose(base)
	if ins.BankView == nil || len(ins.BankView) != 0 || !slices.Contains(ins.Limitations, noBankViewLimitation) {
		t.Errorf("no bank materials: bank_view %#v, limitations %q", ins.BankView, ins.Limitations)
	}
	if problems := check(ins); len(problems) != 0 {
		t.Errorf("missing bank view must not be a self-check problem: %q", problems)
	}

	// Устаревший материал — оговорка в тексте и в ограничениях, без «нет данных».
	withStale := base
	withStale.chunks = []mlapi.ToolChunk{{Ref: "chunk:7", DocTitle: "Российская сталь", PublishedOn: "2021-04-15", Page: 1, Content: "Цены на сталь растут.", Stale: true}}
	ins = compose(withStale)
	if len(ins.BankView) != 1 || !strings.Contains(ins.BankView[0].Text, "устарел") {
		t.Errorf("stale bank view = %+v", ins.BankView)
	}
	if slices.Contains(ins.Limitations, noBankViewLimitation) ||
		!slices.ContainsFunc(ins.Limitations, func(l string) bool { return strings.Contains(l, "15.04.2021") }) {
		t.Errorf("stale limitations = %q", ins.Limitations)
	}
}

func TestMarketIndicatorsAssumedCurrency(t *testing.T) {
	for _, tc := range []struct {
		currencies []string
		want       string
	}{{[]string{"TRY", "CNY"}, "cny_rub"}, {[]string{"EUR"}, "eur_rub"}, {[]string{"GEL"}, "usd_rub"}} {
		if got := marketIndicators([]string{"fx"}, tc.currencies); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("marketIndicators(fx, %v) = %v, want %s", tc.currencies, got, tc.want)
		}
	}
}

func TestPaymentDirection(t *testing.T) {
	for q, want := range map[string]string{
		"кто мои крупнейшие поставщики?":           "recipients",
		"кто крупнейшие получатели моих платежей?": "recipients",
		"покажи контрагентов":                      "recipients",
		"кто мои крупнейшие покупатели?":           "senders",
		"от каких клиентов идут деньги?":           "senders",
		"кто отправители платежей?":                "senders",
		"какой прогноз ставки?":                    "",
	} {
		if got := paymentDirection(q); got != want {
			t.Errorf("paymentDirection(%q) = %q, want %q", q, got, want)
		}
	}
}
