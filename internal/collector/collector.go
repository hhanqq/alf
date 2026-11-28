// Package collector собирает публикации издателей и рыночные данные ЦБ.
//
// У RSS используются условные запросы; HTML-рубрики и открытые API опрашиваются по реестру.
package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/atom"
	"github.com/temoto/robotstxt"

	"alf/internal/cbr"
	"alf/internal/news"
	"alf/internal/websearch"
)

const (
	summaryLimit = 1000
	bodyLimit    = 200000
)

type Collector struct {
	db     *pgxpool.Pool
	http   *http.Client
	public *websearch.Fetcher
	ua     string
	maxAge time.Duration // старые записи лент не загружаем
	log    *slog.Logger

	mu       sync.Mutex
	robots   map[string]*robotstxt.Group // по хосту, на время одного прохода
	policies map[string]string
	now      func() time.Time
}

func New(db *pgxpool.Pool, userAgent string, maxAge time.Duration, log *slog.Logger) *Collector {
	return &Collector{
		db:     db,
		public: websearch.NewFetcher(userAgent),
		http:   &http.Client{Timeout: 30 * time.Second},
		ua:     userAgent,
		maxAge: maxAge,
		log:    log,
	}
}

type source struct {
	headlineOnly       bool
	id, url, kind      string
	card               *HTMLCard
	etag, lastModified *string
}

// RunOnce опрашивает все включённые источники параллельно.
func (c *Collector) RunOnce(ctx context.Context) (int, error) {
	rows, err := c.db.Query(ctx, `SELECT id, url, etag, last_modified,kind,html_card,headline_only FROM sources WHERE enabled AND kind IN ('rss','html','govuk')`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var sources []source
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.id, &s.url, &s.etag, &s.lastModified, &s.kind, &s.card, &s.headlineOnly); err != nil {
			return 0, err
		}
		sources = append(sources, s)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	c.mu.Lock()
	c.robots = map[string]*robotstxt.Group{}
	c.mu.Unlock()

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		total int
	)
	for _, s := range sources {
		wg.Go(func() {
			n, err := c.fetchSource(ctx, s)
			errText := ""
			if err != nil {
				errText = err.Error()
				c.log.Warn("source failed", "source", s.id, "err", err)
			}
			c.db.Exec(ctx, `UPDATE sources SET last_fetched_at = now(), last_error = nullif($2, '') WHERE id = $1`, //nolint:errcheck
				s.id, errText)
			mu.Lock()
			total += n
			mu.Unlock()
		})
	}
	wg.Wait()
	return total, nil
}

