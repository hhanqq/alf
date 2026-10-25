package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SourceSpec is the reviewed RSS manifest. Topics/roles in JSON describe coverage;
// company applicability and ranking still come from the ML pipeline.
type SourceSpec struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	URL         string  `json:"url"`
	Kind        string  `json:"kind"`
	Trust       float64 `json:"trust"`
	Enabled     bool    `json:"enabled"`
	ContentMode string  `json:"content_mode"`
}

func LoadSources(path string) ([]SourceSpec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Sources []SourceSpec `json:"sources"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("sources manifest: %w", err)
	}
	if len(cfg.Sources) == 0 {
		return nil, fmt.Errorf("sources manifest is empty")
	}
	ids, urls := map[string]bool{}, map[string]bool{}
	for _, s := range cfg.Sources {
		if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Name) == "" || !webLink(s.URL) || (s.Kind != "" && s.Kind != "rss") ||
			math.IsNaN(s.Trust) || math.IsInf(s.Trust, 0) || s.Trust <= 0 || s.Trust > 1.2 || ids[s.ID] || urls[s.URL] ||
			(s.ContentMode != "" && s.ContentMode != "lead_only" && s.ContentMode != "rss_export") {
			return nil, fmt.Errorf("invalid or duplicated RSS source %q", s.ID)
		}
		ids[s.ID], urls[s.URL] = true, true
	}
	return cfg.Sources, nil
}

// SyncSources changes only source configuration, never publications or insights.
// A changed URL invalidates old HTTP validators; an unchanged feed keeps them.
func SyncSources(ctx context.Context, pool *pgxpool.Pool, path string) (int, error) {
	entries, err := LoadSources(path)
	if err != nil {
		return 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, s := range entries {
		_, err = tx.Exec(ctx, `INSERT INTO sources(id,name,url,kind,trust,enabled) VALUES($1,$2,$3,'rss',$4,$5)
    ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,kind='rss',trust=EXCLUDED.trust,enabled=EXCLUDED.enabled,
    etag=CASE WHEN sources.url=EXCLUDED.url THEN sources.etag ELSE NULL END,
    last_modified=CASE WHEN sources.url=EXCLUDED.url THEN sources.last_modified ELSE NULL END,
    last_error=CASE WHEN sources.url=EXCLUDED.url THEN sources.last_error ELSE NULL END,
    url=EXCLUDED.url`, s.ID, s.Name, s.URL, s.Trust, s.Enabled)
		if err != nil {
			return 0, fmt.Errorf("sync source %s: %w", s.ID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(entries), nil
}

func (c *Collector) SetSourcePolicies(entries []SourceSpec) {
	c.policies = map[string]string{}
	for _, s := range entries {
		c.policies[s.ID] = s.ContentMode
	}
}

func firstParagraph(value string) string {
	value = strings.TrimSpace(value)
	// Keep at most the first RSS-export paragraph, including when the feed also
	// provides a full content:encoded article. It is not fetched from the website.
	lower := strings.ToLower(value)
	for _, sep := range []string{"</p>", "<br", "\n\n"} {
		if i := strings.Index(lower, sep); i >= 0 {
			value = value[:i]
			lower = lower[:i]
		}
	}
	return value
}
