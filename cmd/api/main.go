// Команда api — HTTP API интерфейса, Tool API для агента ML и раздача демо-интерфейса.
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"alf/internal/api"
	"alf/internal/db"
	"alf/internal/mlapi"
	"alf/internal/websearch"
	"alf/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()

	secret := os.Getenv("APP_SECRET")
	if secret == "" {
		log.Warn("APP_SECRET is not set, using a random secret: sessions reset on restart")
		secret = rand.Text()
	}
	port := cmp.Or(os.Getenv("PORT"), "8080")
	// Tool API — на отдельном порту, который не публикуется наружу: к нему обращается только ML.
	internalPort := cmp.Or(os.Getenv("INTERNAL_PORT"), "8079")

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

	srv := api.New(api.Config{
		PublicDemoSnapshotAt: os.Getenv("PUBLIC_DEMO_SNAPSHOT_AT"),
		Email:                api.EmailConfig{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), From: os.Getenv("SMTP_FROM"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD")},
		Telegram: api.TelegramConfig{
			Token:         os.Getenv("TELEGRAM_BOT_TOKEN"),
			Username:      os.Getenv("TELEGRAM_BOT_USERNAME"),
			WebhookSecret: os.Getenv("TELEGRAM_WEBHOOK_SECRET"),
			MiniAppURL:    os.Getenv("TELEGRAM_MINI_APP_URL"),
		},
		IgnoreStubCache: true,
		Secret:          secret,
		ToolsBaseURL:    cmp.Or(os.Getenv("TOOLS_BASE_URL"), "http://localhost:"+internalPort+"/internal/tools"),
		Web:             webSearch(log),
		ContentFetch:    websearch.NewFetcher(webUserAgent),
	}, pool,
		mlapi.NewClient(cmp.Or(os.Getenv("ML_URL"), "http://localhost:8090"), mlTimeouts),
		webFS(), log)
	if n, err := srv.RecoverRuns(ctx); err != nil {
		log.Warn("recover runs", "err", err)
	} else if n > 0 {
		log.Info("runs interrupted by restart closed", "runs", n)
	}

	servers := []*http.Server{
		{Addr: ":" + port, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second},
		{Addr: ":" + internalPort, Handler: srv.ToolsHandler(), ReadHeaderTimeout: 10 * time.Second},
	}
	var (
		wg     sync.WaitGroup
		failed = make(chan error, len(servers))
	)
	wg.Go(func() { srv.RunTelegram(ctx) })
	wg.Go(func() { srv.RunEmail(ctx) })
	for _, hs := range servers {
		wg.Go(func() {
			log.Info("api listening", "addr", hs.Addr)
			if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				failed <- err
				stop()
			}
		})
	}
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Close(shutdown)
	for _, hs := range servers {
		hs.Shutdown(shutdown) //nolint:errcheck
	}
	wg.Wait()
	select {
	case err := <-failed:
		log.Error("serve", "err", err)
		os.Exit(1)
	default:
	}
}

// webFS — встроенный интерфейс; WEB_DIR отдаёт файлы с диска для разработки без пересборки.
func webFS() fs.FS {
	if dir := os.Getenv("WEB_DIR"); dir != "" {
		return os.DirFS(dir)
	}
	return web.FS()
}

// webSearch — веб-поиск по запросу пользователя через SearXNG (WEB_SEARCH_URL). Без адреса поиск идёт
// только по подключённым публикациям, и интерфейс сообщает об этом (search_scope: corpus).
func webSearch(log *slog.Logger) websearch.Web {
	base := os.Getenv("WEB_SEARCH_URL")
	if base == "" {
		log.Info("WEB_SEARCH_URL is not set: research searches the connected corpus only")
		return websearch.Web{}
	}
	provider, err := websearch.NewSearXNG(base)
	if err != nil {
		log.Warn("web search disabled", "err", err)
		return websearch.Web{}
	}
	// 0 — предел по умолчанию (websearch.Web.DailyLimit).
	var daily int
	if raw := os.Getenv("WEB_SEARCH_DAILY_LIMIT"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			daily = n
		} else {
			log.Warn("WEB_SEARCH_DAILY_LIMIT: want a positive integer, using default", "value", raw, "default", websearch.DefaultDailyLimit)
		}
	}
	return websearch.Web{Search: provider, Fetch: websearch.NewFetcher(webUserAgent), DailyLimit: daily}
}

// webUserAgent — честный User-Agent при загрузке страниц, выбранных в веб-поиске.
const webUserAgent = "alf-news-analytics/0.1 (hackathon prototype; fetches pages found by user search)"
