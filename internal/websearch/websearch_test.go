package websearch

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCheckAddr(t *testing.T) {
	for _, test := range []struct {
		addr string
		ok   bool
	}{
		{"127.0.0.1", false}, {"10.1.2.3", false}, {"172.16.0.1", false}, {"192.168.1.1", false},
		{"169.254.169.254", false}, {"100.100.100.200", false}, {"0.0.0.0", false}, {"224.0.0.1", false},
		{"255.255.255.255", false}, {"192.0.0.192", false}, {"::1", false}, {"::", false}, {"fe80::1", false},
		{"fd00:ec2::254", false}, {"::ffff:127.0.0.1", false}, {"::ffff:10.0.0.1", false}, {"64:ff9b::a00:1", false},
		{"2002:a00:1::", false}, {"93.184.215.14", true}, {"2a00:1450:4010:c05::8b", true},
	} {
		t.Run(test.addr, func(t *testing.T) {
			err := CheckAddr(netip.MustParseAddr(test.addr))
			if (err == nil) != test.ok || (err != nil && !errors.Is(err, ErrBlocked)) {
				t.Fatalf("CheckAddr(%s)=%v, want ok=%v", test.addr, err, test.ok)
			}
		})
	}
}

func TestFetchRejectsInternalAddresses(t *testing.T) {
	f := NewFetcher("test")
	for _, raw := range []string{"http://127.0.0.1/", "http://localhost/", "http://10.0.0.1/", "http://169.254.169.254/latest/meta-data/",
		"http://[::1]/", "https://127.0.0.1:8443/", "ftp://example.com/", "file:///etc/passwd", "http://user:pass@example.com/", "gopher://x"} {
		t.Run(raw, func(t *testing.T) {
			ctx := t.Context()
			if _, err := f.Fetch(ctx, raw); !errors.Is(err, ErrBlocked) {
				t.Fatalf("Fetch(%s)=%v, want ErrBlocked", raw, err)
			}
		})
	}
}

// Сервер httptest слушает 127.0.0.1: в тесте разрешён только его адрес, остальная проверка — как в работе.
func allowed(t *testing.T, srv *httptest.Server) *Fetcher {
	t.Helper()
	u, _ := url.Parse(srv.URL)
	return NewFetcher("alf-test", netip.MustParseAddrPort(u.Host))
}

func TestFetchRedirectToPrivateBlocked(t *testing.T) {
	var hops int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			http.NotFound(w, r)
		case "/metadata":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/private":
			http.Redirect(w, r, "http://10.0.0.1/admin", http.StatusFound)
		case "/scheme":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/loop":
			hops++
			http.Redirect(w, r, fmt.Sprintf("/loop?%d", hops), http.StatusFound)
		}
	}))
	defer srv.Close()
	f := allowed(t, srv)
	for _, path := range []string{"/metadata", "/private", "/scheme"} {
		if _, err := f.Fetch(t.Context(), srv.URL+path); !errors.Is(err, ErrBlocked) {
			t.Fatalf("%s: %v, want ErrBlocked", path, err)
		}
	}
	if _, err := f.Fetch(t.Context(), srv.URL+"/loop"); err == nil || hops > maxRedirects+1 {
		t.Fatalf("redirect loop: hops=%d err=%v", hops, err)
	}
}

