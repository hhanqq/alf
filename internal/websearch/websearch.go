// Package websearch — поиск публикаций в открытом вебе и загрузка найденных страниц.
//
// Поиск идёт через провайдера (сейчас — собственный SearXNG). Загрузка страниц защищена от SSRF:
// адрес проверяется при каждом подключении, включая редиректы. Платный доступ и ограничения сайта
// не обходятся: если доступен только анонс, страница помечается content_scope = snippet.
package websearch

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrLimited — провайдер или сайт ограничил частоту запросов.
	ErrLimited = errors.New("лимит запросов")
	// ErrUnavailable — провайдер или сайт не ответил или ответил ошибкой.
	ErrUnavailable = errors.New("источник недоступен")
	// ErrBlocked — адрес запрещён: внутренняя сеть, metadata, не http(s).
	ErrBlocked = errors.New("адрес запрещён")
	// ErrRestricted — сайт закрыл доступ (401, 402, 403, 451): ограничение не обходим.
	ErrRestricted = errors.New("доступ к странице ограничен")
)

// Query — поисковый запрос. Period: "", day, week, month, year (см. ParsePeriod).
type Query struct {
	Text     string
	Period   string
	Language string // по умолчанию ru
	Limit    int    // по умолчанию 10, не больше 20
	// Exclude — домены, которые не нужны в выдаче (источники, уже собираемые по RSS): уходят в запрос как
	// -site: и дополнительно отсекаются в выдаче.
	Exclude []string
}

// Result — одна запись поисковой выдачи. Выдача показывает, где может быть информация, и сама её не подтверждает.
type Result struct {
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Snippet     string    `json:"snippet"`
	PublishedAt time.Time `json:"published_at,omitzero"`
	Source      string    `json:"source"`
}

// Provider — поисковый провайдер. Ошибки оборачивают ErrLimited или ErrUnavailable.
type Provider interface {
	Search(ctx context.Context, q Query) ([]Result, error)
}

// DefaultDailyLimit — поисковых запросов в сутки по всем запускам, если предел не задан.
const DefaultDailyLimit = 200

// Web — подключённый веб-поиск. Нулевое значение — поиск отключён.
type Web struct {
	Search Provider
	Fetch  *Fetcher
	// DailyLimit — поисковых запросов за последние сутки по всем запускам; 0 — DefaultDailyLimit.
	DailyLimit int
}

// Enabled — веб-поиск подключён.
func (w Web) Enabled() bool { return w.Search != nil && w.Fetch != nil }

// ParsePeriod приводит период к time_range SearXNG: "" — без ограничения.
func ParsePeriod(s string) (string, error) {
	switch s {
	case "", "any":
		return "", nil
	case "day", "24h", "1d":
		return "day", nil
	case "week", "7d":
		return "week", nil
	case "month", "30d":
		return "month", nil
	case "year", "365d", "1y":
		return "year", nil
	}
	return "", errors.New("period: day, week, month, year")
}

// dateLayouts — форматы дат в выдаче и метаданных страниц. Дата без зоны считается UTC.
var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02", time.RFC1123Z, time.RFC1123}

func parseDate(s string) time.Time {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil && t.Year() > 1990 {
			return t.UTC()
		}
	}
	return time.Time{}
}
