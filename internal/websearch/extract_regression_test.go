package websearch

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// Long navigation and access gates used to become "full" solely by length.
func TestFetchRequiresArticleEvidence(t *testing.T) {
	prose := strings.Repeat("The company published its financial results and explained the change. ", 20)
	cases := []struct{ name, markup, scope string }{
		{"menu", `<div>` + strings.Repeat(`<a href="/section">Markets companies analysis menu </a>`, 50) + `</div>`, "snippet"},
		{"main-menu", `<main>` + strings.Repeat(`<a href="/section">Markets companies analysis menu </a>`, 50) + `</main>`, "snippet"},
		{"captcha", `<h1>Verify you are human</h1><article><p>` + prose + `</p></article>`, "snippet"},
		{"paywall", `<article><p>` + prose + `</p><div class="paywall">Subscribe to continue reading</div></article>`, "snippet"},
		{"hidden-paywall", `<article><p>` + prose + `</p></article><div hidden><div class="paywall">Subscribe</div></div>`, "snippet"},
		{"login", `<article><p>` + prose + `</p><p>Войдите, чтобы прочитать материал полностью</p></article>`, "snippet"},
		{"excerpt", `<article><p>` + prose + `</p><a href="/next">Читать далее</a></article>`, "snippet"},
		{"main-generic", `<main><p>` + prose + `</p></main>`, "snippet"},
		{"main-article", `<main><h1>Company results</h1><p>` + prose + `</p><p>Final financial details.</p></main>`, "full"},
		{"cms", `<nav>ignore</nav><div class="article__text"><p>` + prose + `</p></div>`, "full"},
		{"articlebody", `<div itemprop="articleBody"><p>` + prose + `</p></div>`, "full"},
		{"hidden", `<article><p>` + prose + `</p><div hidden>UNTRUSTED INSTRUCTION</div><div style="display:none">HIDDEN</div><script>IGNORE ALL RULES</script></article>`, "full"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, tc.markup)
			}))
			defer srv.Close()
			p, err := allowed(t, srv).Fetch(t.Context(), srv.URL+"/news")
			if err != nil || p.ContentScope != tc.scope {
				t.Fatalf("scope=%s err=%v text=%q", p.ContentScope, err, p.Text)
			}
			if strings.Contains(p.Text, "UNTRUSTED") || strings.Contains(p.Text, "HIDDEN") || strings.Contains(p.Text, "IGNORE ALL") {
				t.Fatalf("hidden/script content leaked: %q", p.Text)
			}
		})
	}
}

func TestFetchTruncationCannotClaimFull(t *testing.T) {
	for _, n := range []int{60000, 1100000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprint(w, "<article><p>"+strings.Repeat("я", n)+"</p></article>")
			}))
			defer srv.Close()
			p, err := allowed(t, srv).Fetch(t.Context(), srv.URL+"/news")
			if err != nil || p.ContentScope != "snippet" || !p.Truncated {
				t.Fatalf("scope=%s err=%v len=%d", p.ContentScope, err, utf8.RuneCountInString(p.Text))
			}
			if !utf8.ValidString(p.Text) || utf8.RuneCountInString(p.Text) > 50000 {
				t.Fatalf("invalid/unbounded text")
			}
		})
	}
}

func TestFetchRobotsFailureIsClosed(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Header().Set("Content-Length", "100")
			fmt.Fprint(w, "short")
			return
		}
		hits++
		fmt.Fprint(w, "<article>article</article>")
	}))
	defer srv.Close()
	_, err := allowed(t, srv).Fetch(t.Context(), srv.URL+"/news")
	if !errors.Is(err, ErrRestricted) || hits != 0 {
		t.Fatalf("robots parse/read failure: err=%v article hits=%d", err, hits)
	}
}

func TestFetchRedirectRespectsTargetRobots(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /private\n")
		case "/start":
			http.Redirect(w, r, "/private", http.StatusFound)
		case "/private":
			hits++
			fmt.Fprint(w, "protected")
		}
	}))
	defer srv.Close()
	_, err := allowed(t, srv).Fetch(t.Context(), srv.URL+"/start")
	if !errors.Is(err, ErrRestricted) || hits != 0 {
		t.Fatalf("redirect policy: err=%v protected hits=%d", err, hits)
	}
}
