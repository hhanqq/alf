package prepareddata

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"alf/internal/analytics"
	"alf/internal/dbtest"
	"alf/internal/importer"
	"alf/internal/profile"
)

func bundled(t *testing.T) *Bundle {
	t.Helper()
	b, err := Read(filepath.Join("..", "..", "seed", "prepared", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func clone(t *testing.T, b *Bundle) *Bundle {
	t.Helper()
	raw, _ := json.Marshal(b)
	var out Bundle
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}
func TestBundledIntegrityAndClosedReferences(t *testing.T) {
	b := bundled(t)
	if len(b.Snapshot.RequiredProfiles) != 5 || len(b.Snapshot.Contexts) != 20 {
		t.Fatal("expected five existing case companies and twenty role contexts")
	}
	if len(b.Snapshot.Tables["insights"]) == 0 || len(b.Snapshot.Tables["feed_items"]) != 400 {
		t.Fatal("missing prepared real material")
	}
	for _, forbidden := range []string{"users", "sessions", "agent_runs", "agent_steps", "conversations", "llm_usage", "news_collections"} {
		if _, ok := b.Snapshot.Tables[forbidden]; ok {
			t.Fatalf("private/technical table exported: %s", forbidden)
		}
	}
}
func TestRejectsSyntheticAndUnresolvedOutput(t *testing.T) {
	for _, kind := range []string{"stub", "news", "refs", "table"} {
		t.Run(kind, func(t *testing.T) {
			b := clone(t, bundled(t))
			switch kind {
			case "stub":
				b.Snapshot.Tables["insights"][0]["model"] = json.RawMessage(`"rules-stub"`)
			case "news":
				b.Snapshot.Tables["news"][0]["source_id"] = json.RawMessage(`"demo"`)
			case "refs":
				var payload map[string]any
				_ = json.Unmarshal(b.Snapshot.Tables["insights"][0]["payload"], &payload)
				payload["what_happened"] = []any{map[string]any{"sources": []string{"news:999999999"}}}
				b.Snapshot.Tables["insights"][0]["payload"], _ = json.Marshal(payload)
			case "table":
				b.Snapshot.Tables["users"] = []Row{}
			}
			if b.Validate() == nil {
				t.Fatal("invalid snapshot accepted")
			}
		})
	}
}
func TestChecksumFailureSpendsNothingAndNeedsNoDatabase(t *testing.T) {
	directory := t.TempDir()
	manifestPath := filepath.Join("..", "..", "seed", "prepared", "manifest.json")
	raw, _ := os.ReadFile(manifestPath)
	_ = os.WriteFile(filepath.Join(directory, "manifest.json"), raw, 0600)
	raw, _ = os.ReadFile(filepath.Join(filepath.Dir(manifestPath), "snapshot.json"))
	raw = append(raw, ' ')
	_ = os.WriteFile(filepath.Join(directory, "snapshot.json"), raw, 0600)
	if _, err := Read(filepath.Join(directory, "manifest.json")); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("expected checksum rejection: %v", err)
	}
}

// One isolated cold database proves deterministic case-profile compatibility, transactional
// refusal, genuine cached output without any model/vector service, IDs and safe repetition.
func TestImportColdWithoutModels(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("ML_URL", "http://127.0.0.1:1")
	t.Setenv("EMBEDDINGS_URL", "http://127.0.0.1:1")
	t.Setenv("QDRANT_URL", "http://127.0.0.1:1")
	b := bundled(t)
	ctx := t.Context()
	pool := dbtest.Pool(t)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = importer.Run(ctx, conn.Conn(), filepath.Join("..", "..", "data"), false, slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn.Release()
	if err != nil {
		t.Fatal(err)
	}
	builder := profile.NewBuilder(pool)
	for _, required := range b.Snapshot.RequiredProfiles {
		features, err := builder.Build(ctx, required.CompanyID)
		if err != nil {
			t.Fatal(err)
		}
		hash := profile.Hash(features)
		if hash != required.ProfileHash {
			t.Fatalf("existing deterministic profiler differs for %s: got %s, snapshot %s", required.CompanyID, hash, required.ProfileHash)
		}
		raw, _ := json.Marshal(features)
		_, err = pool.Exec(ctx, `INSERT INTO company_profiles(company_id,features,profile_text,profile_hash) VALUES($1,$2,$3,$4)`, required.CompanyID, raw, profile.Text(features), hash)
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first := b.Snapshot.RequiredProfiles[0]
	if _, err = pool.Exec(ctx, `UPDATE company_profiles SET profile_hash='different' WHERE company_id=$1`, first.CompanyID); err != nil {
		t.Fatal(err)
	}
	if _, err = Import(ctx, pool, b); err == nil || !strings.Contains(err.Error(), "profile_hash") {
		t.Fatalf("expected hash refusal: %v", err)
	}
	if count("news") != 0 {
		t.Fatal("profile mismatch wrote news")
	}
	if _, err = pool.Exec(ctx, `UPDATE company_profiles SET profile_hash=$2 WHERE company_id=$1`, first.CompanyID, first.ProfileHash); err != nil {
		t.Fatal(err)
	}
	// A conflicting existing analytics ID must roll back even sources inserted earlier.
	doc := b.Snapshot.Tables["analytics_docs"][0]
	var factors []string
	_ = json.Unmarshal(doc["factors"], &factors)
	_, err = pool.Exec(ctx, `INSERT INTO analytics_docs(id,title,published_on,topic,factors,file_name,pages) VALUES($1,'different',$2::date,$3,$4,$5,1)`, value(doc, "id"), value(doc, "published_on"), value(doc, "topic"), factors, value(doc, "file_name"))
	if err != nil {
		t.Fatal(err)
	}
	sourcesBefore := count("sources")
	if _, err = Import(ctx, pool, b); err == nil || !strings.Contains(err.Error(), "analytics_docs") {
		t.Fatalf("expected exact-ID collision rejection: %v", err)
	}
	if count("news") != 0 || count("sources") != sourcesBefore {
		t.Fatal("conflict was not atomic")
	}
	if _, err = pool.Exec(ctx, `DELETE FROM analytics_docs`); err != nil {
		t.Fatal(err)
	}
	result, err := Import(ctx, pool, b)
	if err != nil {
		t.Fatal(err)
	}
	if result.Skipped {
		t.Fatal(result.Reason)
	}
	for name, rows := range b.Snapshot.Tables {
		if name != "sources" && count(name) != len(rows) {
			t.Fatalf("%s count mismatch", name)
		}
	}
	for _, table := range []string{"users", "agent_runs", "agent_steps", "llm_usage", "conversations", "news_collections"} {
		if count(table) != 0 {
			t.Fatalf("import created private/LLM records: %s", table)
		}
	}
	var nulled int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM insights WHERE agent_run_id IS NULL`).Scan(&nulled); err != nil || nulled != len(b.Snapshot.Tables["insights"]) {
		t.Fatal("agent traces must not be exported", err)
	}
	// Normal local analytics seeding AFTER prepared import must retain original chunk/forecast IDs.
	root := filepath.Join("..", "..")
	st, err := analytics.Load(ctx, pool, filepath.Join(root, "seed", "analytics.json"), filepath.Join(root, "data", "analytics", "chunks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Chunks != 0 || st.Removed != 0 || st.ForecastsRemoved != 0 {
		t.Fatalf("bundled analytics changed prepared evidence IDs: %+v", st)
	}
	for _, spec := range tables {
		if spec.identity {
			var next, maxID int64
			if err = pool.QueryRow(ctx, "SELECT nextval(pg_get_serial_sequence($1,'id')),max(id) FROM "+spec.name, spec.name).Scan(&next, &maxID); err != nil {
				t.Fatal(err)
			}
			if next <= maxID {
				t.Fatalf("%s sequence not advanced", spec.name)
			}
		}
	}
	// Existing live/cache material is never rewritten on repeated startup.
	var title string
	_ = pool.QueryRow(ctx, `SELECT title FROM news ORDER BY id LIMIT 1`).Scan(&title)
	if _, err = pool.Exec(ctx, `UPDATE news SET title='existing live marker' WHERE id=(SELECT min(id) FROM news)`); err != nil {
		t.Fatal(err)
	}
	again, err := Import(ctx, pool, b)
	if err != nil || !again.Skipped {
		t.Fatalf("repeat import should be read-only no-op: %+v %v", again, err)
	}
	var current string
	_ = pool.QueryRow(ctx, `SELECT title FROM news ORDER BY id LIMIT 1`).Scan(&current)
	if current != "existing live marker" || bytes.Equal([]byte(title), []byte(current)) {
		t.Fatal("existing news overwritten")
	}
}
