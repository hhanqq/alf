package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

const legacyBatchLimit = 8

// ReclassifyStats counts committed batches only; a failed batch leaves its labels and feed unchanged.
type ReclassifyStats struct {
	Taken, Ranked, Irrelevant, FeedItems, Batches int
}

var nonGenerativeModel = regexp.MustCompile(`(?i)(^|[-_:/])(stub|mock|demo|fallback|prefilter|rules)([-_:/]|$)`)

// ReclassifyLegacy explicitly upgrades old stub and rules-fallback labels (ML no longer labels by rules),
// including skipped RSS news. This never runs
// automatically: ordinary Rescore intentionally reuses labels and does not incur classification costs.
// Each small batch replaces labels and affected story feeds in one transaction. Existing story IDs,
// insights, runs and conversations are preserved. An unavailable ML or fallback stops the operation.
func (p *Pipeline) ReclassifyLegacy(ctx context.Context, since time.Duration, limit int) (ReclassifyStats, error) {
	var total ReclassifyStats
	if since <= 0 || limit <= 0 {
		return total, errors.New("legacy reclassification requires a positive interval and limit")
	}
	profiles, err := p.profiles(ctx)
	if err != nil {
		return total, err
	}
	if len(profiles) == 0 {
		return total, errors.New("no company profiles: run profiler")
	}
	// Freeze the period for the entire bounded pass, including its upper bound.
	to := time.Now()
	from := to.Add(-since)
	for total.Taken < limit {
		size := min(legacyBatchLimit, max(1, p.cfg.BatchSize), limit-total.Taken)
		st, err := p.reclassifyBatch(ctx, profiles, from, to, size)
		if err != nil {
			return total, err
		}
		if st.Taken == 0 {
			break
		}
		total.Taken += st.Taken
		total.Ranked += st.Ranked
		total.Irrelevant += st.Irrelevant
		total.FeedItems += st.FeedItems
		total.Batches++
	}
	return total, nil
}

