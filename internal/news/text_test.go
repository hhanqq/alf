package news

import "testing"

func TestNormalizeURL(t *testing.T) {
	tests := map[string]string{
		"https://www.RBC.ru/economics/1/?utm_source=rss&id=5#top": "https://rbc.ru/economics/1?id=5",
		"http://government.ru/news/123/":                          "https://government.ru/news/123",
		"seed/demo_news.json":                                     "seed/demo_news.json",
		"demo://demo-keyrate-hold":                                "demo://demo-keyrate-hold",
	}
	for in, want := range tests {
		if got := NormalizeURL(in); got != want {
			t.Errorf("NormalizeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripHTML(t *testing.T) {
	got := StripHTML("<p>Ставка&nbsp;—  <b>14%</b></p>\n<br/>годовых", 0)
	if got != "Ставка — 14% годовых" {
		t.Errorf("got %q", got)
	}
	if got := StripHTML("абвгд", 3); got != "абв…" {
		t.Errorf("limit: got %q", got)
	}
}

func TestSimHash(t *testing.T) {
	a := SimHash("Банк России сохранил ключевую ставку на уровне 14% годовых")
	b := SimHash("Банк России сохранил ключевую ставку на уровне 14%")
	c := SimHash("Цены на пшеницу на мировом рынке выросли после засухи")
	if near, far := Hamming(a, b), Hamming(a, c); near >= far || far < 20 {
		t.Errorf("near duplicates distance = %d, different titles = %d", near, far)
	}
	// Разные дни и курсы при одинаковых словах — не дубль по отпечатку (порог склейки — 6).
	d23 := SimHash("ЦБ снизил официальный курс доллара на 23 октября до 81,13")
	d24 := SimHash("ЦБ снизил официальный курс доллара на 24 октября до 80,54")
	if d := Hamming(d23, d24); d <= 6 {
		t.Errorf("different dates and rates: distance = %d, want > 6", d)
	}
}
