package taxonomy

import (
	"slices"
	"testing"
)

func TestCurrencies(t *testing.T) {
	cases := []struct {
		countries []string
		want      []string
	}{
		{[]string{"КИТАЙ", "ГОНКОНГ", "ТУРЦИЯ"}, []string{"CNY", "TRY"}},
		// Страна вне таблицы валюты не даёт: раньше она молча становилась долларом.
		{[]string{"АТЛАНТИДА", "ГРУЗИЯ"}, []string{"GEL"}},
		{[]string{"ЕГИПЕТ", "ДАНИЯ", "ПОЛЬША"}, []string{"EGP", "EUR"}},
		// Абхазия и Южная Осетия — рублёвые расчёты, иностранной валюты нет.
		{[]string{"АБХАЗИЯ", "ЮЖНАЯ ОСЕТИЯ"}, nil},
		{nil, nil},
	}
	for _, c := range cases {
		if got := Currencies(c.countries); !slices.Equal(got, c.want) {
			t.Errorf("Currencies(%v) = %v, want %v", c.countries, got, c.want)
		}
	}
}
