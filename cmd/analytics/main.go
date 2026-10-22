// Команда analytics загружает аналитику Альфа-Банка в БД и считает эмбеддинги чанков.
package main

import (
	"cmp"
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"alf/internal/analytics"
	"alf/internal/db"
	"alf/internal/embed"
)

func main() {
	seed := flag.String("seed", "seed/analytics.json", "каталог, прогнозы и тезисы")
	chunks := flag.String("chunks", "data/analytics/chunks.json", "распознанный текст от ML (необязательно)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()

	pool, err := db.Open(ctx)
	if err != nil {
		log.Error("open db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	emb := embed.New(cmp.Or(os.Getenv("EMBEDDINGS_URL"), "http://localhost:8081"))
	st, err := analytics.Load(ctx, pool, emb, *seed, *chunks)
	if err != nil {
		log.Error("load analytics", "err", err)
		os.Exit(1)
	}
	log.Info("analytics loaded", "docs", st.Docs, "forecasts", st.Forecasts,
		"new_chunks", st.Chunks, "embedded", st.Embedded, "removed_chunks", st.Removed, "removed_forecasts", st.ForecastsRemoved)
}
