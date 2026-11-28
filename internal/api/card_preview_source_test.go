package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"alf/internal/mlapi"
	"alf/internal/websearch"
)

func TestHasCardPreviewSourceText(t *testing.T) {
	for _, tc := range []struct {
		name, summary, body string
		want                bool
	}{
		{"empty", "", "", false},
		{"title repeated", "Заголовок новости", "", false},
		{"title whitespace and case", "  заголовок\nновости  ", "ЗАГОЛОВОК НОВОСТИ", false},
		{"RSS description", "Источник сообщил подробности события.", "", true},
		{"cached article", "", "Текст статьи с условиями и подробностями.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasCardPreviewSourceText(mlapi.ToolNews{Title: "Заголовок новости", Summary: tc.summary, Body: tc.body}); got != tc.want {
				t.Fatalf("has source=%v want=%v", got, tc.want)
			}
		})
	}
}

func TestCardPreviewHydratesMissingRSSAndCachesArticle(t *testing.T) {
	f := newFixture(t)
	t.Cleanup(func() { f.srv.Close(context.Background()) })
	var beforeRuns int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&beforeRuns); err != nil {
		t.Fatal(err)
	}
	p := addResearchPublication(t, f, "rbc", "Заголовок без описания")
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary=title,body='',publisher_url=$2,
 content_scope='unknown',content_origin='rss',content_status='unavailable',content_reason='rss_no_text' WHERE id=$1`, p.news, web.URL+"/publisher-redirect"); err != nil {
		t.Fatal(err)
	}
	u := User{CompanyID: "C1", Role: "cfo"}
	before, err := f.srv.toolNews(t.Context(), p.news, actorForUser(u))
	if err != nil {
		t.Fatal(err)
	}
	n, err := f.srv.hydrateCardPreviewSource(t.Context(), u, before)
	if err != nil {
		t.Fatal(err)
	}
	if n.URL != web.URL+"/publisher-redirect" || n.ContentURL != web.URL+"/article" {
		t.Fatalf("publisher URL %q, fetched URL %q", n.URL, n.ContentURL)
	}
	if !hasCardPreviewSourceText(n) || n.ContentScope != "full" || n.ContentOrigin != "web" || n.ContentHash == before.ContentHash || n.Enrichment != nil {
		t.Fatalf("source not hydrated: %+v", n)
	}
	// A cached full article must work even when the original server is now gone.
	web.Close()
	cached, err := f.srv.hydrateCardPreviewSource(t.Context(), u, n)
	if err != nil || cached.Body != n.Body || cached.ContentHash != n.ContentHash {
		t.Fatalf("cache changed: %+v err=%v", cached, err)
	}
	var runs int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM agent_runs`).Scan(&runs); err != nil || runs != beforeRuns {
		t.Fatalf("source retrieval started ML: runs=%d err=%v", runs, err)
	}
}

func TestCardPreviewKeepsRSSAndHonorsUnavailableCooldown(t *testing.T) {
	f := newFixture(t)
	t.Cleanup(func() { f.srv.Close(context.Background()) })
	p := addResearchPublication(t, f, "rbc", "Только заголовок")
	var requests atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		http.Error(w, "publisher unavailable", http.StatusServiceUnavailable)
	}))
	defer web.Close()
	parsed, _ := url.Parse(web.URL)
	f.srv.cfg.ContentFetch = websearch.NewFetcher("alf-test", netip.MustParseAddrPort(parsed.Host))
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary='RSS содержит полезное описание.',body='',url=$2,content_scope='unknown',content_origin='rss' WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	u := User{CompanyID: "C1", Role: "cfo"}
	n, err := f.srv.toolNews(t.Context(), p.news, actorForUser(u))
	if err != nil {
		t.Fatal(err)
	}
	n, err = f.srv.hydrateCardPreviewSource(t.Context(), u, n)
	if err != nil || requests.Load() != 0 || !strings.HasPrefix(n.Summary, "RSS") {
		t.Fatalf("RSS fetched/replaced: %+v requests=%d err=%v", n, requests.Load(), err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary='',content_status='unavailable',content_reason='rss_no_text' WHERE id=$1`, p.news); err != nil {
		t.Fatal(err)
	}
	n, err = f.srv.toolNews(t.Context(), p.news, actorForUser(u))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		n, err = f.srv.hydrateCardPreviewSource(t.Context(), u, n)
		if err != nil || hasCardPreviewSourceText(n) || n.Body != "" || n.Title != "Только заголовок" {
			t.Fatalf("invented/missing source: %+v err=%v", n, err)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("cooldown ignored: article requests=%d", requests.Load())
	}
}

func TestCardPreviewSourceLeavesManualEventAlone(t *testing.T) {
	// No DB/fetcher is configured: manual provenance must exit before either is used.
	s := &Server{}
	for _, n := range []mlapi.ToolNews{
		{ID: 1, Title: "Ручное событие", NewsContent: mlapi.NewsContent{ContentOrigin: "user"}},
		{ID: 2, Title: "Ручное событие", NewsContent: mlapi.NewsContent{ContentReason: "user_unverified"}},
	} {
		got, err := s.hydrateCardPreviewSource(t.Context(), User{}, n)
		if err != nil || got.Body != "" || got.ID != n.ID || got.ContentOrigin != n.ContentOrigin {
			t.Fatalf("manual changed: %+v err=%v", got, err)
		}
	}
}

func TestHeadlineOnlyPublisherDoesNotHydratePreviouslyCollectedURL(t *testing.T) {
	f := newFixture(t)
	t.Cleanup(func() { f.srv.Close(context.Background()) })
	p := addResearchPublication(t, f, "rbc", "Только заголовок публикации")
	web, fetch := pageServer(t)
	f.srv.cfg.ContentFetch = fetch
	if _, err := f.pool.Exec(t.Context(), `UPDATE sources SET headline_only=true WHERE id='rbc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `UPDATE news SET summary='',body='',url=$2,content_scope='unknown',content_reason='rss_no_text' WHERE id=$1`, p.news, web.URL+"/article"); err != nil {
		t.Fatal(err)
	}
	n, err := f.srv.fulltextNews(t.Context(), p.news, actorForUser(User{CompanyID: "C1", Role: "cfo"}))
	if err != nil || n.Body != "" || n.ContentScope != "unknown" {
		t.Fatalf("headline policy lost: %+v, %v", n, err)
	}
}
