// Package pipeline обрабатывает новые новости: эмбеддинг → префильтр → разметка ML → сюжет → скоринг.
//
// Очередь — таблица news: status='new', воркер берёт пачку через FOR UPDATE SKIP LOCKED
// и помечает claimed_at, так что несколько воркеров не обрабатывают одно и то же.
// Префильтр по эмбеддингам отсекает новости, далёкие от всех профилей, до вызова ML —
// это экономит дневной бюджет LLM.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	"alf/internal/embed"
	"alf/internal/mlapi"
	"alf/internal/news"
	"alf/internal/profile"
	"alf/internal/scoring"
	"alf/internal/taxonomy"
)

type Config struct {
	BatchSize    int
	PrefilterMin float64 // минимальная близость новости к какому-либо профилю
	StorySim     float64 // близость эмбеддингов для объединения в сюжет
	StoryWindow  time.Duration
	MaxAttempts  int
}

func DefaultConfig() Config {
	return Config{BatchSize: 32, PrefilterMin: 0.77, StorySim: 0.92, StoryWindow: 72 * time.Hour, MaxAttempts: 5}
}

type Pipeline struct {
	cfg Config
	db  *pgxpool.Pool
	emb *embed.Client
	ml  *mlapi.Client
	log *slog.Logger
}

func New(cfg Config, db *pgxpool.Pool, emb *embed.Client, ml *mlapi.Client, log *slog.Logger) *Pipeline {
	return &Pipeline{cfg: cfg, db: db, emb: emb, ml: ml, log: log}
}

type companyProfile struct {
	id        string
	features  profile.Features
	embedding pgvector.Vector
}