func (p *Pipeline) reclassifyBatch(ctx context.Context, profiles []mlapi.RankProfile, from, to time.Time, size int) (ReclassifyStats, error) {
	var st ReclassifyStats
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return st, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck
	// A separate explicit maintenance pass must not race another copy of itself. The regular queue
	// does not claim matched/skipped rows; row locks protect the publications upgraded here.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alf:reclassify-legacy', 0))`); err != nil {
		return st, err
	}
	rows, err := tx.Query(ctx, `
		SELECT n.id, n.title, coalesce(n.summary, ''), coalesce(n.body, ''), n.source_id,
			n.published_at, s.trust::float8, coalesce(n.story_id, 0)
		FROM news n JOIN sources s ON s.id=n.source_id JOIN news_enrichment e ON e.news_id=n.id
		WHERE s.kind='rss' AND n.published_at > $1 AND n.published_at <= $2
			AND n.status IN ('matched', 'skipped') AND n.claimed_at IS NULL
			AND (lower(coalesce(e.model, '')) ~ '(^|[-_:])(stub|mock|demo|rules|fallback)([-_:]|$)'
				OR lower(coalesce(e.prompt_version, '')) LIKE 'rules-%'
				OR (e.model='prefilter' AND e.prompt_version LIKE 'max_sim=%')
				OR ($4::text <> '' AND coalesce(e.prompt_version, '') <> $4::text))
		ORDER BY n.published_at DESC, n.id LIMIT $3 FOR UPDATE OF n`, from, to, size, p.cfg.ReclassifyVersion)
	if err != nil {
		return st, fmt.Errorf("select legacy news: %w", err)
	}
	items, err := pgx.CollectRows(rows, scanLegacyNews)
	if err != nil || len(items) == 0 {
		return st, err
	}
	// Existing story identity takes precedence over any new ML duplicate suggestion.
	results, err := p.rank(ctx, items, profiles)
	if err != nil {
		return st, err
	}
	for _, it := range items {
		if err := requireGenerativeResult(results[it.ID]); err != nil {
			return st, fmt.Errorf("legacy news %d: %w", it.ID, err)
		}
	}

	affected := []int64{}
	classified := map[int64]bool{}
	for i := range items {
		it := &items[i]
		r := results[it.ID]
		classified[it.ID] = true
		relevant := r.Status == mlapi.RankRanked
		if err := saveEnrichmentWith(ctx, tx, it.ID, r.Enrichment, relevant); err != nil {
			return st, err
		}
		if relevant {
			if it.storyID == 0 {
				it.storyID, err = p.legacyStory(ctx, tx, *it, r.DuplicateOf)
				if err != nil {
					return st, err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE news SET status='matched', story_id=$2, claimed_at=NULL, last_error=NULL WHERE id=$1`, it.ID, it.storyID); err != nil {
				return st, err
			}
			st.Ranked++
		} else {
			st.Irrelevant++
		}
		if it.storyID != 0 {
			affected = append(affected, it.storyID)
		}
	}
	slices.Sort(affected)
	affected = slices.Compact(affected)
	if len(affected) > 0 {
		// Lock stories before rebuilding: assigning another publication to one updates the story row,
		// so the regular queue cannot replace its representative midway through this transaction.
		locked, err := tx.Query(ctx, `SELECT id FROM stories WHERE id=ANY($1) ORDER BY id FOR UPDATE`, affected)
		if err != nil {
			return ReclassifyStats{}, err
		}
		if _, err := pgx.CollectRows(locked, pgx.RowTo[int64]); err != nil {
			return ReclassifyStats{}, err
		}
		relevant, err := legacyStoryPublications(ctx, tx, affected)
		if err != nil {
			return ReclassifyStats{}, err
		}
		// Selected publications already have fresh matches. Re-score every other relevant publication
		// of these stories, including those outside the selected period, without reclassification.
		var remaining []item
		for _, it := range relevant {
			if !classified[it.ID] {
				remaining = append(remaining, it)
			}
		}
		for start := 0; start < len(remaining); start += legacyBatchLimit {
			part, err := p.rank(ctx, remaining[start:min(start+legacyBatchLimit, len(remaining))], profiles)
			if err != nil {
				return ReclassifyStats{}, err
			}
			for id, r := range part {
				if r.Status != mlapi.RankRanked {
					return ReclassifyStats{}, fmt.Errorf("rebuild story feed: unexpected status %q for news %d", r.Status, id)
				}
				results[id] = r
			}
		}
		if err := clearStoryFeed(ctx, tx, affected); err != nil {
			return ReclassifyStats{}, err
		}
		known := companyIDs(profiles)
		for _, it := range relevant {
			n, err := saveMatches(ctx, tx, it.ID, it.storyID, results[it.ID].Matches, known)
			if err != nil {
				return ReclassifyStats{}, err
			}
			st.FeedItems += n
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ReclassifyStats{}, err
	}
	st.Taken = len(items)
	return st, nil
}

func requireGenerativeResult(r mlapi.RankResult) error {
	e := r.Enrichment
	if (r.Status != mlapi.RankRanked && r.Status != mlapi.RankIrrelevant) ||
		strings.TrimSpace(e.Model) == "" || strings.TrimSpace(e.PromptVersion) == "" ||
		nonGenerativeModel.MatchString(e.Model) || nonGenerativeModel.MatchString(e.PromptVersion) ||
		strings.Contains(strings.ToLower(e.PromptVersion), "budget") ||
		strings.Contains(strings.ToLower(e.PromptVersion), "llm_error") {
		return fmt.Errorf("classification is not a generative result (status=%s model=%s prompt=%s); batch unchanged", r.Status, e.Model, e.PromptVersion)
	}
	if e.Relevant != (r.Status == mlapi.RankRanked) {
		return errors.New("classification status disagrees with relevance; batch unchanged")
	}
	return nil
}

func scanLegacyNews(row pgx.CollectableRow) (item, error) {
	var it item
	err := row.Scan(&it.ID, &it.Title, &it.Summary, &it.Body, &it.Source, &it.PublishedAt, &it.Trust, &it.storyID)
	return it, err
}

func legacyStoryPublications(ctx context.Context, tx pgx.Tx, stories []int64) ([]item, error) {
	rows, err := tx.Query(ctx, `
		SELECT n.id, n.title, coalesce(n.summary, ''), coalesce(n.body, ''), n.source_id,
			coalesce(n.published_at, n.fetched_at), s.trust::float8, n.story_id, to_jsonb(e)
		FROM news n JOIN sources s ON s.id=n.source_id JOIN news_enrichment e ON e.news_id=n.id
		WHERE n.story_id=ANY($1) AND n.status='matched' AND e.relevant ORDER BY n.id`, stories)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (item, error) {
		var it item
		var raw []byte
		if err := row.Scan(&it.ID, &it.Title, &it.Summary, &it.Body, &it.Source, &it.PublishedAt, &it.Trust, &it.storyID, &raw); err != nil {
			return it, err
		}
		var enrichment mlapi.Enrichment
		if err := json.Unmarshal(raw, &enrichment); err != nil {
			return it, err
		}
		it.Enrichment = &enrichment
		return it, nil
	})
}

// legacyStory is only used for previously skipped news without a story. Already assigned news never
// moves. A duplicate target must be a matched publication within the same temporal window as usual.
func (p *Pipeline) legacyStory(ctx context.Context, tx pgx.Tx, it item, duplicate int64) (int64, error) {
	var story int64
	if duplicate != 0 && duplicate != it.ID {
		err := tx.QueryRow(ctx, `SELECT story_id FROM news WHERE id=$1 AND story_id IS NOT NULL AND status='matched'
			AND abs(extract(epoch FROM coalesce(published_at, fetched_at)-$2::timestamptz)) <= $3`, duplicate, it.PublishedAt, p.cfg.StoryWindow.Seconds()).Scan(&story)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	if story == 0 {
		err := tx.QueryRow(ctx, `INSERT INTO stories (title, first_seen_at, last_seen_at) VALUES ($1,$2,$2) RETURNING id`, it.Title, it.PublishedAt).Scan(&story)
		return story, err
	}
	_, err := tx.Exec(ctx, `UPDATE stories SET last_seen_at=greatest(last_seen_at,$2) WHERE id=$1`, story, it.PublishedAt)
	return story, err
}
