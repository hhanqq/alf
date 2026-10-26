package collector

import (
	"os"
	"path/filepath"
	"testing"

	"alf/internal/dbtest"
)

func manifestFile(t *testing.T, raw string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadSourcesRejectsInvalidManifest(t *testing.T) {
	for _, raw := range []string{
		`{"sources":[]}`,
		`{"sources":[{"id":"x","name":"X","url":"file:///secret","trust":1}]}`,
		`{"sources":[{"id":"x","name":"X","url":"https://example.com/rss","trust":-1}]}`,
		`{"sources":[{"id":"x","name":"X","url":"https://example.com/rss","trust":1},{"id":"x","name":"X","url":"https://example.com/rss2","trust":1}]}`,
		`{"sources":[{"id":"x","name":"X","url":"https://example.com/rss","trust":1},{"id":"y","name":"Y","url":"https://example.com/rss","trust":1}]}`,
	} {
		if _, err := LoadSources(manifestFile(t, raw)); err == nil {
			t.Fatalf("accepted invalid manifest %s", raw)
		}
	}
}

func TestSourceSyncPreservesHistoryAndResetsChangedFeedValidators(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `UPDATE sources SET etag='old-tag',last_modified='old-date',last_error='old-error' WHERE id='rbc';
  INSERT INTO news(source_id,url,title,published_at) VALUES('rbc','https://example.com/original','Original',now());`); err != nil {
		t.Fatal(err)
	}
	path := manifestFile(t, `{"sources":[{"id":"rbc","name":"RBC","url":"https://example.com/new-feed","trust":1,"enabled":true},{"id":"new-source","name":"New source","url":"https://example.com/rss","trust":1,"enabled":true}]}`)
	n, err := SyncSources(ctx, pool, path)
	if err != nil || n != 2 {
		t.Fatalf("sync=%d err=%v", n, err)
	}
	var history int
	var stale bool
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM news WHERE source_id='rbc'`).Scan(&history); err != nil || history != 1 {
		t.Fatalf("history=%d err=%v", history, err)
	}
	if err := pool.QueryRow(ctx, `SELECT etag IS NOT NULL OR last_modified IS NOT NULL OR last_error IS NOT NULL FROM sources WHERE id='rbc'`).Scan(&stale); err != nil || stale {
		t.Fatalf("stale validators=%v err=%v", stale, err)
	}
	// A repeat must keep conditional GET state for unchanged URLs.
	if _, err := pool.Exec(ctx, `UPDATE sources SET etag='fresh-tag' WHERE id='rbc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncSources(ctx, pool, path); err != nil {
		t.Fatal(err)
	}
	var tag string
	if err := pool.QueryRow(ctx, `SELECT etag FROM sources WHERE id='rbc'`).Scan(&tag); err != nil || tag != "fresh-tag" {
		t.Fatalf("etag=%q err=%v", tag, err)
	}
}
