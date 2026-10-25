package mlstub

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pgvector/pgvector-go"

	"alf/internal/mlapi"
	"alf/internal/mlstub/embed"
)

const newsCorpusTTL = 2 * time.Minute
const newsCandidateMin = 0.77
const newsPrimaryMin = 0.86
const newsPrimaryMargin = 0.015

// NewsSearch indexes public connected-source publications on the ML side.
// A single in-flight rebuild is shared by callers; cache content is never company-private.
type NewsSearch struct {
	emb      Embedder
	mu       sync.Mutex
	version  string
	checked  time.Time
	items    []mlapi.ResearchNews
	vecs     []pgvector.Vector
	building chan struct{}
}

func NewNewsSearch(emb Embedder) *NewsSearch { return &NewsSearch{emb: emb} }

func (s *NewsSearch) refresh(ctx context.Context, t *tools) error {
	for {
		s.mu.Lock()
		if s.items != nil && time.Since(s.checked) < newsCorpusTTL {
			s.mu.Unlock()
			return nil
		}
		if done := s.building; done != nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-done:
				continue
			}
		}
		done := make(chan struct{})
		s.building = done
		s.mu.Unlock()
		err := s.rebuild(ctx, t)
		s.mu.Lock()
		close(done)
		s.building = nil
		s.mu.Unlock()
		return err
	}
}
func (s *NewsSearch) rebuild(ctx context.Context, t *tools) error {
	corpus, err := toolGet[mlapi.NewsCorpus](ctx, t, "news_corpus", nil)
	if err != nil {
		return err
	}
	s.mu.Lock()
	same := corpus.Version == s.version && s.items != nil
	if same {
		s.checked = time.Now()
	}
	s.mu.Unlock()
	if same {
		return nil
	}
	items := make([]mlapi.ResearchNews, 0, len(corpus.Items))
	texts := make([]string, 0, len(corpus.Items))
	for _, item := range corpus.Items {
		if item.ID <= 0 || item.StoryID <= 0 || strings.TrimSpace(item.Title) == "" {
			continue
		}
		items = append(items, item)
		runes := []rune(item.Title + ". " + item.Summary)
		texts = append(texts, string(runes[:min(len(runes), 1200)]))
	}
	var vecs []pgvector.Vector
	if len(texts) > 0 {
		vecs, err = s.emb.Passage(ctx, texts...)
		if err != nil {
			return fmt.Errorf("embed news corpus: %w", err)
		}
		if len(vecs) != len(items) {
			return errors.New("news corpus embedding count mismatch")
		}
	}
	s.mu.Lock()
	s.version = corpus.Version
	s.checked = time.Now()
	s.items = items
	s.vecs = vecs
	s.mu.Unlock()
	return nil
}

func (s *NewsSearch) Find(ctx context.Context, t *tools, query string, limit int) (mlapi.ResearchResponse, error) {
	result := mlapi.ResearchResponse{Matches: []mlapi.ResearchMatch{}, Ambiguous: true, Model: "multilingual-e5-base"}
	if err := s.refresh(ctx, t); err != nil {
		return result, err
	}
	s.mu.Lock()
	items := slices.Clone(s.items)
	vecs := slices.Clone(s.vecs)
	s.mu.Unlock()
	if len(items) == 0 {
		return result, nil
	}
	q, err := s.emb.Query(ctx, query)
	if err != nil {
		return result, fmt.Errorf("embed news query: %w", err)
	}
	if len(q) != 1 {
		return result, errors.New("news query embedding count mismatch")
	}
	normal := normalNewsTitle(query)
	exactStoryID := int64(0)
	for i, item := range items {
		score := embed.Cosine(q[0], vecs[i])
		exact := normal != "" && normal == normalNewsTitle(item.Title)
		if exact {
			score = 1
			if exactStoryID == 0 {
				exactStoryID = item.StoryID
			} else if exactStoryID != item.StoryID {
				exactStoryID = -1
			}
		}
		if math.IsNaN(score) || math.IsInf(score, 0) || score < newsCandidateMin {
			continue
		}
		result.Matches = append(result.Matches, mlapi.ResearchMatch{NewsID: item.ID, StoryID: item.StoryID, Score: score})
	}
	slices.SortFunc(result.Matches, func(a, b mlapi.ResearchMatch) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		if a.NewsID > b.NewsID {
			return -1
		}
		if a.NewsID < b.NewsID {
			return 1
		}
		return 0
	})
	seen := map[int64]bool{}
	unique := make([]mlapi.ResearchMatch, 0, len(result.Matches))
	for _, match := range result.Matches {
		if seen[match.StoryID] {
			continue
		}
		seen[match.StoryID] = true
		unique = append(unique, match)
	}
	if limit <= 0 {
		limit = 5
	}
	limit = max(1, min(limit, 8))
	result.Matches = unique[:min(limit, len(unique))]
	if len(result.Matches) > 0 {
		top := result.Matches[0]
		result.Ambiguous = top.StoryID != exactStoryID && (top.Score < newsPrimaryMin || (len(unique) > 1 && top.Score-unique[1].Score < newsPrimaryMargin))
	}
	return result, nil
}
func normalNewsTitle(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ")
}

func (a Agent) Research(ctx context.Context, req mlapi.ResearchRequest) (mlapi.ResearchResponse, error) {
	out := mlapi.ResearchResponse{Matches: []mlapi.ResearchMatch{}, Ambiguous: true, Model: "multilingual-e5-base"}
	if a.NewsSearch == nil {
		return out, errors.New("поиск по новостям не подключён")
	}
	query := strings.TrimSpace(req.Query)
	if len([]rune(query)) < 10 || len([]rune(query)) > 4000 {
		return out, errors.New("опишите новость: от 10 до 4000 символов")
	}
	t := newTools(req.Tools)
	t.logStep(ctx, mlapi.LogStep{Kind: "plan", Title: "Поиск новости по описанию", Detail: "Ищем публикации в подключённых источниках; описание пользователя не считается фактом", Model: out.Model})
	result, err := a.NewsSearch.Find(ctx, t, query, req.Limit)
	if err != nil {
		return out, err
	}
	t.logStep(ctx, mlapi.LogStep{Kind: "search", Title: "Похожие публикации", Detail: fmt.Sprintf("Найдено сюжетов: %d", len(result.Matches)), Model: out.Model})
	message := "Нужную публикацию следует выбрать из найденных"
	if len(result.Matches) == 0 {
		message = "Подходящая публикация в подключённых источниках не найдена"
	} else if !result.Ambiguous {
		message = "Найдена публикация с однозначным совпадением; связанные результаты не являются подтверждением всех утверждений"
	}
	t.logStep(ctx, mlapi.LogStep{Kind: "check", Title: "Проверка совпадения", Detail: message, Model: out.Model})
	t.logStep(ctx, mlapi.LogStep{Kind: "final", Title: "Поиск завершён", Detail: message, Model: out.Model})
	return result, nil
}
