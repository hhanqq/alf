// Package prepareddata loads a dated business snapshot into an empty news store.
// It has no ML, HTTP, account, session or chat dependencies and never replaces live data.
package prepareddata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"alf/internal/production"
	"alf/internal/profile"
)

const Format = "alf-prepared-business-v1"
const maxSnapshotBytes = 16 << 20

// CapturedAtSetting — имя записи app_settings с моментом загруженного снимка (RFC3339Nano).
const CapturedAtSetting = "prepared_captured_at"

type Row map[string]json.RawMessage
type ProfileRequirement struct {
	CompanyID   string `json:"company_id"`
	ProfileHash string `json:"profile_hash"`
}
type SourceSnapshot struct {
	Owner     string `json:"owner"`
	CompanyID string `json:"company_id"`
	UserRole  string `json:"user_role"`
	Ref       string `json:"ref"`
	Table     string `json:"table"`
	Key       string `json:"key"`
	SHA256    string `json:"sha256"`
}
type Snapshot struct {
	SchemaVersion    int                  `json:"schema_version"`
	CapturedAt       time.Time            `json:"captured_at"`
	Origin           string               `json:"origin"`
	RequiredProfiles []ProfileRequirement `json:"required_profiles"`
	Contexts         []struct {
		CompanyID string `json:"company_id"`
		UserRole  string `json:"user_role"`
	} `json:"contexts"`
	Tables  map[string][]Row `json:"tables"`
	Sources []SourceSnapshot `json:"source_snapshots"`
}
type Manifest struct {
	Format          string         `json:"format"`
	CapturedAt      time.Time      `json:"captured_at"`
	SnapshotFile    string         `json:"snapshot_file"`
	SnapshotSHA256  string         `json:"snapshot_sha256"`
	SnapshotBytes   int            `json:"snapshot_bytes"`
	Counts          map[string]int `json:"counts"`
	SourceSnapshots int            `json:"source_snapshots"`
}
type Bundle struct {
	Manifest Manifest
	Snapshot Snapshot
}
type Result struct {
	Skipped bool           `json:"skipped"`
	Reason  string         `json:"reason,omitempty"`
	Counts  map[string]int `json:"counts,omitempty"`
	// Rebound — компании, чей профиль пересчитан после снимка: разборы и оценки привязаны к текущему profile_hash.
	Rebound []string `json:"rebound,omitempty"`
}

type tableSpec struct {
	name, columns, keys string
	identity, auxiliary bool
}

// Version 1 is the original bundled snapshot. PostgreSQL supplies defaults
// for publisher fields that did not exist when it was captured.
func (t tableSpec) snapshotColumns(version int) string {
	if version == 2 {
		switch t.name {
		case "sources":
			return t.columns + ",html_card,headline_only"
		case "news":
			return t.columns + ",publisher_url"
		}
	}
	return t.columns
}

var tables = []tableSpec{
	{"sources", "id,name,url,kind,trust,enabled", "id", false, false},
	{"analytics_docs", "id,title,published_on,topic,factors,file_name,pages,stale", "id", false, true},
	{"analytics_chunks", "id,doc_id,page,kind,origin,content", "id", true, true},
	{"bank_forecasts", "id,indicator,period,value,unit,doc_id,page,note", "id", true, true},
	{"market_data", "indicator,date,value,source", "indicator,date", false, true},
	{"stories", "id,title,first_seen_at,last_seen_at", "id", true, false},
	{"news", "id,source_id,guid,url,title,summary,body,published_at,fetched_at,title_simhash,story_id,status,content_scope,site,content_origin,content_status,content_reason,content_url,content_fetched_at,content_truncated", "id", true, false},
	{"news_enrichment", "news_id,relevant,event_type,okved_sections,okved_divisions,entities,countries,currencies,commodities,factors,key_facts,importance,model,prompt_version,created_at,markets,impact", "news_id", false, false},
	{"feed_items", "company_id,user_role,story_id,news_id,score,score_breakdown,created_at", "company_id,user_role,story_id", false, false},
	{"insights", "id,company_id,user_role,story_id,profile_hash,payload,validation,model,prompt_version,created_at,news_content_hash", "id", true, false},
	{"impact_assessments", "company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload,created_at", "company_id,user_role,profile_hash,story_id,prompt_version", false, false},
	{"news_card_previews", "news_id,content_hash,max_chars,prompt_version,status,summary,source_snapshot,output,attempt,created_at,updated_at", "news_id,content_hash,max_chars,prompt_version", false, false},
}
var emptyTables = []string{"news", "stories", "news_enrichment", "feed_items", "insights", "impact_assessments", "news_card_previews"}