func (p *Pipeline) profiles(ctx context.Context) ([]companyProfile, error) {
	rows, err := p.db.Query(ctx, `SELECT company_id, features, embedding FROM company_profiles WHERE embedding IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (companyProfile, error) {
		var (
			cp  companyProfile
			raw []byte
		)
		if err := r.Scan(&cp.id, &raw, &cp.embedding); err != nil {
			return cp, err
		}
		return cp, json.Unmarshal(raw, &cp.features)
	})
}

type item struct {
	mlapi.NewsItem
	simhash int64
	trust   float64
}

// Stats — итог одного прохода.
type Stats struct {
	Taken, Prefiltered, Irrelevant, Matched, FeedItems, Failed int
}

// RunOnce обрабатывает одну пачку новых новостей.
func (p *Pipeline) RunOnce(ctx context.Context) (Stats, error) {
	var st Stats
	items, err := p.claim(ctx)
	if err != nil || len(items) == 0 {
		return st, err
	}
	st.Taken = len(items)

	profiles, err := p.profiles(ctx)
	if err == nil && len(profiles) == 0 {
		err = errors.New("no company profiles with embeddings: run profiler")
	}
	if err != nil {
		p.release(ctx, items, err)
		return st, err
	}

	texts := make([]string, len(items))
	for i, it := range items {
		texts[i] = it.Title + ". " + it.Summary
	}
	vecs, err := p.emb.Query(ctx, texts...)
	if err != nil {
		p.release(ctx, items, err)
		return st, err
	}

	for i, it := range items {
		if err := p.process(ctx, profiles, it, vecs[i], &st); err != nil {
			if ctx.Err() != nil {
				p.release(ctx, items[i:], ctx.Err())
				return st, ctx.Err()
			}
			p.fail(ctx, it.ID, err)
			st.Failed++
		}
	}
	return st, nil
}

// process — префильтр, разметка, сюжет и скоринг одной новости.
func (p *Pipeline) process(ctx context.Context, profiles []companyProfile, it item, vec pgvector.Vector, st *Stats) error {
	maxSim := 0.0
	for _, cp := range profiles {
		maxSim = max(maxSim, embed.Cosine(vec, cp.embedding))
	}
	if maxSim < p.cfg.PrefilterMin {
		err := p.saveEnrichment(ctx, it.ID, mlapi.Enrichment{Model: "prefilter", PromptVersion: fmt.Sprintf("max_sim=%.3f", maxSim)}, vec, false)
		if err != nil {
			return err
		}
		st.Prefiltered++
		return nil
	}

	enr, err := p.ml.Enrich(ctx, it.NewsItem)
	if err != nil {
		return fmt.Errorf("enrich: %w", err)
	}
	if err := p.saveEnrichment(ctx, it.ID, enr, vec, enr.Relevant); err != nil {
		return err
	}
	if !enr.Relevant {
		st.Irrelevant++
		return nil
	}

	storyID, err := p.assignStory(ctx, it, vec)
	if err != nil {
		return err
	}
	n, err := p.score(ctx, p.db, profiles, it, storyID, enr, vec)
	if err != nil {
		return err
	}
	if _, err := p.db.Exec(ctx, `UPDATE news SET status = 'matched', claimed_at = NULL WHERE id = $1`, it.ID); err != nil {
		return fmt.Errorf("mark matched %d: %w", it.ID, err)
	}
	st.Matched++
	st.FeedItems += n
	return nil
}

// fail снимает захват с новости после ошибки; исчерпавшая попытки новость получает статус failed.
func (p *Pipeline) fail(ctx context.Context, id int64, cause error) {
	p.log.Warn("news processing failed", "news", id, "err", cause)
	_, err := p.db.Exec(ctx, `UPDATE news SET last_error = $2, claimed_at = NULL,
		status = CASE WHEN attempts >= $3 THEN 'failed' ELSE status END WHERE id = $1`,
		id, cause.Error(), p.cfg.MaxAttempts)
	if err != nil {
		p.log.Warn("mark news failed", "news", id, "err", err)
	}
}

func (p *Pipeline) claim(ctx context.Context) ([]item, error) {
	rows, err := p.db.Query(ctx, `
		UPDATE news n SET claimed_at = now(), attempts = attempts + 1
		FROM sources s
		WHERE s.id = n.source_id AND n.id IN (
			SELECT id FROM news
			WHERE status = 'new' AND attempts < $2
				AND (claimed_at IS NULL OR claimed_at < now() - interval '5 minutes')
			ORDER BY published_at DESC NULLS LAST
			LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING n.id, n.title, coalesce(n.summary, ''), coalesce(n.body, ''), n.source_id,
			coalesce(n.published_at, n.fetched_at), coalesce(n.title_simhash, 0), s.trust`, p.cfg.BatchSize, p.cfg.MaxAttempts)
	if err != nil {
		return nil, fmt.Errorf("claim news: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var it item
		var trust float32
		err := r.Scan(&it.ID, &it.Title, &it.Summary, &it.Body, &it.Source, &it.PublishedAt, &it.simhash, &trust)
		it.trust = float64(trust)
		return it, err
	})
}

// release возвращает пачку в очередь при сбое окружения (нет профилей, недоступны эмбеддинги):
// новости не виноваты, поэтому попытка не засчитывается.
func (p *Pipeline) release(ctx context.Context, items []item, cause error) {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_, err := p.db.Exec(ctx, `UPDATE news SET claimed_at = NULL, last_error = $2,
		attempts = greatest(attempts - 1, 0) WHERE id = ANY($1)`, ids, cause.Error())
	if err != nil {
		p.log.Warn("release news", "err", err)
	}
}

func (p *Pipeline) saveEnrichment(ctx context.Context, newsID int64, e mlapi.Enrichment, vec pgvector.Vector, relevant bool) error {
	entities, _ := json.Marshal(nonNil(e.Entities))
	facts, _ := json.Marshal(nonNil(e.KeyFacts))
	divisions := make([]int16, len(e.OkvedDivisions))
	for i, d := range e.OkvedDivisions {
		divisions[i] = int16(d)
	}
	_, err := p.db.Exec(ctx, `
		INSERT INTO news_enrichment (news_id, relevant, event_type, okved_sections, okved_divisions, entities,
			countries, currencies, commodities, factors, key_facts, importance, embedding, model, prompt_version)
		VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (news_id) DO UPDATE SET relevant = EXCLUDED.relevant, event_type = EXCLUDED.event_type,
			okved_sections = EXCLUDED.okved_sections, okved_divisions = EXCLUDED.okved_divisions,
			entities = EXCLUDED.entities, countries = EXCLUDED.countries, currencies = EXCLUDED.currencies,
			commodities = EXCLUDED.commodities, factors = EXCLUDED.factors, key_facts = EXCLUDED.key_facts,
			importance = EXCLUDED.importance, embedding = EXCLUDED.embedding, model = EXCLUDED.model,
			prompt_version = EXCLUDED.prompt_version, created_at = now()`,
		newsID, relevant, e.EventType, nonNil(e.OkvedSections), divisions, entities,
		nonNil(e.Countries), nonNil(e.Currencies), nonNil(e.Commodities), nonNil(e.Factors), facts,
		e.Importance, vec, e.Model, e.PromptVersion)
	if err != nil {
		return fmt.Errorf("save enrichment %d: %w", newsID, err)
	}
	if !relevant {
		_, err = p.db.Exec(ctx, `UPDATE news SET status = 'skipped', claimed_at = NULL WHERE id = $1`, newsID)
	}
	return err
}

// assignStory находит сюжет с близким эмбеддингом или похожим заголовком, иначе создаёт новый.
func (p *Pipeline) assignStory(ctx context.Context, it item, vec pgvector.Vector) (int64, error) {
	var (
		storyID int64
		sim     float64
	)
	err := p.db.QueryRow(ctx, `
		SELECT id, 1 - (centroid <=> $1) FROM stories
		WHERE last_seen_at > now() - $2::interval AND centroid IS NOT NULL
		ORDER BY centroid <=> $1 LIMIT 1`, vec, p.cfg.StoryWindow.String()).Scan(&storyID, &sim)
	if err != nil && err != pgx.ErrNoRows {
		return 0, fmt.Errorf("find story: %w", err)
	}
	if err == pgx.ErrNoRows || sim < p.cfg.StorySim {
		storyID = 0
		// Запасной путь: почти одинаковые заголовки за последние двое суток.
		rows, err := p.db.Query(ctx, `
			SELECT story_id, title_simhash FROM news
			WHERE story_id IS NOT NULL AND fetched_at > now() - interval '48 hours' AND title_simhash IS NOT NULL`)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var (
				sid int64
				sh  int64
			)
			if err := rows.Scan(&sid, &sh); err != nil {
				rows.Close()
				return 0, err
			}
			if news.Hamming(sh, it.simhash) <= 6 {
				storyID = sid
				break
			}
		}
		rows.Close()
	}
	if storyID == 0 {
		err := p.db.QueryRow(ctx, `INSERT INTO stories (title, centroid, first_seen_at, last_seen_at)
			VALUES ($1, $2, $3, $3) RETURNING id`, it.Title, vec, it.PublishedAt).Scan(&storyID)
		if err != nil {
			return 0, fmt.Errorf("create story: %w", err)
		}
	} else {
		if _, err := p.db.Exec(ctx, `UPDATE stories SET last_seen_at = greatest(last_seen_at, $2) WHERE id = $1`,
			storyID, it.PublishedAt); err != nil {
			return 0, err
		}
	}
	_, err = p.db.Exec(ctx, `UPDATE news SET story_id = $2 WHERE id = $1`, it.ID, storyID)
	return storyID, err
}

// batcher — пул или транзакция.
type batcher interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// score считает релевантность для всех профилей и ролей и пишет ленту.
// У сюжета остаётся максимальный скор среди его публикаций.
func (p *Pipeline) score(ctx context.Context, db batcher, profiles []companyProfile, it item, storyID int64,
	enr mlapi.Enrichment, vec pgvector.Vector) (int, error) {
	now := time.Now()
	batch := &pgx.Batch{}
	for _, cp := range profiles {
		in := scoring.Input{Enrichment: enr, Semantic: embed.Cosine(vec, cp.embedding), Trust: it.trust, PublishedAt: it.PublishedAt}
		for _, role := range taxonomy.Roles {
			b, ok := scoring.Score(in, cp.features, role, now)
			if !ok {
				continue
			}
			raw, _ := json.Marshal(b)
			batch.Queue(`
				INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (company_id, user_role, story_id) DO UPDATE
				SET score = EXCLUDED.score, score_breakdown = EXCLUDED.score_breakdown, news_id = EXCLUDED.news_id
				WHERE feed_items.score < EXCLUDED.score`,
				cp.id, role, storyID, it.ID, b.Score, raw)
		}
	}
	n := batch.Len()
	if n == 0 {
		return 0, nil
	}
	if err := db.SendBatch(ctx, batch).Close(); err != nil {
		return 0, fmt.Errorf("save feed items: %w", err)
	}
	return n, nil
}

// Rescore пересчитывает ленту сюжетов, в которых есть размеченные новости за период, — после изменения
// профилей или весов. Строки ленты этих сюжетов заменяются целиком в одной транзакции; остальная лента не меняется.
func (p *Pipeline) Rescore(ctx context.Context, since time.Duration) (int, error) {
	profiles, err := p.profiles(ctx)
	if err != nil {
		return 0, err
	}
	if len(profiles) == 0 {
		return 0, errors.New("no company profiles with embeddings: run profiler")
	}
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	rows, err := tx.Query(ctx, `
		SELECT n.id, n.title, coalesce(n.published_at, n.fetched_at), s.trust, n.story_id,
			e.event_type, e.factors, e.okved_sections, e.okved_divisions, e.countries, e.currencies,
			coalesce(e.importance, 0), e.embedding
		FROM news n
		JOIN sources s ON s.id = n.source_id
		JOIN news_enrichment e ON e.news_id = n.id
		WHERE n.status = 'matched' AND n.story_id IN (
			SELECT story_id FROM news
			WHERE status = 'matched' AND story_id IS NOT NULL
				AND coalesce(published_at, fetched_at) > now() - $1::interval)`, since.String())
	if err != nil {
		return 0, err
	}
	type row struct {
		it      item
		storyID int64
		enr     mlapi.Enrichment
		vec     pgvector.Vector
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var (
			x         row
			trust     float32
			event     *string
			divisions []int16
			imp       float32
		)
		err := r.Scan(&x.it.ID, &x.it.Title, &x.it.PublishedAt, &trust, &x.storyID, &event, &x.enr.Factors,
			&x.enr.OkvedSections, &divisions, &x.enr.Countries, &x.enr.Currencies, &imp, &x.vec)
		x.it.trust = float64(trust)
		x.enr.Importance = float64(imp)
		x.enr.Relevant = true
		for _, d := range divisions {
			x.enr.OkvedDivisions = append(x.enr.OkvedDivisions, int(d))
		}
		if event != nil {
			x.enr.EventType = *event
		}
		return x, err
	})
	if err != nil {
		return 0, fmt.Errorf("load matched news: %w", err)
	}
	if len(all) == 0 {
		return 0, nil
	}
	stories := make([]int64, len(all))
	for i, x := range all {
		stories[i] = x.storyID
	}
	slices.Sort(stories)
	if _, err := tx.Exec(ctx, `DELETE FROM feed_items WHERE story_id = ANY($1)`, slices.Compact(stories)); err != nil {
		return 0, fmt.Errorf("clear rescored stories: %w", err)
	}
	total := 0
	for _, x := range all {
		n, err := p.score(ctx, tx, profiles, x.it, x.storyID, x.enr, x.vec)
		if err != nil {
			return 0, err
		}
		total += n
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return total, nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
