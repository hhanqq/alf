// Команда collector периодически опрашивает источники новостей и обновляет ставку и курсы ЦБ.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alf/internal/cbr"
	"alf/internal/collector"
	"alf/internal/db"
)

const userAgent = "alf-news-analytics/0.1 (hackathon prototype; RSS reader)"

func main() {
	once := flag.Bool("once", false, "один проход и выход")
	interval := flag.Duration("interval", 10*time.Minute, "период опроса источников")
	maxAge := flag.Duration("max-age", 7*24*time.Hour, "не загружать записи старше")
	sourcesPath := flag.String("sources", "seed/news_sources.json", "проверенный реестр источников; пусто — использовать конфигурацию БД")
	demo := flag.String("demo", os.Getenv("DEMO_NEWS"), "явный файл тестовых новостей; по умолчанию отключён")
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

	c := collector.New(pool, userAgent, *maxAge, log)
	market := cbr.New(userAgent)
	if *sourcesPath != "" {
		count, err := collector.SyncSources(ctx, pool, *sourcesPath)
		if err != nil {
			log.Error("sync publisher sources", "err", err)
			os.Exit(1)
		}
		entries, err := collector.LoadSources(*sourcesPath)
		if err != nil {
			log.Error("load RSS policies", "err", err)
			os.Exit(1)
		}
		c.SetSourcePolicies(entries)
		log.Info("source manifest loaded", "sources", count)
	}

	if *demo != "" {
		n, err := c.LoadDemo(ctx, *demo)
		if err != nil {
			log.Error("load demo news", "err", err)
		} else {
			log.Info("demo news loaded", "added", n)
		}
	}

	for {
		start := time.Now()
		n, err := c.RunOnce(ctx)
		if err != nil {
			log.Error("collect", "err", err)
		}
		points, err := c.SyncMarket(ctx, market, 120)
		if err != nil {
			log.Warn("market data", "err", err)
		}
		log.Info("collect pass done", "news_added", n, "market_points", points, "took", time.Since(start).Round(time.Millisecond))

		if *once {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(*interval):
		}
	}
}
