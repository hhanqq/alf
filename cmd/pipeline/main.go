// Команда pipeline обрабатывает очередь новостей: отправляет пачки в ML (/v1/rank) и пишет сюжеты и персональную ленту.
package main

import (
	"cmp"
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alf/internal/db"
	"alf/internal/mlapi"
	"alf/internal/pipeline"
)

func main() {
	once := flag.Bool("once", false, "обработать очередь и выйти")
	idle := flag.Duration("idle", 20*time.Second, "пауза, когда очередь пуста")
	rescore := flag.Duration("rescore", 7*24*time.Hour, "при старте пересчитать ленту сюжетов с новостями за период (0 — не пересчитывать)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()

	mlTimeouts, err := mlapi.TimeoutsFromEnv()
	if err != nil {
		log.Warn("ml timeouts", "err", err)
	}

	pool, err := db.Open(ctx)
	if err != nil {
		log.Error("open db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	p := pipeline.New(pipeline.DefaultConfig(), pool,
		mlapi.NewClient(cmp.Or(os.Getenv("ML_URL"), "http://localhost:8090"), mlTimeouts), log)

	if *rescore > 0 {
		n, err := p.Rescore(ctx, *rescore)
		if err != nil {
			log.Error("rescore", "err", err)
		} else {
			log.Info("feed rescored", "feed_items", n)
		}
	}

	for {
		st, err := p.RunOnce(ctx)
		if err != nil {
			log.Error("pipeline pass", "err", err)
		}
		if st.Taken > 0 {
			log.Info("pipeline pass", "taken", st.Taken, "prefiltered", st.Prefiltered, "irrelevant", st.Irrelevant,
				"matched", st.Matched, "feed_items", st.FeedItems, "failed", st.Failed)
		}
		if st.Taken == 0 || err != nil {
			if *once {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(*idle):
			}
		}
	}
}
