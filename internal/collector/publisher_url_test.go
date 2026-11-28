package collector

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alf/internal/dbtest"
	"alf/internal/news"
)

func TestRSSKeepsPublisherURLAcrossRepeatedImports(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	const link = "https://www.registroficial.gob.ec/registro-oficial-no-405-20/"
	pubDate := time.Now().Add(-time.Hour).Format(time.RFC1123Z)
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		fmt.Fprintf(w, `<rss version="2.0"><channel><title>Boletín</title><link>https://www.registroficial.gob.ec/</link><description>RSS</description><item><guid>bulletin-405</guid><title>Registro Oficial 405</title><link>%s</link><pubDate>%s</pubDate><description>Resumen de medidas oficiales.</description></item></channel></rss>`, link, pubDate)
	}))
	defer feed.Close()
	if _, err := pool.Exec(ctx, "UPDATE sources SET enabled=false"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE sources SET enabled=true,url=$1 WHERE id='rbc'", feed.URL); err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 7*24*time.Hour, slog.New(slog.DiscardHandler))
	collect := func(want int) {
		t.Helper()
		got, err := c.RunOnce(ctx)
		if err != nil || got != want {
			t.Fatalf("collected %d, want %d: %v", got, want, err)
		}
		var key, target string
		if err := pool.QueryRow(ctx, "SELECT url,content_url FROM news WHERE guid='bulletin-405'").Scan(&key, &target); err != nil {
			t.Fatal(err)
		}
		if key != news.NormalizeURL(link) || target != link {
			t.Fatalf("dedup %q, publisher %q", key, target)
		}
	}
	collect(1)
	if _, err := pool.Exec(ctx, "UPDATE news SET content_url=url,content_scope='full',body='previous full text' WHERE guid='bulletin-405'"); err != nil {
		t.Fatal(err)
	}
	collect(0)
	collect(0)
	var body string
	if err := pool.QueryRow(ctx, "SELECT body FROM news WHERE guid='bulletin-405'").Scan(&body); err != nil || body != "previous full text" {
		t.Fatalf("stored body %q: %v", body, err)
	}
}
