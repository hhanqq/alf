package websearch

import (
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// maxQueryBytes — предел длины запроса с исключениями -site: в байтах UTF-8. Yahoo на запрос длиннее
// ~350–400 байт возвращает пустую выдачу (проверено 26.10.2026: 312 символов — 7 результатов, 377 — ни одного),
// поэтому в запрос попадают первые домены списка, остальные отсекаются после выдачи (Excluded).
const maxQueryBytes = 350

// RegistrableDomain — зарегистрированный домен хоста: rssexport.rbc.ru → rbc.ru, mintrud.gov.ru → mintrud.gov.ru.
// Статьи источника лежат на его основном домене, даже если RSS отдаёт поддомен.
func RegistrableDomain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	return host
}

// WithExclusions дописывает к запросу -site: для доменов по порядку, пока запрос помещается в maxQueryBytes.
// Порядок важен: первыми стоит передавать источники, которые чаще всего попадают в выдачу.
func WithExclusions(text string, domains []string) string {
	var b strings.Builder
	b.WriteString(text)
	for _, d := range domains {
		op := " -site:" + d
		if b.Len()+len(op) > maxQueryBytes {
			break
		}
		b.WriteString(op)
	}
	return b.String()
}

// Excluded — ссылка ведёт на один из доменов или их поддомены.
func Excluded(raw string, domains []string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}
