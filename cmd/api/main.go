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

	ignoreStubCache, _ := strconv.ParseBool(os.Getenv("ML_IGNORE_STUB_CACHE"))
	srv := api.New(api.Config{
		IgnoreStubCache: ignoreStubCache,
		Secret:          secret,
		ToolsBaseURL:    cmp.Or(os.Getenv("TOOLS_BASE_URL"), "http://localhost:"+internalPort+"/internal/tools"),
	}, pool,
		mlapi.NewClient(cmp.Or(os.Getenv("ML_URL"), "http://localhost:8090"), mlTimeouts),
		webFS(), log)

	servers := []*http.Server{
		{Addr: ":" + port, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second},
		{Addr: ":" + internalPort, Handler: srv.ToolsHandler(), ReadHeaderTimeout: 10 * time.Second},
	}
	var (
		wg     sync.WaitGroup
		failed = make(chan error, len(servers))
	)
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
