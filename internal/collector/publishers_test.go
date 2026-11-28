package collector

import (
	"alf/internal/websearch"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHTMLCardsBindPublisherLinkAndDate(t *testing.T) {
	base, err := url.Parse("https://example.org/news/")
	if err != nil {
		t.Fatal(err)
	}
	card := HTMLCard{Item: "article", Link: "a", Date: "time", Layout: "02.01.2006 15:04", Zone: "Europe/Moscow"}
	page := `<time>01.01.2020 10:00</time>
 <article><a href="/story">Таможня <b>изменила</b><span hidden>Cookie</span> тарифы</a><time>27.11.2026 11:00</time></article>
 <article><a href="/story">Дубль</a><time>27.11.2026 11:00</time></article>
 <article><a href="//other.org/news">Другая площадка</a><time>27.11.2026 11:00</time></article>
 <article><a href="/undated">Без даты</a></article>`
	entries, err := card.entries(base, strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries: %+v", entries)
	}
	e := entries[0]
	if e.title != "Таможня изменила тарифы" || e.link != "https://example.org/story" || e.date.UTC().Format(time.RFC3339) != "2026-11-27T08:00:00Z" {
		t.Fatalf("publication: %+v", e)
	}
	if _, err := card.entries(base, strings.NewReader("<body>changed markup</body>")); err == nil {
		t.Fatal("markup drift accepted")
	}
}

func TestGovUKReadsOriginalDateAndContinuesAfterFailedDocument(t *testing.T) {
	const updated = "2026-11-23T11:10:00Z"
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "User-agent: *\nAllow: /\n") })
	mux.HandleFunc("/api/search.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		link := "/government/old"
		if r.URL.Query().Get("start") == "1" {
			link = "/government/unavailable"
		} else if r.URL.Query().Get("start") == "2" {
			link = "/government/new"
		}
		json.NewEncoder(w).Encode(map[string]any{"total": 3, "results": []map[string]string{{"title": "Official notice", "link": link, "public_timestamp": updated}}})
	})
	mux.HandleFunc("/api/content/government/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		d := updated
		switch r.URL.Path {
		case "/api/content/government/old":
			d = "2021-01-01T00:00:00Z"
		case "/api/content/government/unavailable":
			http.Error(w, "unavailable", 503)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"first_published_at": d})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	addr, err := netip.ParseAddrPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c := New(nil, "test", 7*24*time.Hour, nil)
	c.public = websearch.NewFetcher("test", addr)
	c.now = func() time.Time { return time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC) }
	docs, err := c.publisherEntries(t.Context(), source{kind: "govuk", url: srv.URL + "/api/search.json"})
	if err == nil || len(docs) != 2 || docs[0].date.Year() != 2021 || docs[1].date.Year() != 2026 {
		t.Fatalf("publications=%+v error=%v", docs, err)
	}
}
