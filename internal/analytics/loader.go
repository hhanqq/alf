// Package analytics загружает аналитику Альфа-Банка: каталог документов, прогнозы и чанки для поиска.
//
// Источники: seed/analytics.json (каталог, прогнозы, тезисы команды) и необязательный
// data/analytics/chunks.json — распознанный текст сканов от ML в том же формате, что и тезисы.
package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"alf/internal/embed"
)

type Doc struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	PublishedOn string   `json:"published_on"`
	Topic       string   `json:"topic"`
	Factors     []string `json:"factors"`
	FileName    string   `json:"file_name"`
	Pages       int      `json:"pages"`
	Stale       bool     `json:"stale,omitzero"`
}

type Forecast struct {
	Indicator string  `json:"indicator"`
	Period    string  `json:"period"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
	DocID     string  `json:"doc_id"`
	Page      int     `json:"page"`
	Note      string  `json:"note,omitzero"`
}

// Chunk — фрагмент документа. Формат data/analytics/chunks.json от ML.
type Chunk struct {
	DocID   string `json:"doc_id"`
	Page    int    `json:"page"`
	Kind    string `json:"kind,omitzero"` // thesis, text, table, chart
	Content string `json:"content"`
}

type Seed struct {
	Docs      []Doc      `json:"docs"`
	Forecasts []Forecast `json:"forecasts"`
	Theses    []Chunk    `json:"theses"`
}

type Stats struct {
	Docs, Forecasts, Chunks, Embedded, Removed, ForecastsRemoved int
}

// Load синхронизирует БД с seed и chunks. Эмбеддинги считаются только для новых чанков.
func Load(ctx context.Context, db *pgxpool.Pool, emb *embed.Client, seedPath, chunksPath string) (Stats, error) {
	var st Stats
	raw, err := os.ReadFile(seedPath)
	if err != nil {
		return st, err
	}
	var seed Seed
	if err := json.Unmarshal(raw, &seed); err != nil {
		return st, fmt.Errorf("parse %s: %w", seedPath, err)
	}

	type origChunk struct {
		Chunk
		origin string
	}
	var chunks []origChunk
	for _, c := range seed.Theses {
		c.Kind = "thesis"
		chunks = append(chunks, origChunk{c, "digest"})
	}
	if chunksPath != "" {
		raw, err := os.ReadFile(chunksPath)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return st, err
		default:
			var ocr []Chunk
			if err := json.Unmarshal(raw, &ocr); err != nil {
				return st, fmt.Errorf("parse %s: %w", chunksPath, err)
			}
			for _, c := range ocr {
				if c.Kind == "" {
					c.Kind = "text"
				}
				chunks = append(chunks, origChunk{c, "ocr"})
			}
		}
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return st, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	for _, d := range seed.Docs {
		factors := d.Factors
		if factors == nil { // колонка NOT NULL: пустой список, а не NULL
			factors = []string{}
		}
		published, err := time.Parse(time.DateOnly, d.PublishedOn)
		if err != nil {
			return st, fmt.Errorf("doc %s: %w", d.ID, err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO analytics_docs (id, title, published_on, topic, factors, file_name, pages, stale)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, published_on = EXCLUDED.published_on,
				topic = EXCLUDED.topic, factors = EXCLUDED.factors, file_name = EXCLUDED.file_name,
				pages = EXCLUDED.pages, stale = EXCLUDED.stale`,
			d.ID, d.Title, published, d.Topic, factors, d.FileName, d.Pages, d.Stale)
		if err != nil {
			return st, fmt.Errorf("doc %s: %w", d.ID, err)
		}
		st.Docs++
	}

	// Прогнозы обновляются на месте: id остаются прежними, ссылки forecast:<id> в сохранённых разборах не ломаются.
	var indicators, periods, docs []string
	for _, f := range seed.Forecasts {
		_, err := tx.Exec(ctx, `
			INSERT INTO bank_forecasts (indicator, period, value, unit, doc_id, page, note)
			VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''))
			ON CONFLICT (indicator, period, doc_id) DO UPDATE SET value = EXCLUDED.value, unit = EXCLUDED.unit,
				page = EXCLUDED.page, note = EXCLUDED.note`,
			f.Indicator, f.Period, f.Value, f.Unit, f.DocID, f.Page, f.Note)
		if err != nil {
			return st, fmt.Errorf("forecast %s %s: %w", f.Indicator, f.Period, err)
		}
		indicators, periods, docs = append(indicators, f.Indicator), append(periods, f.Period), append(docs, f.DocID)
		st.Forecasts++
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM bank_forecasts f
		WHERE NOT EXISTS (SELECT 1 FROM unnest($1::text[], $2::text[], $3::text[]) AS w (indicator, period, doc_id)
			WHERE w.indicator = f.indicator AND w.period = f.period AND w.doc_id = f.doc_id)`,
		indicators, periods, docs)
	if err != nil {
		return st, fmt.Errorf("delete stale forecasts: %w", err)
	}
	st.ForecastsRemoved = int(tag.RowsAffected())

	// Чанки, которых больше нет во входных файлах, удаляем; новые вставляем без эмбеддинга.
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE want_chunks (doc_id text, md5 text) ON COMMIT DROP`); err != nil {
		return st, err
	}
	for _, c := range chunks {
		tag, err := tx.Exec(ctx, `
			INSERT INTO analytics_chunks (doc_id, page, kind, origin, content) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (doc_id, md5(content)) DO NOTHING`, c.DocID, c.Page, c.Kind, c.origin, c.Content)
		if err != nil {
			return st, fmt.Errorf("chunk %s p%d: %w", c.DocID, c.Page, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO want_chunks VALUES ($1, md5($2))`, c.DocID, c.Content); err != nil {
			return st, err
		}
		st.Chunks += int(tag.RowsAffected())
	}
	tag, err = tx.Exec(ctx, `
		DELETE FROM analytics_chunks c
		WHERE NOT EXISTS (SELECT 1 FROM want_chunks w WHERE w.doc_id = c.doc_id AND w.md5 = md5(c.content))`)
	if err != nil {
		return st, err
	}
	st.Removed = int(tag.RowsAffected())
	if err := tx.Commit(ctx); err != nil {
		return st, err
	}

	rows, err := db.Query(ctx, `
		SELECT c.id, d.title || '. ' || c.content FROM analytics_chunks c JOIN analytics_docs d ON d.id = c.doc_id
		WHERE c.embedding IS NULL ORDER BY c.id`)
	if err != nil {
		return st, err
	}
	var (
		ids   []int64
		texts []string
	)
	for rows.Next() {
		var (
			id   int64
			text string
		)
		if err := rows.Scan(&id, &text); err != nil {
			return st, err
		}
		ids, texts = append(ids, id), append(texts, text)
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	if len(ids) == 0 {
		return st, nil
	}
	vecs, err := emb.Passage(ctx, texts...)
	if err != nil {
		return st, err
	}
	for i, id := range ids {
		if _, err := db.Exec(ctx, `UPDATE analytics_chunks SET embedding = $2 WHERE id = $1`, id, vecs[i]); err != nil {
			return st, err
		}
	}
	st.Embedded = len(ids)
	return st, nil
}
