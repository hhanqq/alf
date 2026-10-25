package collector

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alf/internal/dbtest"
)

// A publication timestamp cannot be manufactured from the time of download.
func TestFetchRejectsFutureAndUndated(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	now := time.Now().UTC()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>News</title><link>https://example.com</link><description>News</description>
        <item><title>Current</title><link>https://example.com/current</link><pubDate>%s</pubDate></item>
        <item><title>Future</title><link>https://example.com/future</link><pubDate>%s</pubDate></item>
        <item><title>Undated</title><link>https://example.com/undated</link></item>
        </channel></rss>`, now.Add(-time.Hour).Format(time.RFC1123Z), now.Add(12*time.Hour).Format(time.RFC1123Z))
	}))
	defer server.Close()
	if _, err := pool.Exec(ctx, `UPDATE sources SET enabled=false`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,url,kind) VALUES('fixture','Fixture',$1,'rss')`, server.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 72*time.Hour, slog.New(slog.DiscardHandler))
	n, err := c.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("collected %d publications; want only the dated, already published item", n)
	}
	var title string
	if err := pool.QueryRow(ctx, `SELECT title FROM news`).Scan(&title); err != nil || title != "Current" {
		t.Fatalf("title=%q err=%v", title, err)
	}
}

func TestWebLink(t *testing.T) {
	for link, want := range map[string]bool{
		"https://www.rbc.ru/economics/1": true,
		"HTTP://example.com/a":           true,
		" https://example.com/a ":        true,
		"javascript:alert(1)":            false,
		"data:text/html,<script>":        false,
		"//example.com/a":                false,
		"/news/1":                        false,
		"":                               false,
		"ftp://example.com/file":         false,
		"https:///no-host":               false,
	} {
		if got := webLink(link); got != want {
			t.Errorf("webLink(%q) = %v, want %v", link, got, want)
		}
	}
}

func TestFirstRSSParagraph(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  <p>First</p><p>Second</p> ", "<p>First"},
		{"First\n\nSecond", "First"},
		{"First<br/>Second", "First"},
	} {
		if got := firstParagraph(tc.input); got != tc.want {
			t.Errorf("first paragraph=%q want %q", got, tc.want)
		}
	}
}

// A scheduled item must be retried after its date arrives even if the RSS ETag
// has not changed. Otherwise a successful conditional GET loses it forever.
func TestFutureItemIsRetriedAfterPublication(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("ETag", `"v1"`)
		fmt.Fprintf(w, `<rss version="2.0"><channel><title>News</title><link>https://example.com</link><description>News</description><item><title>Scheduled</title><link>https://example.com/scheduled</link><pubDate>%s</pubDate></item></channel></rss>`, now.Add(time.Hour).Format(time.RFC1123Z))
	}))
	defer server.Close()
	if _, err := pool.Exec(ctx, `UPDATE sources SET enabled=false`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,url,kind) VALUES('fixture','Fixture',$1,'rss')`, server.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 72*time.Hour, slog.New(slog.DiscardHandler))
	c.now = func() time.Time { return now }
	if n, err := c.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("before publication: n=%d err=%v", n, err)
	}
	c.now = func() time.Time { return now.Add(2 * time.Hour) }
	if n, err := c.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("after publication: n=%d err=%v", n, err)
	}
}
