// Команда migrate применяет миграции БД: migrate [up|down|status|reset|version].
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"alf/migrations"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("DATABASE_URL is not set")
		os.Exit(1)
	}

	command, args := "up", []string(nil)
	if len(os.Args) > 1 {
		command, args = os.Args[1], os.Args[2:]
	}

	if err := migrations.Run(ctx, dsn, command, args...); err != nil {
		slog.Error("migrate failed", "command", command, "err", err)
		os.Exit(1)
	}
}
