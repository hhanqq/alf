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
		if err := pool.QueryRow(ctx, "SELECT url,publisher_url FROM news WHERE guid='bulletin-405'").Scan(&key, &target); err != nil {
			t.Fatal(err)
		}
		if key != news.NormalizeURL(link) || target != link {
			t.Fatalf("dedup %q, publisher %q", key, target)
		}
	}
	collect(1)
	if _, err := pool.Exec(ctx, "UPDATE news SET publisher_url=NULL,content_scope='full',body='previous full text' WHERE guid='bulletin-405'"); err != nil {
		t.Fatal(err)
	}
	collect(0)
	collect(0)
	var body string
	if err := pool.QueryRow(ctx, "SELECT body FROM news WHERE guid='bulletin-405'").Scan(&body); err != nil || body != "previous full text" {
		t.Fatalf("stored body %q: %v", body, err)
	}
}

func TestHeadlineOnlyAdoptsWebPublicationWithoutBody(t *testing.T) {
	ctx := t.Context()
	pool := dbtest.Pool(t)
	const link = "https://www.publisher.example/item/"
	key := news.NormalizeURL(link)
	if _, err := pool.Exec(ctx, `INSERT INTO news(source_id,url,title,summary,body,content_scope,content_origin)
		VALUES ('web',$1,'Article','Old summary','Cached body','full','web')`, key); err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 7*24*time.Hour, slog.New(slog.DiscardHandler))
	content := rssContent{scope: "unknown", status: "not_requested", reason: "publisher_headline_only"}
	for _, wantChange := range []bool{true, false} {
		changed, err := c.insert(ctx, "rbc", "", link, "Article", "", "", time.Now(), content)
		if err != nil || changed != wantChange {
			t.Fatalf("changed=%v want=%v err=%v", changed, wantChange, err)
		}
	}
	var clean bool
	if err := pool.QueryRow(ctx, `SELECT source_id='rbc' AND body IS NULL AND summary IS NULL AND
		content_scope='unknown' AND content_reason='publisher_headline_only' AND publisher_url=$2
		FROM news WHERE url=$1`, key, link).Scan(&clean); err != nil || !clean {
		t.Fatalf("headline policy applied=%v err=%v", clean, err)
	}
}
