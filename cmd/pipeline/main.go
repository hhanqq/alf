// Команда pipeline обрабатывает очередь новостей: разметка, сюжеты, персональная лента.
package main

import (
	"cmp"
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"alf/internal/db"
	"alf/internal/embed"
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

	pool, err := db.Open(ctx)
	if err != nil {
		log.Error("open db", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	cfg := pipeline.DefaultConfig()
	if v, err := strconv.ParseFloat(os.Getenv("PREFILTER_MIN"), 64); err == nil {
		cfg.PrefilterMin = v
	}
	p := pipeline.New(cfg, pool,
		embed.New(cmp.Or(os.Getenv("EMBEDDINGS_URL"), "http://localhost:8081")),
		mlapi.NewClient(cmp.Or(os.Getenv("ML_URL"), "http://localhost:8090")),
		log)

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
