package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistrableDomain(t *testing.T) {
	for host, want := range map[string]string{
		"rssexport.rbc.ru": "rbc.ru", "www.interfax.ru": "interfax.ru", "mintrud.gov.ru": "mintrud.gov.ru",
		"TASS.RU": "tass.ru", "localhost": "localhost",
	} {
		if got := RegistrableDomain(host); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}
}

// Исключения дописываются, пока запрос помещается в предел длины; остальные домены отсекаются в выдаче.
func TestWithExclusions(t *testing.T) {
	if got := WithExclusions("дизель экспорт", []string{"rbc.ru", "tass.ru"}); got != "дизель экспорт -site:rbc.ru -site:tass.ru" {
		t.Errorf("query = %q", got)
	}
	many := make([]string, 200)
	for i := range many {
		many[i] = "source-number-" + strings.Repeat("x", i%7) + ".ru"
	}
	if got := WithExclusions("запрос", many); len(got) > maxQueryBytes || !strings.Contains(got, "-site:") {
		t.Errorf("long exclusion list: %d bytes", len(got))
	}
	// Запрос, который сам не помещается в предел, уходит без исключений: они отсекаются после выдачи.
	long := strings.Repeat("я", 200)
	if got := WithExclusions(long, []string{"rbc.ru"}); got != long {
		t.Errorf("long query got exclusions: %d bytes", len(got))
	}
}

func TestExcluded(t *testing.T) {
	domains := []string{"rbc.ru", "tass.ru"}
	for raw, want := range map[string]bool{
		"https://www.rbc.ru/economics/1": true, "https://rbc.ru/a": true, "https://tass.ru/x": true,
		"https://notrbc.ru/a": false, "https://example.org/rbc.ru": false,
	} {
		if got := Excluded(raw, domains); got != want {
			t.Errorf("%s: %v", raw, got)
		}
	}
}

// Клиент отправляет исключения в запросе и отсекает исключённые домены, даже если поисковик их вернул.
func TestSearXNGExcludesParsedSources(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results": [
			{"url": "https://www.rbc.ru/economics/1", "title": "РБК"},
			{"url": "https://example.org/news/1", "title": "Новый источник"}]}`)) //nolint:errcheck
	}))
	defer srv.Close()
	c, err := NewSearXNG(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Search(context.Background(), Query{Text: "дизель", Exclude: []string{"rbc.ru"}})
	if err != nil || len(res) != 1 || res[0].URL != "https://example.org/news/1" {
		t.Fatalf("results = %+v, err %v", res, err)
	}
	if gotQuery != "дизель -site:rbc.ru" {
		t.Errorf("query sent = %q", gotQuery)
	}
}
