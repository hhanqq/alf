package collector

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func probeRSS(dates ...string) string {
	var items strings.Builder
	for i, date := range dates {
		fmt.Fprintf(&items, "<item><title>News %d</title><link>https://example.test/news/%d</link>%s</item>", i, i, date)
	}
	return `<?xml version="1.0"?><rss version="2.0"><channel><title>Fixture</title><link>https://example.test</link><description>Fixture</description>` + items.String() + `</channel></rss>`
}

func probeDate(t time.Time) string { return "<pubDate>" + t.Format(time.RFC1123Z) + "</pubDate>" }

func TestProbeCountsRealPublicationDates(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	body := probeRSS(probeDate(now.Add(-time.Hour)), probeDate(now.Add(-3*24*time.Hour)),
		probeDate(now.Add(-10*24*time.Hour)), probeDate(now.Add(time.Hour)), "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "fixture-rss-reader" {
			t.Errorf("wrong user agent: %q", r.UserAgent())
		}
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r) // a genuinely absent robots file does not block a public feed
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	results := ProbeSources(t.Context(), []SourceSpec{{ID: "fixture", URL: server.URL + "/feed", Enabled: true}}, "fixture-rss-reader")
	if len(results) != 1 {
		t.Fatalf("results: %+v", results)
	}
	r := results[0]
	if r.ID != "fixture" || r.URL != server.URL+"/feed" || r.Status != "ok" || r.Error != "" || r.HTTPStatus != 200 || !r.FeedValid ||
		r.TotalItems != 5 || r.DatedLast24H != 1 || r.DatedLast7D != 2 || r.Future != 1 || r.Undated != 1 ||
		r.LatestNonfuturePublication == nil || !r.LatestNonfuturePublication.Equal(now.Add(-time.Hour)) {
		t.Fatalf("RSS probe: %+v", r)
	}
}

func TestProbeAtomUsesOriginalPublicationDate(t *testing.T) {
	now := time.Now().UTC()
	updated := now.Add(-time.Hour).Format(time.RFC3339)
	published := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `<feed xmlns="http://www.w3.org/2005/Atom"><title>News</title>
		<entry><title>Archived</title><published>%s</published><updated>%s</updated></entry>
		<entry><title>Undated</title><updated>%s</updated></entry>
		<entry><title>New</title><published>%s</published><updated>%s</updated></entry></feed>`,
			published, updated, updated, updated, updated)
	}))
	defer server.Close()
	spec := SourceSpec{ID: "fixture", URL: server.URL + "/feed", Enabled: true}
	result := ProbeSources(t.Context(), []SourceSpec{spec}, "test-reader")[0]
	if result.Status != "ok" || result.TotalItems != 3 || result.DatedLast7D != 1 || result.Undated != 1 {
		t.Fatalf("unexpected Atom publication counts: %+v", result)
	}
}

func TestProbeHonorsRobotsAndReportsHTTPOrParserErrors(t *testing.T) {
	for _, tc := range []struct {
		name, robots, body, wantStatus string
		feedStatus, wantHTTP           int
		wantRequests                   int32
	}{
		{"disallowed", "User-agent: *\nDisallow: /feed\n", probeRSS(), "robots_disallowed", 200, 0, 0},
		{"feed404", "User-agent: *\nAllow: /\n", "not found", "http_error", 404, 404, 1},
		{"invalidXML", "User-agent: *\nAllow: /\n", "<html><body>challenge</body></html>", "invalid_feed", 200, 200, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var feedRequests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					fmt.Fprint(w, tc.robots)
					return
				}
				feedRequests.Add(1)
				w.WriteHeader(tc.feedStatus)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			r := ProbeSources(t.Context(), []SourceSpec{{ID: "fixture", URL: server.URL + "/feed", Enabled: true}}, "fixture-rss-reader")[0]
			if r.Status != tc.wantStatus || r.Error == "" || r.HTTPStatus != tc.wantHTTP || r.FeedValid || feedRequests.Load() != tc.wantRequests {
				t.Fatalf("probe=%+v requests=%d", r, feedRequests.Load())
			}
		})
	}
}

func TestProbeDoesNotBypassRobotsTimeout(t *testing.T) {
	var feedRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			<-r.Context().Done()
			return
		}
		feedRequests.Add(1)
		fmt.Fprint(w, probeRSS())
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	r := ProbeSources(ctx, []SourceSpec{{ID: "fixture", URL: server.URL + "/feed", Enabled: true}}, "fixture-rss-reader")[0]
	if r.Status != "robots_error" || r.Error == "" || feedRequests.Load() != 0 {
		t.Fatalf("timeout bypassed: %+v requests=%d", r, feedRequests.Load())
	}
}

func TestProbeDoesNotBypassTruncatedRobotsBody(t *testing.T) {
	var feedRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, "User-agent: *\n") // incomplete network response, not a missing robots file
			return
		}
		feedRequests.Add(1)
		fmt.Fprint(w, probeRSS())
	}))
	defer server.Close()
	var sources []SourceSpec
	for i := 0; i < 7; i++ {
		sources = append(sources, SourceSpec{ID: fmt.Sprint(i), URL: fmt.Sprintf("%s/feed/%d", server.URL, i), Enabled: true})
	}
	for _, r := range ProbeSources(t.Context(), sources, "fixture-rss-reader") {
		if r.Status != "robots_error" || r.Error == "" || feedRequests.Load() != 0 {
			t.Fatalf("truncated robots response bypassed: %+v requests=%d", r, feedRequests.Load())
		}
	}
}

func TestProbeSkipsDisabledAndBoundsConcurrency(t *testing.T) {
	var active, maximum, requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		requests.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for prev := maximum.Load(); n > prev; prev = maximum.Load() {
			if maximum.CompareAndSwap(prev, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		fmt.Fprint(w, probeRSS())
	}))
	defer server.Close()
	var sources []SourceSpec
	for i := 0; i < 12; i++ {
		sources = append(sources, SourceSpec{ID: fmt.Sprint(i), URL: fmt.Sprintf("%s/feed/%d", server.URL, i), Enabled: true})
	}
	sources = append(sources, SourceSpec{ID: "disabled", URL: server.URL + "/disabled", Enabled: false})
	results := ProbeSources(t.Context(), sources, "fixture-rss-reader")
	if len(results) != 12 || requests.Load() != 12 || maximum.Load() > 6 {
		t.Fatalf("results=%d requests=%d concurrency=%d", len(results), requests.Load(), maximum.Load())
	}
	for i, r := range results {
		if r.Status != "ok" || !r.FeedValid || r.ID != fmt.Sprint(i) {
			t.Fatalf("result order or validity changed: %+v", r)
		}
	}
}

func TestProbeRejectsOversizedFeed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
			return
		}
		fmt.Fprint(w, strings.Repeat("x", 16*1024*1024+1))
	}))
	defer server.Close()
	r := ProbeSources(t.Context(), []SourceSpec{{ID: "fixture", URL: server.URL + "/feed", Enabled: true}}, "fixture-rss-reader")[0]
	if r.Status != "body_too_large" || r.Error == "" || r.FeedValid {
		t.Fatalf("oversized body accepted: %+v", r)
	}
}
