// Команда analytics загружает аналитику Альфа-Банка в БД и считает эмбеддинги чанков.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"alf/internal/analytics"
	"alf/internal/db"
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

	st, err := analytics.Load(ctx, pool, *seed, *chunks)
	if err != nil {
		log.Error("load analytics", "err", err)
		os.Exit(1)
	}
	log.Info("analytics loaded", "docs", st.Docs, "forecasts", st.Forecasts,
		"new_chunks", st.Chunks, "removed_chunks", st.Removed, "removed_forecasts", st.ForecastsRemoved)
}
