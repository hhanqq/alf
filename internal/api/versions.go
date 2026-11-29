package api

import (
	"context"
	"sync"
	"time"
)

// insightVersionsTTL — как часто backend сверяет версии промпта разбора с ML.
const insightVersionsTTL = time.Minute

// versionCache — последние версии промпта разбора, которые назвал ML.
type versionCache struct {
	mu      sync.Mutex
	at      time.Time
	insight []string
}

func (c *versionCache) snapshot() (versions []string, fresh bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return nonNilStrings(c.insight), time.Since(c.at) < insightVersionsTTL
}

// insightVersions — версии промпта разбора, которыми ML отвечает сейчас (полный разбор и шаблон без LLM).
// Разбор другой версии не отдаётся из кэша: после выката нового промпта он пересобирается при открытии.
// Пустой список — ML не ответил (недоступен или старый, без /v1/versions): тогда кэш по версии не фильтруется,
// иначе недоступность ML спрятала бы все готовые разборы. В SQL — insightVersionSQL.
func (s *Server) insightVersions(ctx context.Context) []string {
	known, fresh := s.versions.snapshot()
	if fresh || s.ml == nil {
		return known
	}
	v, err := s.ml.Versions(ctx)
	s.versions.mu.Lock()
	defer s.versions.mu.Unlock()
	s.versions.at = time.Now()
	if err != nil {
		s.log.Debug("ml versions", "err", err)
		return nonNilStrings(s.versions.insight)
	}
	s.versions.insight = v.Insight
	return nonNilStrings(v.Insight)
}

// insightVersionSQL — условие на разбор i с параметром $n = insightVersions(): пустой список версий не фильтрует.
func insightVersionSQL(n string) string {
	return "(coalesce(cardinality($" + n + "::text[]), 0) = 0 OR i.prompt_version = ANY($" + n + "::text[]))"
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
