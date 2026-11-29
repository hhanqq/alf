// Package pipeline обрабатывает новые новости: пачка → ML (/v1/rank) → разметка, сюжет, персональная лента.
//
// Очередь — таблица news: status='new', воркер берёт пачку через FOR UPDATE SKIP LOCKED
// и помечает claimed_at, так что несколько воркеров не обрабатывают одно и то же.
// Отсев, разметку, поиск дублей и ранжирование делает ML-сервис; backend не работает с векторами,
// а проверяет ответ ML и записывает его.
package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"alf/internal/mlapi"
	"alf/internal/news"
	"alf/internal/production"
	"alf/internal/taxonomy"
)

type Config struct {
	BatchSize   int
	MaxAttempts int
	// StoryWindow — насколько исходная новость дубля может отстоять по времени публикации. Совпадает с окном
	// поиска дублей в ML; дальше ссылка duplicate_of считается ошибкой ML и игнорируется.
	StoryWindow time.Duration
}

func DefaultConfig() Config {
	return Config{BatchSize: 32, MaxAttempts: 5, StoryWindow: 72 * time.Hour}
}

// Ranker — ML-сервис, ранжирующий пачку новостей (mlapi.Client).
type Ranker interface {
	Rank(ctx context.Context, req mlapi.RankRequest) (mlapi.RankResponse, error)
}

type Pipeline struct {
	cfg Config
	db  *pgxpool.Pool
	ml  Ranker
	log *slog.Logger
}

func New(cfg Config, db *pgxpool.Pool, ml Ranker, log *slog.Logger) *Pipeline {
	return &Pipeline{cfg: cfg, db: db, ml: ml, log: log}
}

func (p *Pipeline) profiles(ctx context.Context) ([]mlapi.RankProfile, error) {
	rows, err := p.db.Query(ctx, `SELECT company_id, profile_hash, profile_text, features FROM company_profiles ORDER BY company_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (mlapi.RankProfile, error) {
		var cp mlapi.RankProfile
		err := r.Scan(&cp.CompanyID, &cp.Hash, &cp.Text, &cp.Features)
		return cp, err
	})
}

type item struct {
	mlapi.RankNews
	simhash int64
	storyID int64 // назначенный сюжет: при пересчёте ленты и у новости, уже принятой из веб-поиска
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
		err = errors.New("no company profiles: run profiler")
	}
	if err != nil {
		p.release(ctx, items, err)
		return st, err
	}
	results, err := p.rank(ctx, items, profiles)
	if err != nil {
		p.release(ctx, items, err)
		return st, err
	}

	known := companyIDs(profiles)
	for i, it := range items {
		if err := p.process(ctx, it, results[it.ID], known, &st); err != nil {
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

// rank отправляет пачку в ML и проверяет, что на каждую новость пришёл ровно один результат.
func (p *Pipeline) rank(ctx context.Context, items []item, profiles []mlapi.RankProfile) (map[int64]mlapi.RankResult, error) {
	req := mlapi.RankRequest{Profiles: profiles, News: make([]mlapi.RankNews, len(items)), Roles: slices.Clone(taxonomy.Roles)}
	for i, it := range items {
		req.News[i] = it.RankNews
	}
	resp, err := p.ml.Rank(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("rank: %w", err)
	}
	out := make(map[int64]mlapi.RankResult, len(resp.Results))
	for _, r := range resp.Results {
		if err := requireGenerativeResult(r); err != nil {
			return nil, fmt.Errorf("rank news %d: %w", r.NewsID, err)
		}
		out[r.NewsID] = r
	}
	for _, it := range items {
		if _, ok := out[it.ID]; !ok {
			return nil, fmt.Errorf("rank: no result for news %d", it.ID)
		}
	}
	return out, nil
}

// process записывает результат ML по одной новости.
func (p *Pipeline) process(ctx context.Context, it item, res mlapi.RankResult, known map[string]bool, st *Stats) error {
	switch res.Status {
	case mlapi.RankPrefiltered:
		return errors.New("rank: heuristic prefiltered result is not an actual model classification")
	case mlapi.RankIrrelevant:
		if err := p.saveEnrichment(ctx, it.ID, res.Enrichment, false); err != nil {
			return err
		}
		st.Irrelevant++
		return nil
	case mlapi.RankFailed:
		// Разметку этой новости не разобрать: попытка списана при захвате, после MaxAttempts — failed.
		return fmt.Errorf("ml: %s", cmp.Or(res.Error, "разметка не получена"))
	case mlapi.RankRanked:
	default:
		return fmt.Errorf("rank: unknown status %q", res.Status)
	}

	res.Enrichment.Relevant = true
	if err := p.saveEnrichment(ctx, it.ID, res.Enrichment, true); err != nil {
		return err
	}
	storyID, err := p.assignStory(ctx, it, res.DuplicateOf, res.DedupChecked)
	if err != nil {
		return err
	}
	n, err := saveMatches(ctx, p.db, it.ID, storyID, res.Matches, known)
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
			SELECT candidate.id FROM news candidate
			WHERE `+production.NewsSQL("candidate")+` AND status = 'new' AND attempts < $2
				AND (claimed_at IS NULL OR claimed_at < now() - interval '5 minutes')
			ORDER BY published_at DESC NULLS LAST
			LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING n.id, n.title, coalesce(n.summary, ''), coalesce(n.body, ''), n.source_id,
			coalesce(n.published_at, n.fetched_at), coalesce(n.title_simhash, 0), s.trust, coalesce(n.story_id, 0)`, p.cfg.BatchSize, p.cfg.MaxAttempts)
	if err != nil {
		return nil, fmt.Errorf("claim news: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var it item
		var trust float32
		err := r.Scan(&it.ID, &it.Title, &it.Summary, &it.Body, &it.Source, &it.PublishedAt, &it.simhash, &trust, &it.storyID)
		it.Trust = float64(trust)
		return it, err
	})
}

