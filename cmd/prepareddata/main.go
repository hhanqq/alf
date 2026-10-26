// prepareddata verifies/imports the bundled genuine fallback dataset. No models or external calls.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"alf/internal/db"
	"alf/internal/prepareddata"
)

func main() {
	manifest := flag.String("manifest", "seed/prepared/manifest.json", "prepared business manifest")
	check := flag.Bool("check", false, "verify files/references only, without database or models")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	bundle, err := prepareddata.Read(*manifest)
	if err != nil {
		slog.Error("prepared data invalid", "err", err)
		os.Exit(1)
	}
	if *check {
		slog.Info("prepared data verified", "captured_at", bundle.Manifest.CapturedAt, "counts", bundle.Manifest.Counts)
		return
	}
	pool, err := db.Open(ctx)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	result, err := prepareddata.Import(ctx, pool, bundle)
	if err != nil {
		slog.Error("prepared import refused", "err", err)
		os.Exit(1)
	}
	raw, _ := json.Marshal(result)
	slog.Info("prepared data", "result", string(raw), "captured_at", bundle.Manifest.CapturedAt)
}
