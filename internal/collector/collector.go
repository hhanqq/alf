// Package collector собирает новости из RSS-лент и рыночные данные ЦБ.
//
// Правила легального сбора: только RSS, условные запросы (ETag / If-Modified-Since),
// проверка robots.txt, честный User-Agent. Пользователю показываем заголовок, лид и ссылку;
// полный текст из ленты хранится только для анализа.
package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mmcdole/gofeed"
	"github.com/temoto/robotstxt"

	"alf/internal/cbr"
	"alf/internal/news"
)

const (
	summaryLimit = 1000
	bodyLimit    = 20000
)

type Collector struct {
	db     *pgxpool.Pool
	http   *http.Client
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
		http:   &http.Client{Timeout: 30 * time.Second},
		ua:     userAgent,
		maxAge: maxAge,
		log:    log,
	}
}

type source struct {
	id, url            string
	etag, lastModified *string
}

// RunOnce опрашивает все включённые RSS-источники параллельно.
func (c *Collector) RunOnce(ctx context.Context) (int, error) {
	rows, err := c.db.Query(ctx, `SELECT id, url, etag, last_modified FROM sources WHERE enabled AND kind = 'rss'`)
	if err != nil {
		return 0, err
	}
	var sources []source
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.id, &s.url, &s.etag, &s.lastModified); err != nil {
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

	feed, err := gofeed.NewParser().Parse(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("parse feed: %w", err)
	}

	added := 0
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
		} else if item.UpdatedParsed != nil {
			published = *item.UpdatedParsed
		}
		if published.IsZero() || published.Before(cutoff) || !webLink(item.Link) || item.Title == "" {
			continue
		}
		if published.After(now) {
			deferred = true
			continue
		}
		summary, body := item.Description, itemBody(item)
		if c.policies[s.id] == "lead_only" {
			summary = firstParagraph(summary)
			body = ""
		}
		ok, err := c.insert(ctx, s.id, item.GUID, item.Link, item.Title, summary, body, published)
		if err != nil {
			return added, err
		}
		if ok {
			added++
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

// itemBody — полный текст, если лента его отдаёт: content:encoded или расширение РБК.
func itemBody(item *gofeed.Item) string {
	if ext, ok := item.Extensions["rbc_news"]; ok {
		if ft := ext["full-text"]; len(ft) > 0 {
			return ft[0].Value
		}
	}
	return item.Content
}

func (c *Collector) insert(ctx context.Context, sourceID, guid, link, title, summary, body string, published time.Time) (bool, error) {
	title = news.StripHTML(title, 500)
	summary = news.StripHTML(summary, summaryLimit)
	body = news.StripHTML(body, bodyLimit)
	if summary == title {
		summary = ""
	}
	// Публикацию, ранее принятую из веб-поиска (источник web, статус enriched), лента забирает себе: строка
	// становится публикацией RSS и уходит в очередь разметки, чтобы попасть в ленты других компаний.
	// Сюжет и уже открытые по нему строки ленты сохраняются: pipeline не переносит новость с назначенным сюжетом.
	// Загруженный текст страницы остаётся, если лента полного текста не даёт.
	tag, err := c.db.Exec(ctx, `
		INSERT INTO news (source_id, guid, url, title, summary, body, published_at, title_simhash)
		VALUES ($1, nullif($2, ''), $3, $4, nullif($5, ''), nullif($6, ''), $7, $8)
		ON CONFLICT (url) DO UPDATE SET source_id = EXCLUDED.source_id, guid = EXCLUDED.guid, title = EXCLUDED.title,
			summary = EXCLUDED.summary, body = coalesce(EXCLUDED.body, news.body), published_at = EXCLUDED.published_at,
			title_simhash = EXCLUDED.title_simhash, content_scope = NULL, site = NULL,
			status = 'new', attempts = 0, claimed_at = NULL, last_error = NULL
		WHERE news.source_id = 'web'`,
		sourceID, guid, news.NormalizeURL(link), title, summary, body, published, news.SimHash(title))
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