func TestFetchPage(t *testing.T) {
	article := strings.Repeat("Банк России сохранил ключевую ставку на прежнем уровне. ", 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /private/\n")
		case "/news":
			w.Header().Set("Content-Type", "text/html; charset=windows-1251")
			// «Ставка» в windows-1251.
			w.Write([]byte("<html><head><title>\xd1\xf2\xe0\xe2\xea\xe0</title></head><body><article>"))
			fmt.Fprint(w, "<p>"+strings.Repeat("Rate decision text. ", 40)+"</p></article></body></html>")
		case "/full":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<html><head><meta property="og:title" content="Решение по ставке"><meta property="article:published_time" content="2026-10-24T13:30:00+03:00"></head>
<body><nav>Меню сайта</nav><article><h1>Решение</h1><p>%s</p></article><footer>Подвал</footer></body></html>`, article)
		case "/paywall":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, `<html><head><script type="application/ld+json">{"isAccessibleForFree": false, "datePublished": "2026-10-23"}</script></head><body><article><p>%s</p></article></body></html>`, article)
		case "/short":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><body><p>Только анонс.</p></body></html>`)
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			fmt.Fprint(w, "%PDF-1.7")
		case "/forbidden":
			http.Error(w, "subscribe", http.StatusPaymentRequired)
		}
	}))
	defer srv.Close()
	f := allowed(t, srv)
	ctx := t.Context()

	page, err := f.Fetch(ctx, srv.URL+"/full")
	if err != nil {
		t.Fatal(err)
	}
	if page.ContentScope != "full" || page.Title != "Решение по ставке" || strings.Contains(page.Text, "Меню") || strings.Contains(page.Text, "Подвал") ||
		!page.PublishedAt.Equal(time.Date(2026, 10, 24, 10, 30, 0, 0, time.UTC)) || page.FetchedAt.IsZero() {
		t.Fatalf("full page %+v", page)
	}
	page, err = f.Fetch(ctx, srv.URL+"/news")
	if err != nil || page.Title != "Ставка" || page.ContentScope != "full" {
		t.Fatalf("windows-1251 page %+v %v", page, err)
	}
	page, err = f.Fetch(ctx, srv.URL+"/paywall")
	if err != nil || page.ContentScope != "snippet" || page.PublishedAt.IsZero() {
		t.Fatalf("paywall %+v %v", page, err)
	}
	for _, path := range []string{"/short", "/pdf"} {
		if page, err = f.Fetch(ctx, srv.URL+path); err != nil || page.ContentScope != "snippet" {
			t.Fatalf("%s %+v %v", path, page, err)
		}
	}
	if _, err = f.Fetch(ctx, srv.URL+"/forbidden"); !errors.Is(err, ErrRestricted) {
		t.Fatalf("402: %v", err)
	}
	if _, err = f.Fetch(ctx, srv.URL+"/private/doc"); !errors.Is(err, ErrRestricted) {
		t.Fatalf("robots.txt: %v", err)
	}
}

func TestExtract(t *testing.T) {
	doc, err := Extract(strings.NewReader(`<!doctype html><html><head><title>Заголовок &mdash; Сайт</title>
<style>.a{color:red}</style><script>var secret = "не текст";</script></head>
<body><header>Шапка</header><div>Первый&nbsp;абзац
   с переносом.</div><p>Второй <b>абзац</b>.</p><ul><li>Пункт</li></ul>
<time itemprop="datePublished" datetime="2026-10-20">20 октября</time><aside>Реклама</aside><noscript>Включите JS</noscript></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	want := "Первый абзац с переносом.\nВторой абзац.\nПункт\n20 октября"
	if doc.Text != want || doc.Title != "Заголовок — Сайт" || !doc.PublishedAt.Equal(time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("doc=%+v\ntext=%q", doc, doc.Text)
	}
}

// Публичный адрес на нестандартном порту отклоняется при подключении (Dialer.Control) до соединения:
// проверка не зависит от доступности сети.
func TestFetchBlocksNonStandardPort(t *testing.T) {
	f := NewFetcher("test")
	for _, raw := range []string{"http://93.184.215.14:8080/", "https://93.184.215.14:8443/news"} {
		if _, err := f.Fetch(t.Context(), raw); !errors.Is(err, ErrBlocked) {
			t.Errorf("Fetch(%s)=%v, want ErrBlocked", raw, err)
		}
	}
}

// Ответ сайта 429 — лимит, 5xx — источник недоступен: агент отличает их друг от друга и от закрытой страницы.
func TestFetchStatusErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			http.NotFound(w, r)
		case "/limited":
			http.Error(w, "slow down", http.StatusTooManyRequests)
		case "/down":
			http.Error(w, "maintenance", http.StatusServiceUnavailable)
		case "/broken":
			http.Error(w, "oops", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := allowed(t, srv)
	for path, want := range map[string]error{"/limited": ErrLimited, "/down": ErrUnavailable, "/broken": ErrUnavailable, "/missing": ErrUnavailable} {
		_, err := f.Fetch(t.Context(), srv.URL+path)
		if !errors.Is(err, want) || errors.Is(err, ErrRestricted) {
			t.Errorf("%s: %v, want %v", path, err, want)
		}
	}
}
