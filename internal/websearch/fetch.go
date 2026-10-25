package websearch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/temoto/robotstxt"
	"golang.org/x/net/html/charset"
)

const (
	maxRedirects = 5
	maxBody      = 2 << 20
	maxText      = 50000 // рун текста страницы
	minFullText  = 500   // короче — скорее анонс или закрытая страница
)

// Page — загруженная страница. Text — фактически доступный текст; ContentScope: full или snippet.
type Page struct {
	URL          string    `json:"url"` // итоговый адрес после редиректов
	Title        string    `json:"title"`
	Text         string    `json:"text"`
	PublishedAt  time.Time `json:"published_at,omitzero"`
	FetchedAt    time.Time `json:"fetched_at"`
	ContentScope string    `json:"content_scope"`
}

// Fetcher загружает публичные страницы: только http(s), порты 80 и 443, публичные адреса.
// Адрес проверяется при подключении (net.Dialer.Control), поэтому редиректы и DNS rebinding тоже закрыты.
type Fetcher struct {
	client *http.Client
	ua     string

	mu     sync.Mutex
	robots map[string]robotsEntry
}

type robotsEntry struct {
	group   *robotstxt.Group
	checked time.Time
}

// NewFetcher — загрузчик страниц. allow — точные адреса, которые пропускаются без проверки (только для тестов).
func NewFetcher(userAgent string, allow ...netip.AddrPort) *Fetcher {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("%w: %s", ErrBlocked, address)
		}
		if slices.Contains(allow, ap) {
			return nil
		}
		if ap.Port() != 80 && ap.Port() != 443 {
			return fmt.Errorf("%w: порт %d", ErrBlocked, ap.Port())
		}
		return CheckAddr(ap.Addr())
	}}
	transport := &http.Transport{
		Proxy:                 nil, // через прокси проверка адреса при подключении не работала бы
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          20,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &Fetcher{
		ua:     userAgent,
		robots: map[string]robotsEntry{},
		client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: больше %d редиректов", ErrUnavailable, maxRedirects)
			}
			return CheckURL(req.URL)
		}},
	}
}

// blockedPrefixes — диапазоны вне IsPrivate/IsLoopback/IsLinkLocal: CGNAT, служебные, документационные,
// NAT64 и туннели, через которые IPv6-адрес указывает на внутренний IPv4.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT, в том числе metadata Alibaba 100.100.100.200
	netip.MustParsePrefix("192.0.0.0/24"),  // в том числе metadata Oracle 192.0.0.192
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), // в том числе 255.255.255.255
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"), // Teredo
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), // 6to4
	netip.MustParsePrefix("fec0::/10"),
}

// CheckAddr пропускает только публичные unicast-адреса. Metadata облаков (169.254.169.254, fd00:ec2::254)
// попадают в link-local и частные диапазоны.
func CheckAddr(a netip.Addr) error {
	a = a.Unmap().WithZone("")
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return fmt.Errorf("%w: %s", ErrBlocked, a)
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return fmt.Errorf("%w: %s", ErrBlocked, a)
		}
	}
	return nil
}

// CheckURL — предварительная проверка ссылки: http(s), есть хост, нет логина в адресе.
// Окончательная проверка адреса — при подключении.
func CheckURL(u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("%w: нужна ссылка http(s) без логина", ErrBlocked)
	}
	return nil
}

// Fetch загружает страницу и извлекает читаемый текст. robots.txt соблюдается; закрытые страницы не обходятся.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Page, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return Page{}, fmt.Errorf("%w: неверная ссылка", ErrBlocked)
	}
	if err := CheckURL(u); err != nil {
		return Page{}, err
	}
	if !f.allowed(ctx, u) {
		return Page{}, fmt.Errorf("%w: запрещено robots.txt", ErrRestricted)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", f.ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "ru,en;q=0.7")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlocked) {
			return Page{}, fmt.Errorf("%w: %s", ErrBlocked, u.Host)
		}
		return Page{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusUnavailableForLegalReasons:
		return Page{}, fmt.Errorf("%w: %d", ErrRestricted, resp.StatusCode)
	case http.StatusTooManyRequests:
		return Page{}, fmt.Errorf("%w: %d", ErrLimited, resp.StatusCode)
	default:
		return Page{}, fmt.Errorf("%w: %d", ErrUnavailable, resp.StatusCode)
	}
	page := Page{URL: resp.Request.URL.String(), FetchedAt: time.Now().UTC(), ContentScope: "snippet"}
	contentType := resp.Header.Get("Content-Type")
	media, _, _ := mime.ParseMediaType(contentType)
	if media != "text/html" && media != "application/xhtml+xml" {
		// PDF, изображения и прочее не разбираем: доступна только ссылка и поисковый фрагмент.
		return page, nil
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, maxBody), contentType)
	if err != nil {
		return Page{}, fmt.Errorf("%w: кодировка: %v", ErrUnavailable, err)
	}
	doc, err := Extract(body)
	if err != nil {
		return Page{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	page.Title, page.Text, page.PublishedAt = doc.Title, clip(doc.Text, maxText), doc.PublishedAt
	if !doc.Restricted && utf8.RuneCountInString(doc.Text) >= minFullText {
		page.ContentScope = "full"
	}
	return page, nil
}

// allowed проверяет robots.txt хоста (кэш на час). Нет robots.txt или он недоступен — разрешено,
// ответ 5xx библиотека трактует как запрет.
func (f *Fetcher) allowed(ctx context.Context, u *url.URL) bool {
	key := u.Scheme + "://" + u.Host
	f.mu.Lock()
	entry, ok := f.robots[key]
	f.mu.Unlock()
	if !ok || time.Since(entry.checked) > time.Hour {
		entry = robotsEntry{group: (&robotstxt.RobotsData{}).FindGroup(f.ua), checked: time.Now()}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, key+"/robots.txt", nil)
		if err != nil {
			return false
		}
		req.Header.Set("User-Agent", f.ua)
		if resp, err := f.client.Do(req); err == nil {
			body := resp.Body
			resp.Body = io.NopCloser(io.LimitReader(body, 512<<10))
			if data, err := robotstxt.FromResponse(resp); err == nil {
				entry.group = data.FindGroup(f.ua)
			}
			body.Close()
		}
		f.mu.Lock()
		if len(f.robots) > 1000 {
			clear(f.robots)
		}
		f.robots[key] = entry
		f.mu.Unlock()
	}
	path := robotsPath(u)
	return entry.group.Test(path)
}

func robotsPath(u *url.URL) string {
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return path
}
