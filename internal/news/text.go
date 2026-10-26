// Package news — нормализация новостей: URL для дедупликации, очистка HTML, SimHash заголовков.
package news

import (
	"hash/fnv"
	"html"
	"math/bits"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeURL приводит ссылку к ключу дедупликации: без фрагмента, utm-меток и хвостового слэша.
func NormalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return strings.TrimSpace(raw)
	}
	u.Scheme = "https"
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(k, "utm_") || k == "from" || k == "ref" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimSuffix(u.Path, "/")
	return u.String()
}

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// StripHTML убирает теги и сущности, схлопывает пробелы и обрезает до limit рун (0 — без ограничения).
func StripHTML(s string, limit int) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(html.UnescapeString(s), string(rune(0xA0)), " ") // неразрывный пробел
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	if limit > 0 && utf8.RuneCountInString(s) > limit {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:limit])) + "…"
	}
	return s
}

// SimHash — 64-битный отпечаток заголовка по словам. Близкие заголовки дают малое расстояние Хэмминга.
// Слова короче 3 символов отбрасываются, числа — нет: иначе «курс на 23 октября — 81,13» и «на 24 октября —
// 80,54» давали один и тот же отпечаток.
func SimHash(text string) int64 {
	var weights [64]int
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range words {
		if utf8.RuneCountInString(w) < 3 && !isNumber(w) {
			continue
		}
		h := fnv.New64a()
		h.Write([]byte(w))
		v := h.Sum64()
		for i := range 64 {
			if v&(1<<i) != 0 {
				weights[i]++
			} else {
				weights[i]--
			}
		}
	}
	var out uint64
	for i, w := range weights {
		if w > 0 {
			out |= 1 << i
		}
	}
	return int64(out)
}

func isNumber(w string) bool {
	for _, r := range w {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return w != ""
}

// Hamming — число различающихся бит.
func Hamming(a, b int64) int {
	return bits.OnesCount64(uint64(a ^ b))
}
