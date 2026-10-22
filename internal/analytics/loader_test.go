package analytics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"alf/internal/dbtest"
	"alf/internal/embed"
)

// Повторная загрузка обновляет прогнозы на месте: ссылки forecast:<id> в сохранённых разборах остаются верными.
func TestLoadKeepsForecastIDs(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := t.Context()
	emb := embed.New("http://127.0.0.1:1") // чанков нет — эмбеддинги не запрашиваются
	path := filepath.Join(t.TempDir(), "analytics.json")
	load := func(forecasts ...Forecast) Stats {
		t.Helper()
		raw, _ := json.Marshal(Seed{
			Docs:      []Doc{{ID: "keyrate", Title: "Ставка", PublishedOn: "2026-09-11", Topic: "key_rate", Factors: []string{"key_rate"}, FileName: "k.pdf", Pages: 3}},
			Forecasts: forecasts,
		})
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		st, err := Load(ctx, pool, emb, path, "")
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	ids := func() map[string]int64 {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT indicator || '/' || period, id FROM bank_forecasts`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var (
				key string
				id  int64
			)
			if err := rows.Scan(&key, &id); err != nil {
				t.Fatal(err)
			}
			out[key] = id
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	load(
		Forecast{Indicator: "key_rate_eop", Period: "2026", Value: 16, Unit: "pct", DocID: "keyrate", Page: 1},
		Forecast{Indicator: "key_rate_eop", Period: "2027", Value: 13, Unit: "pct", DocID: "keyrate", Page: 1},
	)
	first := ids()

	st := load(
		Forecast{Indicator: "key_rate_eop", Period: "2026", Value: 15.5, Unit: "pct", DocID: "keyrate", Page: 2},
		Forecast{Indicator: "cpi_dec_dec", Period: "2026", Value: 6, Unit: "pct", DocID: "keyrate", Page: 2},
	)
	second := ids()

	if second["key_rate_eop/2026"] != first["key_rate_eop/2026"] {
		t.Errorf("forecast id changed: %d -> %d", first["key_rate_eop/2026"], second["key_rate_eop/2026"])
	}
	if _, ok := second["key_rate_eop/2027"]; ok || len(second) != 2 || st.ForecastsRemoved != 1 {
		t.Errorf("forecasts after reload = %v, removed %d", second, st.ForecastsRemoved)
	}
	var (
		value float64
		page  int
	)
	err := pool.QueryRow(ctx, `SELECT value::float8, page FROM bank_forecasts WHERE id = $1`, second["key_rate_eop/2026"]).Scan(&value, &page)
	if err != nil || value != 15.5 || page != 2 {
		t.Errorf("updated forecast = %v p%d, err %v", value, page, err)
	}
}
