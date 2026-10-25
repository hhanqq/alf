package websearch

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearXNG(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		switch r.URL.Query().Get("q") {
		case "limit":
			http.Error(w, "slow down", http.StatusTooManyRequests)
		case "engines":
			fmt.Fprint(w, `{"results":[],"unresponsive_engines":[["google","Suspended: too many requests"],["bing","timeout"]]}`)
		case "down":
			fmt.Fprint(w, `{"results":[],"unresponsive_engines":[["bing","timeout"]]}`)
		case "empty":
			fmt.Fprint(w, `{"results":[],"unresponsive_engines":[]}`)
		default:
			fmt.Fprint(w, `{"results":[
				{"url":"https://www.cbr.ru/press/pr/?file=1","title":" Решение по ставке ","content":"Совет директоров...","publishedDate":"2026-10-24T13:30:00"},
				{"url":"https://www.cbr.ru/press/pr/?file=1","title":"Дубль"},
				{"url":"javascript:alert(1)","title":"Плохая ссылка"},
				{"url":"https://rbc.ru/a","title":"Без даты","content":"","publishedDate":null}]}`)
		}
	}))
	defer srv.Close()
	c, err := NewSearXNG(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	res, err := c.Search(ctx, Query{Text: "ключевая ставка", Period: "7d"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "categories=general%2Cnews&format=json&language=ru&q=%D0%BA%D0%BB%D1%8E%D1%87%D0%B5%D0%B2%D0%B0%D1%8F+%D1%81%D1%82%D0%B0%D0%B2%D0%BA%D0%B0&time_range=week" {
		t.Fatalf("query %s", got)
	}
	if len(res) != 2 || res[0].Title != "Решение по ставке" || res[0].Source != "cbr.ru" || !res[0].PublishedAt.Equal(time.Date(2026, 10, 24, 13, 30, 0, 0, time.UTC)) ||
		res[1].Source != "rbc.ru" || !res[1].PublishedAt.IsZero() {
		t.Fatalf("results %+v", res)
	}
	if _, err = c.Search(ctx, Query{Text: "limit"}); !errors.Is(err, ErrLimited) {
		t.Fatalf("429: %v", err)
	}
	if _, err = c.Search(ctx, Query{Text: "engines"}); !errors.Is(err, ErrLimited) {
		t.Fatalf("suspended engines: %v", err)
	}
	if _, err = c.Search(ctx, Query{Text: "down"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("timeout engines: %v", err)
	}
	if res, err = c.Search(ctx, Query{Text: "empty"}); err != nil || len(res) != 0 {
		t.Fatalf("empty: %v %v", res, err)
	}
	if _, err = c.Search(ctx, Query{Text: "x", Period: "decade"}); err == nil {
		t.Fatal("bad period accepted")
	}
	srv.Close()
	if _, err = c.Search(ctx, Query{Text: "offline"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("offline: %v", err)
	}
	if _, err = NewSearXNG("searxng:8080"); err == nil {
		t.Fatal("bad base url accepted")
	}
}