// release возвращает пачку в очередь при сбое окружения (нет профилей, недоступен ML):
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

func (p *Pipeline) saveEnrichment(ctx context.Context, newsID int64, e mlapi.Enrichment, relevant bool) error {
	return saveEnrichmentWith(ctx, p.db, newsID, e, relevant)
}

// effectiveDate — дата из разметки ML или NULL: неверная дата не должна ронять запись всей разметки.
func effectiveDate(s string) any {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil
	}
	return d
}

type enrichmentWriter interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func saveEnrichmentWith(ctx context.Context, db enrichmentWriter, newsID int64, e mlapi.Enrichment, relevant bool) error {
	if !production.ModelAllowed(e.Model) || !production.ModelAllowed(e.PromptVersion) {
		return errors.New("refusing template or unattributed news enrichment")
	}

	entities, _ := json.Marshal(nonNil(e.Entities))
	facts, _ := json.Marshal(nonNil(e.KeyFacts))
	divisions := make([]int16, len(e.OkvedDivisions))
	for i, d := range e.OkvedDivisions {
		divisions[i] = int16(d)
	}
	_, err := db.Exec(ctx, `
		INSERT INTO news_enrichment (news_id, relevant, event_type, okved_sections, okved_divisions, entities,
			countries, currencies, commodities, factors, key_facts, importance, model, prompt_version, markets, impact,
			effective_date)
		VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, nullif($16, ''), $17)
		ON CONFLICT (news_id) DO UPDATE SET relevant = EXCLUDED.relevant, event_type = EXCLUDED.event_type,
			okved_sections = EXCLUDED.okved_sections, okved_divisions = EXCLUDED.okved_divisions,
			markets = EXCLUDED.markets, impact = EXCLUDED.impact, effective_date = EXCLUDED.effective_date,
			entities = EXCLUDED.entities, countries = EXCLUDED.countries, currencies = EXCLUDED.currencies,
			commodities = EXCLUDED.commodities, factors = EXCLUDED.factors, key_facts = EXCLUDED.key_facts,
			importance = EXCLUDED.importance, model = EXCLUDED.model,
			prompt_version = EXCLUDED.prompt_version, created_at = now()`,
		newsID, relevant, e.EventType, nonNil(e.OkvedSections), divisions, entities,
		nonNil(e.Countries), nonNil(e.Currencies), nonNil(e.Commodities), nonNil(e.Factors), facts,
		clamp01(e.Importance), e.Model, e.PromptVersion, e.Markets, e.Impact, effectiveDate(e.EffectiveDate))
	if err != nil {
		return fmt.Errorf("save enrichment %d: %w", newsID, err)
	}
	if !relevant {
		_, err = db.Exec(ctx, `UPDATE news SET status = 'skipped', claimed_at = NULL WHERE id = $1`, newsID)
	}
	return err
}