func value(row Row, key string) string {
	var s string
	if json.Unmarshal(row[key], &s) == nil {
		return s
	}
	return string(row[key])
}
func digest(raw []byte) (string, error) {
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return "", err
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return "", err
	}
	sum := sha256.Sum256(bytes.TrimSuffix(out.Bytes(), []byte("\n")))
	return hex.EncodeToString(sum[:]), nil
}
func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("%s exceeds size limit", filepath.Base(path))
	}
	return raw, nil
}

// Read checks file integrity, the table allowlist, genuine model metadata and closed references.
func Read(manifestPath string) (*Bundle, error) {
	raw, err := readLimited(manifestPath, 64<<10)
	if err != nil {
		return nil, err
	}
	var b Bundle
	if err = json.Unmarshal(raw, &b.Manifest); err != nil {
		return nil, err
	}
	m := b.Manifest
	if m.Format != Format || m.SnapshotFile == "" || filepath.Base(m.SnapshotFile) != m.SnapshotFile {
		return nil, errors.New("unsupported prepared manifest")
	}
	raw, err = readLimited(filepath.Join(filepath.Dir(manifestPath), m.SnapshotFile), maxSnapshotBytes)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != m.SnapshotSHA256 || len(raw) != m.SnapshotBytes {
		return nil, errors.New("prepared snapshot checksum/size mismatch")
	}
	if err = json.Unmarshal(raw, &b.Snapshot); err != nil {
		return nil, err
	}
	if err = b.Validate(); err != nil {
		return nil, err
	}
	return &b, nil
}

func (b *Bundle) Validate() error {
	s, m := b.Snapshot, b.Manifest
	if (s.SchemaVersion != 1 && s.SchemaVersion != 2) || s.CapturedAt.IsZero() || !s.CapturedAt.Equal(m.CapturedAt) || len(s.Tables) != len(tables) || len(m.Counts) != len(tables) {
		return errors.New("invalid prepared snapshot structure")
	}
	if len(s.RequiredProfiles) == 0 || len(s.Contexts) == 0 || len(s.Sources) != m.SourceSnapshots {
		return errors.New("missing prepared context/evidence")
	}
	index := map[string]map[string]Row{}
	for _, spec := range tables {
		rows, ok := s.Tables[spec.name]
		if !ok || len(rows) != m.Counts[spec.name] {
			return fmt.Errorf("invalid table count %s", spec.name)
		}
		cols := strings.Split(spec.snapshotColumns(s.SchemaVersion), ",")
		seen := map[string]bool{}
		index[spec.name] = map[string]Row{}
		for _, row := range rows {
			if len(row) != len(cols) {
				return fmt.Errorf("unexpected columns in %s", spec.name)
			}
			for key := range row {
				if !slices.Contains(cols, key) {
					return fmt.Errorf("forbidden column %s.%s", spec.name, key)
				}
			}
			var parts []string
			for _, k := range strings.Split(spec.keys, ",") {
				parts = append(parts, value(row, k))
			}
			key := strings.Join(parts, "|")
			if key == "" || seen[key] {
				return fmt.Errorf("empty/duplicate key in %s", spec.name)
			}
			seen[key] = true
			index[spec.name][key] = row
			if spec.name == "sources" && (value(row, "id") == "demo" || value(row, "id") == "manual") {
				return errors.New("synthetic/private source in snapshot")
			}
			if spec.name == "news" && (value(row, "source_id") == "demo" || value(row, "source_id") == "manual" || !(strings.HasPrefix(value(row, "url"), "https://") || strings.HasPrefix(value(row, "url"), "http://")) || value(row, "content_origin") == "user") {
				return errors.New("synthetic/private news in snapshot")
			}
			if slices.Contains([]string{"insights", "impact_assessments", "news_enrichment"}, spec.name) && !production.ModelAllowed(value(row, "model")) {
				return fmt.Errorf("non-real model in %s", spec.name)
			}
		}
	}
	profiles := map[string]ProfileRequirement{}
	for _, p := range s.RequiredProfiles {
		if p.CompanyID == "" || p.ProfileHash == "" {
			return errors.New("invalid profile requirement")
		}
		profiles[p.CompanyID] = p
	}
	sources := map[string]SourceSnapshot{}
	for _, src := range s.Sources {
		key := src.Owner + "|" + src.Ref
		if _, ok := sources[key]; ok {
			return errors.New("duplicate evidence snapshot")
		}
		sources[key] = src
		var raw []byte
		if src.Table == "company_profiles" {
			p, ok := profiles[src.Key]
			if !ok || p.CompanyID != src.CompanyID {
				return errors.New("unknown profile evidence")
			}
			raw, _ = json.Marshal(p)
		} else {
			row, ok := index[src.Table][src.Key]
			if !ok {
				return fmt.Errorf("missing evidence %s %s", src.Table, src.Key)
			}
			raw, _ = json.Marshal(row)
		}
		hash, err := digest(raw)
		if err != nil || hash != src.SHA256 {
			return fmt.Errorf("evidence checksum mismatch %s %s", src.Owner, src.Ref)
		}
	}
	for _, name := range []string{"insights", "impact_assessments"} {
		for _, row := range s.Tables[name] {
			company, role := value(row, "company_id"), value(row, "user_role")
			if profiles[company].ProfileHash != value(row, "profile_hash") {
				return errors.New("insight/profile mismatch")
			}
			owner := "insight:" + value(row, "id")
			if name == "impact_assessments" {
				owner = "assessment:" + company + ":" + role + ":" + value(row, "story_id")
			}
			var payload any
			if err := json.Unmarshal(row["payload"], &payload); err != nil {
				return err
			}
			for _, ref := range claimRefs(payload) {
				src, ok := sources[owner+"|"+ref]
				if !ok || src.CompanyID != company || src.UserRole != role {
					return fmt.Errorf("unresolved/cross-scope source %s %s", owner, ref)
				}
			}
		}
	}
	return nil
}
func claimRefs(v any) []string {
	var out []string
	switch v := v.(type) {
	case map[string]any:
		for k, w := range v {
			if k == "sources" {
				if a, ok := w.([]any); ok {
					for _, ref := range a {
						if text, ok := ref.(string); ok {
							out = append(out, text)
						}
					}
				}
			} else {
				out = append(out, claimRefs(w)...)
			}
		}
	case []any:
		for _, w := range v {
			out = append(out, claimRefs(w)...)
		}
	}
	return out
}