func (c *Collector) fetchSource(ctx context.Context, s source) (int, error) {
	if s.kind == "html" || s.kind == "govuk" {
		return c.collectPublisher(ctx, s)
	}
	allowed, err := c.allowed(ctx, s.url)
	if err != nil {
		return 0, fmt.Errorf("robots.txt: %w", err)
	}
	if !allowed {
		return 0, fmt.Errorf("disallowed by robots.txt")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", c.ua)
	if s.etag != nil {
		req.Header.Set("If-None-Match", *s.etag)
	}
	if s.lastModified != nil {
		req.Header.Set("If-Modified-Since", *s.lastModified)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return 0, nil
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("status %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, probeBodyLimit+1))
	if err != nil {
		return 0, fmt.Errorf("read feed: %w", err)
	}
	if len(raw) > probeBodyLimit {
		return 0, fmt.Errorf("feed exceeds 16 MiB")
	}
	feed, err := parsePublisherFeed(raw)
	if err != nil {
		return 0, fmt.Errorf("parse feed: %w", err)
	}

	added := 0
	var legacyKeys, publisherLinks []string
	now := time.Now()
	if c.now != nil {
		now = c.now()
	}
	cutoff := now.Add(-c.maxAge)
	deferred := false
	for _, item := range feed.Items {
		var published time.Time
		if item.PublishedParsed != nil {
			published = *item.PublishedParsed
		}
		if published.IsZero() || published.Before(cutoff) || !webLink(item.Link) || item.Title == "" {
			continue
		}
		if published.After(now) {
			deferred = true
			continue
		}
		description := item.Description
		content := rssContent{scope: "unknown", status: "not_requested", reason: "publisher_headline"}
		if s.headlineOnly {
			description = ""
			content.reason = "publisher_headline_only"
		} else {
			content = exportedContent(item)
		}
		ok, err := c.insert(ctx, s.id, item.GUID, item.Link, item.Title, description, content.body, published, content)
		if err != nil {
			return added, err
		}
		if ok {
			added++
		} else if key := news.NormalizeURL(item.Link); key != strings.TrimSpace(item.Link) {
			legacyKeys = append(legacyKeys, key)
			publisherLinks = append(publisherLinks, strings.TrimSpace(item.Link))
		}
	}

	// On RSS replay, older rows may still use their dedup key as the public link.
	// Repair only these placeholders, without replacing a fetched body or counting new articles.
	if len(legacyKeys) > 0 {
		_, err := c.db.Exec(ctx, `UPDATE news n SET publisher_url=links.publisher
			FROM unnest($2::text[], $3::text[]) AS links(key, publisher)
			WHERE n.source_id=$1 AND n.url=links.key
			AND n.publisher_url IS NULL`, s.id, legacyKeys, publisherLinks)
		if err != nil {
			return added, fmt.Errorf("restore RSS publisher links: %w", err)
		}
	}

	etag, lastModified := resp.Header.Get("ETag"), resp.Header.Get("Last-Modified")
	if deferred {
		etag, lastModified = "", ""
	}
	_, err = c.db.Exec(ctx, `UPDATE sources SET etag = nullif($2, ''), last_modified = nullif($3, '') WHERE id = $1`,
		s.id, etag, lastModified)
	return added, err
}

// webLink — только http(s): ссылка уходит в интерфейс, javascript: и data: туда попасть не должны.
func webLink(link string) bool {
	u, err := url.Parse(strings.TrimSpace(link))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// gofeed normally copies Atom updated into published when the publication date is missing.
type publicationDateTranslator struct{ gofeed.DefaultAtomTranslator }

func (t publicationDateTranslator) Translate(raw any) (*gofeed.Feed, error) {
	feed, err := t.DefaultAtomTranslator.Translate(raw)
	if err != nil {
		return nil, err
	}
	for i, entry := range raw.(*atom.Feed).Entries {
		feed.Items[i].Published, feed.Items[i].PublishedParsed = entry.Published, entry.PublishedParsed
	}
	return feed, nil
}

func parsePublisherFeed(raw []byte) (*gofeed.Feed, error) {
	parser := gofeed.NewParser()
	parser.AtomTranslator = publicationDateTranslator{}
	return parser.Parse(bytes.NewReader(raw))
}

// itemBody — полный текст, если лента его отдаёт: content:encoded или расширение РБК.
func itemBody(item *gofeed.Item) string {
	if ext, ok := item.Extensions["rbc_news"]; ok {
		if ft := ext["full-text"]; len(ft) > 0 && strings.TrimSpace(ft[0].Value) != "" {
			return ft[0].Value
		}
	}
	return item.Content
}

func (c *Collector) insert(ctx context.Context, sourceID, guid, link, title, summary, body string, published time.Time, content ...rssContent) (bool, error) {
	title = news.StripHTML(title, 500)
	summary, _, _ = rssVisibleText(summary)
	summary = news.StripHTML(summary, summaryLimit)
	metadata := rssContent{scope: "unknown", status: "not_requested"}
	origin := ""
	if len(content) > 0 {
		metadata = content[0]
		origin = metadata.origin
		if origin == "" {
			origin = "rss"
		}
		body = metadata.body
	} else {
		body = news.StripHTML(body, bodyLimit)
	}
	if summary == title {
		summary = ""
	}
	// Preserve previously fetched text on adoption unless the publisher requires headline-only storage.
	const headlineOnly = `EXCLUDED.content_reason='publisher_headline_only'`
	const replaceContent = `(` + headlineOnly + ` OR (news.content_scope<>'full' AND EXCLUDED.content_scope='full'
    AND EXCLUDED.content_status='available' AND NOT EXCLUDED.content_truncated)
   OR (news.source_id<>'web' AND news.content_origin NOT IN ('web','user')
    AND (coalesce(news.body,'')='' OR news.content_scope='unknown'
     OR (news.content_scope<>'full' AND length(EXCLUDED.body)>length(news.body)))))`
	tag, err := c.db.Exec(ctx, `
		INSERT INTO news (source_id,guid,url,title,summary,body,published_at,title_simhash,
   content_scope,content_origin,content_status,content_reason,content_url,content_fetched_at,content_truncated,publisher_url)
  VALUES ($1,nullif($2,''),$3,$4,nullif($5,''),nullif($6,''),$7,$8,$9,$10,$11,$12,$14,now(),$13,$14)
  ON CONFLICT (url) DO UPDATE SET
   source_id=EXCLUDED.source_id,
   publisher_url=coalesce(news.publisher_url,EXCLUDED.publisher_url),
   guid=CASE WHEN news.source_id='web' THEN EXCLUDED.guid ELSE news.guid END,
   title=CASE WHEN news.source_id='web' THEN EXCLUDED.title ELSE news.title END,
   summary=CASE WHEN news.source_id='web' OR `+headlineOnly+` THEN EXCLUDED.summary ELSE news.summary END,
   published_at=CASE WHEN news.source_id='web' THEN EXCLUDED.published_at ELSE news.published_at END,
   title_simhash=CASE WHEN news.source_id='web' THEN EXCLUDED.title_simhash ELSE news.title_simhash END,
   status=CASE WHEN news.source_id='web' THEN 'new' ELSE news.status END,
   attempts=CASE WHEN news.source_id='web' THEN 0 ELSE news.attempts END,
   claimed_at=CASE WHEN news.source_id='web' THEN NULL ELSE news.claimed_at END,
   last_error=CASE WHEN news.source_id='web' THEN NULL ELSE news.last_error END,
   body=CASE WHEN `+replaceContent+` THEN EXCLUDED.body ELSE news.body END,
   content_scope=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_scope ELSE news.content_scope END,
   content_origin=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_origin ELSE news.content_origin END,
   content_status=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_status ELSE news.content_status END,
   content_reason=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_reason ELSE news.content_reason END,
   content_url=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_url ELSE news.content_url END,
   content_fetched_at=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_fetched_at ELSE news.content_fetched_at END,
   content_retry_after=CASE WHEN `+replaceContent+` THEN NULL ELSE news.content_retry_after END,
   content_truncated=CASE WHEN `+replaceContent+` THEN EXCLUDED.content_truncated ELSE news.content_truncated END
  WHERE EXCLUDED.content_origin IN ('rss','html','govuk') AND news.source_id<>'manual' AND news.content_origin<>'user'
   AND (news.source_id='web' OR (news.source_id=EXCLUDED.source_id AND `+replaceContent+`
     AND ((news.body,news.content_scope,news.content_origin,news.content_status,news.content_reason,news.content_truncated)
       IS DISTINCT FROM (EXCLUDED.body,EXCLUDED.content_scope,EXCLUDED.content_origin,EXCLUDED.content_status,EXCLUDED.content_reason,EXCLUDED.content_truncated)
       OR (`+headlineOnly+` AND news.summary IS NOT NULL))))`,
		sourceID, guid, news.NormalizeURL(link), title, summary, body, published, news.SimHash(title),
		metadata.scope, origin, metadata.status, metadata.reason, metadata.truncated, strings.TrimSpace(link))
	if err != nil {
		return false, fmt.Errorf("insert news: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// allowed проверяет robots.txt хоста ленты. Нет robots.txt — разрешено.
func (c *Collector) allowed(ctx context.Context, feedURL string) (bool, error) {
	u, err := url.Parse(feedURL)
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	group, ok := c.robots[u.Host]
	c.mu.Unlock()
	if !ok {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.Scheme+"://"+u.Host+"/robots.txt", nil)
		if err != nil {
			return false, err
		}
		req.Header.Set("User-Agent", c.ua)
		resp, err := c.http.Do(req)
		if err != nil {
			return false, err
		}
		data, err := robotstxt.FromResponse(resp)
		resp.Body.Close()
		if err != nil {
			return false, fmt.Errorf("read robots policy: %w", err)
		}
		group = data.FindGroup(c.ua)
		c.mu.Lock()
		c.robots[u.Host] = group
		c.mu.Unlock()
	}
	path := u.Path
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return group.Test(path), nil
}

// demoItem — синтетическая новость для воспроизводимого демо без интернета.
type demoItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Body     string `json:"body"`
	HoursAgo int    `json:"hours_ago"`
}

// LoadDemo загружает демо-новости. Дата публикации отсчитывается от текущего момента,
// поэтому при первом запуске новости свежие. Повторно не дублируются.
func (c *Collector) LoadDemo(ctx context.Context, path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var items []demoItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	added := 0
	for _, it := range items {
		published := time.Now().Add(-time.Duration(it.HoursAgo) * time.Hour)
		ok, err := c.insert(ctx, "demo", it.ID, "demo://"+it.ID, it.Title, it.Summary, it.Body, published)
		if err != nil {
			return added, err
		}
		if ok {
			added++
		}
	}
	return added, nil
}

// SyncMarket загружает ставку и курсы ЦБ за последние days дней.
func (c *Collector) SyncMarket(ctx context.Context, client *cbr.Client, days int) (int, error) {
	to := time.Now()
	points, err := client.Fetch(ctx, to.AddDate(0, 0, -days), to)
	if err != nil {
		return 0, err
	}
	for _, p := range points {
		_, err := c.db.Exec(ctx, `
			INSERT INTO market_data (indicator, date, value, source) VALUES ($1, $2, $3, 'cbr')
			ON CONFLICT (indicator, date) DO UPDATE SET value = EXCLUDED.value`, p.Indicator, p.Date, p.Value)
		if err != nil {
			return 0, err
		}
	}
	return len(points), nil
}
