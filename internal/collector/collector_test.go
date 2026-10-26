package collector

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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

// Публикация, ранее принятая из веб-поиска, пришла из RSS: строка переходит к источнику ленты и встаёт
// в очередь разметки с прежним сюжетом, строками ленты и полным веб-текстом с его метаданными.
func TestRSSAdoptsWebPublication(t *testing.T) {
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
        <item><title>Из ленты</title><link>https://www.example.com/web/?utm_source=rss</link><description>Лид ленты</description><pubDate>%[1]s</pubDate></item>
        <item><title>Чужая</title><link>https://example.com/rss</link><pubDate>%[1]s</pubDate></item>
        </channel></rss>`, now.Add(-time.Hour).Format(time.RFC1123Z))
	}))
	defer server.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,url,kind) VALUES('fixture','Fixture',$1,'rss')`, server.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `UPDATE sources SET enabled=false WHERE id<>'fixture';
		INSERT INTO companies(id) VALUES('C1');
		INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES (1,'из веба'),(2,'rss');
		INSERT INTO news(id,source_id,url,title,body,story_id,status,content_scope,content_origin,content_status,content_reason,content_url,content_fetched_at,site) OVERRIDING SYSTEM VALUE VALUES
			(1,'web','https://example.com/web','Из веба','Текст страницы',1,'enriched','full','web','available','article_container','https://example.com/web-original','2026-10-20T10:00:00Z','example.com'),
			(2,'rbc','https://example.com/rss','Другой источник',NULL,2,'matched','unknown','','not_requested','','',NULL,NULL);
		INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown) VALUES('C1','cfo',1,1,0,'{}')`)
	if err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 72*time.Hour, slog.New(slog.DiscardHandler))
	if _, err := c.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var got string
	err = pool.QueryRow(ctx, `SELECT string_agg(concat_ws('|', id, source_id, status, story_id, title, coalesce(body,'-'), coalesce(content_scope,'-')), ',' ORDER BY id) FROM news`).Scan(&got)
	if want := "1|fixture|new|1|Из ленты|Текст страницы|full,2|rbc|matched|2|Другой источник|-|unknown"; err != nil || got != want {
		t.Fatalf("news = %s, want %s (err %v)", got, want, err)
	}
	var metadataPreserved bool
	if err := pool.QueryRow(ctx, `SELECT content_origin='web' AND content_status='available' AND
        content_reason='article_container' AND content_url='https://example.com/web-original' AND
        content_fetched_at='2026-10-20T10:00:00Z'::timestamptz AND NOT content_truncated AND site='example.com'
        FROM news WHERE id=1`).Scan(&metadataPreserved); err != nil || !metadataPreserved {
		t.Fatalf("web metadata preserved=%v, err %v", metadataPreserved, err)
	}
	var feed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM feed_items WHERE story_id=1 AND news_id=1`).Scan(&feed); err != nil || feed != 1 {
		t.Fatalf("feed items %d, err %v", feed, err)
	}
	// Pipeline разметил принятую публикацию; следующий опрос ленты видит её как свою и в очередь не возвращает.
	if _, err := pool.Exec(ctx, `UPDATE news SET status='matched' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if n, err := c.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("second run: n=%d err=%v", n, err)
	}
	var status, lastError string
	if err := pool.QueryRow(ctx, `SELECT n.status, coalesce(s.last_error,'') FROM news n JOIN sources s ON s.id=n.source_id WHERE n.id=1`).Scan(&status, &lastError); err != nil || status != "matched" || lastError != "" {
		t.Fatalf("after second run: status %s, source error %q, err %v", status, lastError, err)
	}
}

// Подтверждённый полный текст из RSS улучшает неполный веб-текст и сохраняет постановку в очередь.
func TestRSSFullBodyReplacesWebBody(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	now := time.Now().UTC()
	fullBody := strings.Repeat("Полный текст ленты. ", 40) + "Заключительный абзац."
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>News</title><link>https://example.com</link><description>News</description>
        <item><title>Из ленты</title><link>https://example.com/web</link><description>Лид ленты</description><content:encoded><![CDATA[<p>%s</p><p>Заключительный абзац.</p>]]></content:encoded><pubDate>%s</pubDate></item>
        </channel></rss>`, strings.TrimSuffix(fullBody, "Заключительный абзац."), now.Add(-time.Hour).Format(time.RFC1123Z))
	}))
	defer server.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,url,kind) VALUES('fixture','Fixture',$1,'rss')`, server.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `UPDATE sources SET enabled=false WHERE id<>'fixture';
		INSERT INTO stories(id,title) OVERRIDING SYSTEM VALUE VALUES (1,'из веба');
		INSERT INTO news(id,source_id,url,title,body,story_id,status,content_scope,content_origin,content_status,site) OVERRIDING SYSTEM VALUE VALUES
			(1,'web','https://example.com/web','Из веба','Текст страницы',1,'enriched','partial','web','available','example.com')`)
	if err != nil {
		t.Fatal(err)
	}
	c := New(pool, "test-reader", 72*time.Hour, slog.New(slog.DiscardHandler))
	if n, err := c.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("run: n=%d err=%v", n, err)
	}
	var got string
	err = pool.QueryRow(ctx, `SELECT concat_ws('|', source_id, status, story_id, body,content_scope,content_origin,content_status) FROM news WHERE id=1`).Scan(&got)
	if want := "fixture|new|1|" + fullBody + "|full|rss|available"; err != nil || got != want {
		t.Fatalf("news = %s, want %s (err %v)", got, want, err)
	}
}