// assignStory относит новость к сюжету: дубль по оценке ML, иначе почти одинаковый заголовок (simhash), иначе новый сюжет.
//
// duplicate_of принимается, только если исходная новость уже в ленте (matched, есть сюжет) и опубликована
// в пределах окна сюжета. Индекс ML хранит новости по id из этой БД: если БД пересоздать, а индекс ML оставить,
// id совпадут с другими новостями, и без проверки чужой сюжет получила бы случайная публикация.
//
// Отпечаток заголовка — запасной путь: только если ML дубль не проверял (заглушка, нет векторов) или его ссылку
// пришлось отклонить. Ответ ML «не дубль» после проверки окончательный: «курс доллара на 23 октября — 81,13»
// и «…на 24 октября — 80,54» почти одинаковы по словам, но это разные события.
//
// Новость с уже назначенным сюжетом (принятая из веб-поиска, затем пришедшая из RSS) остаётся в нём:
// на сюжет ссылаются строки ленты и разборы, открытые пользователем.
func (p *Pipeline) assignStory(ctx context.Context, it item, duplicateOf int64, dedupChecked bool) (int64, error) {
	if it.storyID != 0 {
		_, err := p.db.Exec(ctx, `UPDATE stories SET last_seen_at = greatest(last_seen_at, $2) WHERE id = $1`, it.storyID, it.PublishedAt)
		return it.storyID, err
	}
	var storyID int64
	if duplicateOf != 0 && duplicateOf != it.ID {
		err := p.db.QueryRow(ctx, `
			SELECT n.story_id FROM news n
			WHERE `+production.NewsSQL("n")+` AND n.id = $1 AND story_id IS NOT NULL AND status = 'matched'
				AND abs(extract(epoch FROM coalesce(published_at, fetched_at) - $2::timestamptz)) <= $3`,
			duplicateOf, it.PublishedAt, p.cfg.StoryWindow.Seconds()).Scan(&storyID)
		switch {
		case err == pgx.ErrNoRows:
			p.log.Warn("duplicate_of rejected: source news is not in the feed or outside the story window",
				"news", it.ID, "duplicate_of", duplicateOf)
		case err != nil:
			return 0, fmt.Errorf("find duplicate story: %w", err)
		}
	}
	if storyID == 0 && it.simhash != 0 && !(dedupChecked && duplicateOf == 0) {
		// Запасной путь без векторов: почти одинаковые заголовки за последние двое суток.
		rows, err := p.db.Query(ctx, `
			SELECT n.story_id, n.title_simhash FROM news n
			WHERE `+production.NewsSQL("n")+` AND n.story_id IS NOT NULL AND fetched_at > now() - interval '48 hours' AND title_simhash IS NOT NULL`)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var sid, sh int64
			if err := rows.Scan(&sid, &sh); err != nil {
				rows.Close()
				return 0, err
			}
			if news.Hamming(sh, it.simhash) <= 6 {
				storyID = sid
				// Видно, как часто сюжет собирается по словам заголовка, а не по проверке ML: с настоящим ML это
				// только отклонённая ссылка duplicate_of.
				p.log.Info("story joined by title simhash", "news", it.ID, "story", sid, "dedup_checked", dedupChecked)
				break
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}
	if storyID == 0 {
		err := p.db.QueryRow(ctx, `INSERT INTO stories (title, first_seen_at, last_seen_at)
			VALUES ($1, $2, $2) RETURNING id`, it.Title, it.PublishedAt).Scan(&storyID)
		if err != nil {
			return 0, fmt.Errorf("create story: %w", err)
		}
	} else {
		if _, err := p.db.Exec(ctx, `UPDATE stories SET last_seen_at = greatest(last_seen_at, $2) WHERE id = $1`,
			storyID, it.PublishedAt); err != nil {
			return 0, err
		}
	}
	_, err := p.db.Exec(ctx, `UPDATE news SET story_id = $2 WHERE id = $1`, it.ID, storyID)
	return storyID, err
}

// batcher — пул или транзакция.
type batcher interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// saveMatches пишет ленту из ответа ML. Строки для неизвестных компаний и ролей, с невалидным скором и без связи
// события с компанией (link = none: совпала только общая тема) отбрасываются.
// У сюжета остаётся максимальный скор среди его публикаций. Строка, выбранная пользователем, получает балл ML
// и остаётся выбранной: selected при обновлении не меняется.
func saveMatches(ctx context.Context, db batcher, newsID, storyID int64, matches []mlapi.Match, known map[string]bool) (int, error) {
	batch := &pgx.Batch{}
	for _, m := range matches {
		if !known[m.CompanyID] || !slices.Contains(taxonomy.Roles, m.UserRole) ||
			math.IsNaN(m.Score) || m.Score <= 0 || m.Score > 1 || m.Breakdown.Link == mlapi.LinkNone {
			continue
		}
		b := m.Breakdown
		b.Score = m.Score
		b.Priority, b.PriorityVersion, b.PriorityReasons = nil, "", nil
		if m.Priority != nil && !math.IsNaN(*m.Priority) && !math.IsInf(*m.Priority, 0) && m.PriorityVersion != "" {
			b.Priority, b.PriorityVersion, b.PriorityReasons = m.Priority, m.PriorityVersion, m.PriorityReasons
		}
		if b.Components == nil {
			b.Components = map[string]float64{}
		}
		b.Matched, b.Reasons = nonNil(b.Matched), nonNil(b.Reasons)
		raw, _ := json.Marshal(b)
		batch.Queue(`
			INSERT INTO feed_items (company_id, user_role, story_id, news_id, score, score_breakdown)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (company_id, user_role, story_id) DO UPDATE
			SET score = EXCLUDED.score, score_breakdown = EXCLUDED.score_breakdown, news_id = EXCLUDED.news_id
			WHERE feed_items.score < EXCLUDED.score
				OR (feed_items.news_id = EXCLUDED.news_id AND feed_items.score = EXCLUDED.score
					AND EXCLUDED.score_breakdown ? 'priority'
					AND (feed_items.score_breakdown->'priority', feed_items.score_breakdown->'priority_version',
						feed_items.score_breakdown->'priority_reasons') IS DISTINCT FROM
					(EXCLUDED.score_breakdown->'priority', EXCLUDED.score_breakdown->'priority_version',
						EXCLUDED.score_breakdown->'priority_reasons'))`,
			m.CompanyID, m.UserRole, storyID, newsID, m.Score, raw)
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
// профилей или логики ранжирования в ML. Новости уходят в ML с готовой разметкой: ML только ранжирует.
// Строки ленты этих сюжетов заменяются в одной транзакции (выбранные пользователем остаются, см. clearStoryFeed);
// остальная лента не меняется.
func (p *Pipeline) Rescore(ctx context.Context, since time.Duration) (int, error) {
	profiles, err := p.profiles(ctx)
	if err != nil {
		return 0, err
	}
	if len(profiles) == 0 {
		return 0, errors.New("no company profiles: run profiler")
	}
	rows, err := p.db.Query(ctx, `
		SELECT n.id, n.title, coalesce(n.summary, ''), n.source_id, coalesce(n.published_at, n.fetched_at), s.trust, n.story_id,
			coalesce(e.event_type, ''), e.factors, e.okved_sections, e.okved_divisions, e.countries, e.currencies,
			e.commodities, e.key_facts, coalesce(e.importance, 0), coalesce(e.model, ''), coalesce(e.prompt_version, ''),
			e.markets, coalesce(e.impact, ''), coalesce(to_char(e.effective_date, 'YYYY-MM-DD'), '')
		FROM news n
		JOIN sources s ON s.id = n.source_id
		JOIN news_enrichment e ON e.news_id = n.id
		WHERE `+production.NewsSQL("n")+` AND `+production.ModelSQL("e.model")+` AND `+production.ModelSQL("e.prompt_version")+` AND n.status = 'matched' AND n.story_id IN (
			SELECT recent.story_id FROM news recent
			WHERE `+production.NewsSQL("recent")+` AND status = 'matched' AND story_id IS NOT NULL
				AND coalesce(published_at, fetched_at) > now() - $1::interval)
		ORDER BY n.id`, since.String())
	if err != nil {
		return 0, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var (
			it        item
			trust     float32
			imp       float32
			divisions []int16
			e         mlapi.Enrichment
		)
		err := r.Scan(&it.ID, &it.Title, &it.Summary, &it.Source, &it.PublishedAt, &trust, &it.storyID,
			&e.EventType, &e.Factors, &e.OkvedSections, &divisions, &e.Countries, &e.Currencies,
			&e.Commodities, &e.KeyFacts, &imp, &e.Model, &e.PromptVersion, &e.Markets, &e.Impact, &e.EffectiveDate)
		it.Trust = float64(trust)
		// ML emits importance to three decimal places; REAL can put 0.7 just below the admission threshold.
		e.Importance = math.Round(float64(imp)*1000) / 1000
		e.Relevant = true
		for _, d := range divisions {
			e.OkvedDivisions = append(e.OkvedDivisions, int(d))
		}
		it.Enrichment = &e
		return it, err
	})
	if err != nil {
		return 0, fmt.Errorf("load matched news: %w", err)
	}
	if len(all) == 0 {
		return 0, nil
	}

	// Сначала все ответы ML, потом одна транзакция: сбой ML не оставляет ленту наполовину пустой.
	results := map[int64]mlapi.RankResult{}
	for start := 0; start < len(all); start += p.cfg.BatchSize {
		part, err := p.rank(ctx, all[start:min(start+p.cfg.BatchSize, len(all))], profiles)
		if err != nil {
			return 0, err
		}
		for id, r := range part {
			results[id] = r
		}
	}

	tx, err := p.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	stories := make([]int64, len(all))
	for i, it := range all {
		stories[i] = it.storyID
	}
	slices.Sort(stories)
	if err := clearStoryFeed(ctx, tx, slices.Compact(stories)); err != nil {
		return 0, fmt.Errorf("clear rescored stories: %w", err)
	}
	known := companyIDs(profiles)
	total := 0
	for _, it := range all {
		n, err := saveMatches(ctx, tx, it.ID, it.storyID, results[it.ID].Matches, known)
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

// selectionRecheckReason — объяснение строки, выбранной пользователем, после пересбора ленты без совпадения в ML.
const selectionRecheckReason = "Выбрано пользователем. При пересчёте ленты связь с компанией и ролью не подтвердилась."

// clearStoryFeed готовит пересбор ленты сюжетов: строки ML удаляются, строки, открытые пользователем явно
// (selected), остаются. Если балл такой строке уже поставил ML, он сбрасывается: после пересбора в строке
// только новый балл ML, а без совпадения — нулевой балл без устаревшего объяснения.
func clearStoryFeed(ctx context.Context, tx pgx.Tx, stories []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM feed_items WHERE story_id = ANY($1) AND NOT selected`, stories); err != nil {
		return err
	}
	raw, _ := json.Marshal(mlapi.ToolRelevance{Components: map[string]float64{}, Matched: []mlapi.MatchedFactor{},
		Reasons: []string{selectionRecheckReason}})
	_, err := tx.Exec(ctx, `UPDATE feed_items SET score = 0, score_breakdown = $2
		WHERE story_id = ANY($1) AND selected AND score > 0`, stories, raw)
	return err
}

func companyIDs(profiles []mlapi.RankProfile) map[string]bool {
	out := make(map[string]bool, len(profiles))
	for _, p := range profiles {
		out[p.CompanyID] = true
	}
	return out
}

func clamp01(x float64) float64 {
	if math.IsNaN(x) {
		return 0
	}
	return max(0, min(1, x))
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
