// Команда collector периодически опрашивает RSS-ленты и обновляет ставку и курсы ЦБ.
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

	"alf/internal/cbr"
	"alf/internal/collector"
	"alf/internal/db"
)

const userAgent = "alf-news-analytics/0.1 (hackathon prototype; RSS reader)"

func main() {
	once := flag.Bool("once", false, "один проход и выход")
	interval := flag.Duration("interval", 10*time.Minute, "период опроса лент")
	maxAge := flag.Duration("max-age", 72*time.Hour, "не загружать записи старше")
	demo := flag.String("demo", cmp.Or(os.Getenv("DEMO_NEWS"), "seed/demo_news.json"), "файл демо-новостей, пусто — не загружать")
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
