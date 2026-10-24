package mlstub

import (
	cmpstd "cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/pgvector/pgvector-go"

	"alf/internal/mlapi"
	"alf/internal/mlstub/embed"
)

// corpusTTL — как часто сверять версию корпуса аналитики с backend.
const corpusTTL = 10 * time.Minute

// Search — индекс аналитики Альфа-Банка на стороне ML. Корпус приходит из Tool API (analytics_corpus),
// эмбеддинги фрагментов пересчитываются, только когда меняется версия корпуса.
type Search struct {
	emb Embedder

	mu      sync.Mutex
	version string
	checked time.Time
	chunks  []mlapi.ToolChunk
	vecs    []pgvector.Vector
}

func NewSearch(emb Embedder) *Search { return &Search{emb: emb} }

// refresh подтягивает корпус через Tool API запуска, если с прошлой сверки прошло больше corpusTTL.
func (s *Search) refresh(ctx context.Context, t *tools) error {
	s.mu.Lock()
	fresh := s.chunks != nil && time.Since(s.checked) < corpusTTL
	s.mu.Unlock()
	if fresh {
		return nil
	}
	corpus, err := toolGet[mlapi.ToolCorpus](ctx, t, "analytics_corpus", nil)
	if err != nil {
		return err
	}
	s.mu.Lock()
	same := corpus.Version == s.version && s.chunks != nil
	if same {
		s.checked = time.Now()
	}
	s.mu.Unlock()
	if same {
		return nil
	}
	texts := make([]string, len(corpus.Chunks))
	for i, c := range corpus.Chunks {
		texts[i] = c.DocTitle + ". " + c.Content
	}
	vecs, err := s.emb.Passage(ctx, texts...)
	if err != nil {
		return fmt.Errorf("embed corpus: %w", err)
	}
	s.mu.Lock()
	s.version, s.checked, s.chunks, s.vecs = corpus.Version, time.Now(), corpus.Chunks, vecs
	s.mu.Unlock()
	return nil
}

// Find ищет фрагменты, близкие к запросу; factor — фильтр по факторам документа (пусто — без фильтра).
func (s *Search) Find(ctx context.Context, t *tools, query, factor string, limit int) ([]mlapi.ToolChunk, error) {
	if err := s.refresh(ctx, t); err != nil {
		return nil, err
	}
	q, err := s.emb.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []mlapi.ToolChunk
	for i, c := range s.chunks {
		if factor != "" && !slices.Contains(c.DocFactors, factor) {
			continue
		}
		c.Score = embed.Cosine(q[0], s.vecs[i])
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b mlapi.ToolChunk) int { return cmpstd.Compare(b.Score, a.Score) })
	return out[:min(limit, len(out))], nil
}
