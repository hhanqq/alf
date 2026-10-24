package mlstub

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/pgvector/pgvector-go"

	"alf/internal/mlapi"
	"alf/internal/mlstub/embed"
	"alf/internal/mlstub/scoring"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

// Embedder — сервер эмбеддингов (embed.Client): Query для запросов и сравнения текстов, Passage — для документов поиска.
type Embedder interface {
	Query(ctx context.Context, texts ...string) ([]pgvector.Vector, error)
	Passage(ctx context.Context, texts ...string) ([]pgvector.Vector, error)
}

// RankConfig — пороги ранжирования. Косинус e5 лежит в узком диапазоне: 0.75 — далеко, 0.90 — очень близко.
type RankConfig struct {
	PrefilterMin float64       // минимальная близость новости к какому-либо профилю, ниже — не размечаем
	StorySim     float64       // близость новостей одного сюжета
	StoryWindow  time.Duration // в каком окне искать дубль
}

func DefaultRankConfig() RankConfig {
	return RankConfig{PrefilterMin: 0.77, StorySim: 0.92, StoryWindow: 72 * time.Hour}
}

// Ranker — реализация /v1/rank: отсев по близости к профилям, разметка, дубли сюжетов и скоринг без LLM.
//
// Состояние в памяти: эмбеддинги профилей (по хэшу) и индекс недавних новостей для поиска дублей.
// После рестарта индекс пуст; backend при старте пересчитывает ленту и тем самым наполняет его снова.
type Ranker struct {
	cfg RankConfig
	emb Embedder

	mu       sync.Mutex
	profiles map[string]cachedProfile // по profile hash
	news     []indexedNews
}

type cachedProfile struct {
	vec      pgvector.Vector
	features profile.Features
}

type indexedNews struct {
	id, root  int64 // root — первая новость сюжета
	published time.Time
	vec       pgvector.Vector
}

func NewRanker(cfg RankConfig, emb Embedder) *Ranker {
	return &Ranker{cfg: cfg, emb: emb, profiles: map[string]cachedProfile{}}
}

func (r *Ranker) Rank(ctx context.Context, req mlapi.RankRequest) (mlapi.RankResponse, error) {
	resp := mlapi.RankResponse{Results: make([]mlapi.RankResult, 0, len(req.News))}
	if len(req.News) == 0 {
		return resp, nil
	}
	profiles, err := r.profileVectors(ctx, req.Profiles)
	if err != nil {
		return resp, err
	}
	texts := make([]string, len(req.News))
	for i, n := range req.News {
		texts[i] = n.Title + ". " + n.Summary
	}
	vecs, err := r.emb.Query(ctx, texts...)
	if err != nil {
		return resp, fmt.Errorf("embed news: %w", err)
	}

	now := time.Now()
	for i, n := range req.News {
		vec := vecs[i]
		res := mlapi.RankResult{NewsID: n.ID, Matches: []mlapi.Match{}}

		enr := n.Enrichment
		if enr == nil {
			maxSim := 0.0
			for _, p := range profiles {
				maxSim = max(maxSim, embed.Cosine(vec, p.vec))
			}
			if maxSim < r.cfg.PrefilterMin {
				res.Status = mlapi.RankPrefiltered
				res.Enrichment = mlapi.Enrichment{Model: "prefilter", PromptVersion: fmt.Sprintf("max_sim=%.3f", maxSim)}
				resp.Results = append(resp.Results, res)
				continue
			}
			e := Enrich(n.NewsItem)
			enr = &e
			if !e.Relevant {
				res.Status = mlapi.RankIrrelevant
				res.Enrichment = e
				resp.Results = append(resp.Results, res)
				continue
			}
			res.DuplicateOf = r.remember(n, vec, true)
		} else {
			// Пересчёт ленты: сюжет уже известен backend, дубль не ищем, но новость попадает в индекс.
			r.remember(n, vec, false)
		}
		res.Status = mlapi.RankRanked
		res.Enrichment = *enr

		for companyID, p := range profiles {
			in := scoring.Input{Enrichment: *enr, Semantic: embed.Cosine(vec, p.vec), Trust: n.Trust, PublishedAt: n.PublishedAt}
			for _, role := range taxonomy.Roles {
				b, ok := scoring.Score(in, p.features, role, now)
				if ok {
					res.Matches = append(res.Matches, mlapi.Match{CompanyID: companyID, UserRole: role, Score: b.Score, Breakdown: b})
				}
			}
		}
		resp.Results = append(resp.Results, res)
	}
	return resp, nil
}

// profileVectors возвращает профили запроса с эмбеддингами; эмбеддинги считаются только для новых хэшей.
func (r *Ranker) profileVectors(ctx context.Context, list []mlapi.RankProfile) (map[string]cachedProfile, error) {
	r.mu.Lock()
	var todo []mlapi.RankProfile
	for _, p := range list {
		if _, ok := r.profiles[p.Hash]; !ok {
			todo = append(todo, p)
		}
	}
	r.mu.Unlock()

	if len(todo) > 0 {
		texts := make([]string, len(todo))
		for i, p := range todo {
			texts[i] = p.Text
		}
		vecs, err := r.emb.Query(ctx, texts...)
		if err != nil {
			return nil, fmt.Errorf("embed profiles: %w", err)
		}
		r.mu.Lock()
		for i, p := range todo {
			var f profile.Features
			if err := json.Unmarshal(p.Features, &f); err != nil {
				r.mu.Unlock()
				return nil, fmt.Errorf("profile %s features: %w", p.CompanyID, err)
			}
			r.profiles[p.Hash] = cachedProfile{vec: vecs[i], features: f}
		}
		r.mu.Unlock()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]cachedProfile, len(list))
	for _, p := range list {
		out[p.CompanyID] = r.profiles[p.Hash]
	}
	return out, nil
}

// remember кладёт новость в индекс. С findDuplicate ищет ближайшую новость в окне сюжета и возвращает
// первую новость её сюжета (0 — новый сюжет). Индекс хранит только окно сюжета.
func (r *Ranker) remember(n mlapi.RankNews, vec pgvector.Vector, findDuplicate bool) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()

	from := n.PublishedAt.Add(-r.cfg.StoryWindow)
	kept := r.news[:0]
	for _, x := range r.news {
		if x.published.After(time.Now().Add(-2*r.cfg.StoryWindow)) && x.id != n.ID {
			kept = append(kept, x)
		}
	}
	r.news = kept

	var root int64
	if findDuplicate {
		best := r.cfg.StorySim
		for _, x := range r.news {
			if x.published.Before(from) {
				continue
			}
			if sim := embed.Cosine(vec, x.vec); sim >= best {
				best, root = sim, x.root
			}
		}
	}
	own := root
	if own == 0 {
		own = n.ID
	}
	r.news = append(r.news, indexedNews{id: n.ID, root: own, published: n.PublishedAt, vec: vec})
	return root
}