// Import is all-or-nothing. Any existing news store is skipped without touching profiles,
// accounts, caches, source configuration or sequences. Different auxiliary IDs are rejected.
func Import(ctx context.Context, pool *pgxpool.Pool, b *Bundle) (Result, error) {
	if err := b.Validate(); err != nil {
		return Result{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('alf:prepared-business-v1',0))`); err != nil {
		return Result{}, err
	}
	for _, name := range emptyTables {
		if _, err = tx.Exec(ctx, "LOCK TABLE "+pgx.Identifier{name}.Sanitize()+" IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return Result{}, fmt.Errorf("required prepared schema %s: %w", name, err)
		}
		var nonempty bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM "+pgx.Identifier{name}.Sanitize()+" LIMIT 1)").Scan(&nonempty); err != nil {
			return Result{}, err
		}
		if nonempty {
			return Result{Skipped: true, Reason: "existing news store: " + name + " is not empty"}, nil
		}
	}
	// Профиль, пересчитанный новой версией кода (например, другая таблица валют стран), меняет profile_hash,
	// хотя данные кейса те же: сохранённые результаты привязываются к текущему профилю, иначе демо осталось бы пустым.
	// Ссылки результатов на признаки профиля по-прежнему проверяются ниже.
	result := Result{Counts: map[string]int{}}
	rebind := map[string]string{}
	for _, required := range b.Snapshot.RequiredProfiles {
		var hash string
		var raw []byte
		if err = tx.QueryRow(ctx, `SELECT profile_hash,features FROM company_profiles WHERE company_id=$1 FOR SHARE`, required.CompanyID).Scan(&hash, &raw); err != nil {
			return Result{}, fmt.Errorf("run case importer/profiler first for %s: %w", required.CompanyID, err)
		}
		if hash != required.ProfileHash {
			rebind[required.CompanyID] = hash
			result.Rebound = append(result.Rebound, required.CompanyID)
		}
		var features profile.Features
		if err = json.Unmarshal(raw, &features); err != nil {
			return Result{}, err
		}
		for _, src := range b.Snapshot.Sources {
			if src.CompanyID == required.CompanyID && !profileRefAllowed(src.Ref, features) {
				return Result{}, fmt.Errorf("profile evidence unavailable: %s %s", required.CompanyID, src.Ref)
			}
		}
	}
	for _, spec := range tables {
		rows := b.Snapshot.Tables[spec.name]
		if len(rebind) > 0 && strings.Contains(","+spec.columns+",", ",profile_hash,") {
			rows = rebound(rows, rebind)
		}
		if len(rows) == 0 {
			continue
		}
		table := pgx.Identifier{spec.name}.Sanitize()
		columns := quotedColumns(spec.snapshotColumns(b.Snapshot.SchemaVersion))
		raw, _ := json.Marshal(rows)
		if spec.auxiliary {
			if _, err = tx.Exec(ctx, "LOCK TABLE "+table+" IN SHARE ROW EXCLUSIVE MODE"); err != nil {
				return Result{}, err
			}
			var nonempty bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM "+table+" LIMIT 1)").Scan(&nonempty); err != nil {
				return Result{}, err
			}
			if nonempty {
				query := "WITH wanted AS (SELECT " + columns + " FROM jsonb_populate_recordset(NULL::" + table + ",$1::jsonb)) SELECT EXISTS((SELECT " + columns + " FROM " + table + " EXCEPT SELECT * FROM wanted) UNION ALL (SELECT * FROM wanted EXCEPT SELECT " + columns + " FROM " + table + "))"
				var mismatch bool
				if err = tx.QueryRow(ctx, query, string(raw)).Scan(&mismatch); err != nil {
					return Result{}, err
				}
				if mismatch {
					return Result{}, fmt.Errorf("existing %s differs from prepared IDs/content; nothing imported", spec.name)
				}
				continue
			}
		}
		override := ""
		if spec.identity {
			override = " OVERRIDING SYSTEM VALUE"
		}
		conflict := ""
		if spec.name == "sources" {
			conflict = " ON CONFLICT(id) DO NOTHING"
		}
		query := "INSERT INTO " + table + " (" + columns + ")" + override + " SELECT " + columns + " FROM jsonb_populate_recordset(NULL::" + table + ",$1::jsonb)" + conflict
		tag, e := tx.Exec(ctx, query, string(raw))
		if e != nil {
			return Result{}, fmt.Errorf("import %s: %w", spec.name, e)
		}
		result.Counts[spec.name] = int(tag.RowsAffected())
		if spec.identity {
			if err = advanceSequence(ctx, tx, spec.name); err != nil {
				return Result{}, err
			}
		}
	}
	// Момент снимка: режим сохранённых материалов считает его текущим временем.
	if _, err = tx.Exec(ctx, `INSERT INTO app_settings (name, value) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		CapturedAtSetting, b.Manifest.CapturedAt.UTC().Format(time.RFC3339Nano)); err != nil {
		return Result{}, fmt.Errorf("save captured_at: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return result, nil
}
func quotedColumns(csv string) string {
	cols := strings.Split(csv, ",")
	for i, c := range cols {
		cols[i] = pgx.Identifier{c}.Sanitize()
	}
	return strings.Join(cols, ",")
}
func advanceSequence(ctx context.Context, tx pgx.Tx, table string) error {
	var sequence string
	if err := tx.QueryRow(ctx, `SELECT pg_get_serial_sequence($1,'id')`, table).Scan(&sequence); err != nil {
		return err
	}
	parts := strings.Split(sequence, ".")
	seq := pgx.Identifier(parts).Sanitize()
	_, err := tx.Exec(ctx, "SELECT setval($1::regclass,GREATEST((SELECT max(id) FROM "+pgx.Identifier{table}.Sanitize()+"),(SELECT last_value FROM "+seq+")),true)", sequence)
	return err
}
func profileRefAllowed(ref string, f profile.Features) bool {
	switch {
	case strings.HasPrefix(ref, "counterparty:"):
		id := strings.TrimPrefix(ref, "counterparty:")
		for _, cp := range append(slices.Clone(f.PaymentRecipients), f.PaymentSenders...) {
			if cp.ID == id {
				return true
			}
		}
		return false
	case strings.HasPrefix(ref, "feature:exposure."):
		factor := strings.TrimPrefix(ref, "feature:exposure.")
		for _, e := range f.Exposures {
			if e.Factor == factor {
				return true
			}
		}
		return false
	case ref == "feature:fts_countries":
		return len(f.FTSCountries) > 0
	case strings.HasPrefix(ref, "feature:"):
		return slices.Contains([]string{"feature:profile", "feature:okved", "feature:products"}, ref)
	default:
		return true
	}
}

// rebound — копия строк с profile_hash текущего профиля для компаний из rebind.
func rebound(rows []Row, rebind map[string]string) []Row {
	out := make([]Row, len(rows))
	for i, row := range rows {
		hash, ok := rebind[value(row, "company_id")]
		if !ok {
			out[i] = row
			continue
		}
		raw, _ := json.Marshal(hash)
		copied := maps.Clone(row)
		copied["profile_hash"] = raw
		out[i] = copied
	}
	return out
}
