package websearch

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// SearXNG — собственный экземпляр SearXNG (JSON API /search). Ключ не нужен; адрес задаёт WEB_SEARCH_URL.
type SearXNG struct {
	base   string
	client *http.Client
}

func NewSearXNG(baseURL string) (*SearXNG, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("WEB_SEARCH_URL: нужен адрес http(s)://host[:port]")
	}
	return &SearXNG{base: strings.TrimSuffix(u.String(), "/"), client: &http.Client{Timeout: 20 * time.Second}}, nil
}

type searxngResponse struct {
	Results []struct {
		URL           string  `json:"url"`
		Title         string  `json:"title"`
		Content       string  `json:"content"`
		PublishedDate *string `json:"publishedDate"`
	} `json:"results"`
	// Пары [движок, причина]: "timeout", "Suspended: too many requests", "CAPTCHA" ...
	Unresponsive [][]string `json:"unresponsive_engines"`
}

func (c *SearXNG) Search(ctx context.Context, q Query) ([]Result, error) {
	timeRange, err := ParsePeriod(q.Period)
	if err != nil {
		return nil, err
	}
	params := url.Values{"q": {WithExclusions(q.Text, q.Exclude)}, "format": {"json"}, "language": {cmp.Or(q.Language, "ru")}, "categories": {"general"}}
	if timeRange != "" {
		params.Set("time_range", timeRange)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/search?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: searxng %d", ErrLimited, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		// 403 — в settings.yml не включён формат json.
		return nil, fmt.Errorf("%w: searxng %d", ErrUnavailable, resp.StatusCode)
	}
	var body searxngResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: searxng: %v", ErrUnavailable, err)
	}
	limit := min(cmp.Or(q.Limit, 10), 20)
	out := make([]Result, 0, limit)
	seen := map[string]bool{}
	for _, r := range body.Results {
		if len(out) >= limit {
			break
		}
		u, err := url.Parse(r.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || seen[r.URL] || Excluded(r.URL, q.Exclude) {
			continue
		}
		seen[r.URL] = true
		res := Result{URL: r.URL, Title: clip(strings.TrimSpace(r.Title), 300), Snippet: clip(strings.TrimSpace(r.Content), 1000),
			Source: SourceName(u)}
		if r.PublishedDate != nil {
			res.PublishedAt = parseDate(*r.PublishedDate)
		}
		out = append(out, res)
	}
	// Пустая выдача из-за отказа движков — ошибка провайдера, а не «ничего не найдено».
	if len(out) == 0 && len(body.Unresponsive) > 0 {
		reasons := make([]string, 0, len(body.Unresponsive))
		limited := false
		for _, e := range body.Unresponsive {
			reasons = append(reasons, strings.Join(e, ": "))
			if len(e) > 1 {
				reason := strings.ToLower(e[1])
				limited = limited || strings.Contains(reason, "too many") || strings.Contains(reason, "captcha") || strings.Contains(reason, "suspended")
			}
		}
		if limited {
			return nil, fmt.Errorf("%w: %s", ErrLimited, strings.Join(reasons, "; "))
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, strings.Join(reasons, "; "))
	}
	return out, nil
}

// clip обрезает строку до limit рун.
func clip(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:limit])) + "…"
}

// SourceName — подпись источника по ссылке: хост в нижнем регистре без «www.».
func SourceName(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }
