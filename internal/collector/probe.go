package collector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	"github.com/temoto/robotstxt"
)

// ProbeUserAgent matches the production collector. No browser impersonation or protection bypasses.
const ProbeUserAgent = "alf-news-analytics/0.1 (hackathon prototype; RSS reader)"

const probeBodyLimit = 16 * 1024 * 1024

// SourceProbe reports one enabled publisher source. Date counts describe the actual feed response,
// not an inferred archive or new database rows. An empty valid feed is distinguishable from failure.
type SourceProbe struct {
	ID                         string     `json:"id"`
	URL                        string     `json:"url"`
	FinalURL                   string     `json:"final_url,omitempty"`
	CheckedAt                  time.Time  `json:"checked_at"`
	Status                     string     `json:"status"`
	Error                      string     `json:"error,omitempty"`
	HTTPStatus                 int        `json:"http_status"`
	FeedValid                  bool       `json:"feed_valid"`
	FeedType                   string     `json:"feed_type,omitempty"`
	TotalItems                 int        `json:"total_items"`
	DatedLast24H               int        `json:"dated_last24h"`
	DatedLast7D                int        `json:"dated_last7d"`
	Future                     int        `json:"future"`
	Undated                    int        `json:"undated"`
	LatestNonfuturePublication *time.Time `json:"latest_nonfuture_publication"`
}

// ProbeSources checks enabled publisher entries in manifest order using the same robots policy and
// gofeed parser as collection. It never opens a database, activates a source or calls ML.
// HTTP timeout is 30 seconds, feed bodies are limited to 16 MiB, and at most six checks run together.
func ProbeSources(ctx context.Context, entries []SourceSpec, userAgent string) []SourceProbe {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = ProbeUserAgent
	}
	c := New(nil, userAgent, 7*24*time.Hour, slog.New(slog.DiscardHandler))
	c.http.Transport = probeRobotsTransport{base: http.DefaultTransport}
	defer c.http.CloseIdleConnections()
	var enabled []SourceSpec
	for _, entry := range entries {
		if entry.Enabled && (entry.Kind == "" || entry.Kind == "rss" || entry.Kind == "html" || entry.Kind == "govuk") {
			enabled = append(enabled, entry)
		}
	}
	results := make([]SourceProbe, len(enabled))
	var wg sync.WaitGroup
	workers := min(6, len(enabled))
	for worker := 0; worker < workers; worker++ {
		wg.Go(func() {
			for i := worker; i < len(enabled); i += workers {
				// Keep robots policy per check: a failed response must not populate an allow-all cache
				// for another feed on the same host. The bounded HTTP connection pool is shared.
				reader := New(nil, userAgent, 7*24*time.Hour, slog.New(slog.DiscardHandler))
				reader.http = c.http
				reader.robots = map[string]*robotstxt.Group{}
				results[i] = reader.probe(ctx, enabled[i])
			}
		})
	}
	wg.Wait()
	return results
}

func (c *Collector) probe(ctx context.Context, entry SourceSpec) SourceProbe {
	r := SourceProbe{ID: entry.ID, URL: entry.URL, CheckedAt: time.Now().UTC()}
	fail := func(status string, err error) SourceProbe {
		r.Status, r.Error = status, err.Error()
		return r
	}
	if entry.Kind == "govuk" || entry.Kind == "html" {
		entries, err := c.publisherEntries(ctx, source{id: entry.ID, url: entry.URL, kind: entry.Kind, card: entry.Card})
		if err != nil {
			return fail("publisher_error", err)
		}
		r.Status, r.FeedType, r.FeedValid, r.HTTPStatus, r.TotalItems = "ok", entry.Kind, true, http.StatusOK, len(entries)
		for _, e := range entries {
			r.countDate(e.date, r.CheckedAt)
		}
		return r
	}
	if !webLink(entry.URL) {
		return fail("invalid_url", fmt.Errorf("RSS URL must be http(s)"))
	}
	// allowed treats malformed robots syntax as absent policy. A failed or truncated network read
	// must still be reported as failure, rather than silently permitting the RSS request.
	readState := &probeReadState{}
	ctx = context.WithValue(ctx, probeReadKey{}, readState)
	allowed, err := c.allowed(ctx, entry.URL)
	if err != nil {
		return fail("robots_error", fmt.Errorf("robots.txt: %w", err))
	}
	if readState.err != nil {
		return fail("robots_error", fmt.Errorf("robots.txt: %w", readState.err))
	}
	if !allowed {
		return fail("robots_disallowed", fmt.Errorf("disallowed by robots.txt"))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.URL, nil)
	if err != nil {
		return fail("http_error", err)
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		return fail("http_error", err)
	}
	defer resp.Body.Close()
	r.HTTPStatus = resp.StatusCode
	r.FinalURL = resp.Request.URL.String()
	if resp.StatusCode != http.StatusOK {
		return fail("http_error", fmt.Errorf("status %d", resp.StatusCode))
	}
	if resp.ContentLength > probeBodyLimit {
		return fail("body_too_large", fmt.Errorf("feed exceeds %d bytes", probeBodyLimit))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, probeBodyLimit+1))
	if err != nil {
		return fail("read_error", err)
	}
	if len(body) > probeBodyLimit {
		return fail("body_too_large", fmt.Errorf("feed exceeds %d bytes", probeBodyLimit))
	}
	feed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return fail("invalid_feed", fmt.Errorf("parse feed: %w", err))
	}
	r.Status, r.FeedValid, r.FeedType, r.TotalItems = "ok", true, feed.FeedType, len(feed.Items)
	now := time.Now().UTC()
	for _, item := range feed.Items {
		var published time.Time
		if item.PublishedParsed != nil {
			published = *item.PublishedParsed
		} else if item.UpdatedParsed != nil {
			published = *item.UpdatedParsed
		}
		r.countDate(published, now)
	}
	return r
}

func (r *SourceProbe) countDate(published, now time.Time) {
	switch {
	case published.IsZero():
		r.Undated++
	case published.After(now):
		r.Future++
	default:
		published = published.UTC()
		if r.LatestNonfuturePublication == nil || published.After(*r.LatestNonfuturePublication) {
			r.LatestNonfuturePublication = &published
		}
		if !published.Before(now.Add(-24 * time.Hour)) {
			r.DatedLast24H++
		}
		if !published.Before(now.Add(-7 * 24 * time.Hour)) {
			r.DatedLast7D++
		}
	}
}

type probeReadKey struct{}
type probeReadState struct{ err error }

type probeRobotsTransport struct{ base http.RoundTripper }

func (t probeRobotsTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func (t probeRobotsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err == nil && req.URL.Path == "/robots.txt" {
		if state, ok := req.Context().Value(probeReadKey{}).(*probeReadState); ok {
			resp.Body = &probeRobotsBody{ReadCloser: resp.Body, remaining: probeBodyLimit + 1, state: state}
		}
	}
	return resp, err
}

type probeRobotsBody struct {
	io.ReadCloser
	remaining int
	state     *probeReadState
}

func (b *probeRobotsBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		return 0, b.state.err
	}
	if len(p) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= n
	if b.remaining == 0 {
		err = fmt.Errorf("robots.txt exceeds %d bytes", probeBodyLimit)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		b.state.err = err
	}
	return n, err
}
