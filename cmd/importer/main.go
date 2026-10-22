// Команда importer загружает CSV кейса в Postgres.
package main

import (
	"cmp"
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5"

	"alf/internal/importer"
)

func main() {
	dataDir := flag.String("data", cmp.Or(os.Getenv("DATA_DIR"), "data"), "каталог с CSV кейса")
	force := flag.Bool("force", false, "импортировать, даже если файлы не менялись")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log := slog.Default()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Error("DATABASE_URL is not set")
		os.Exit(1)
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Error("connect to database", "err", err)
		os.Exit(1)
	}
	defer conn.Close(context.Background())

	stats, err := importer.Run(ctx, conn, *dataDir, *force, log)
	if err != nil {
		log.Error("import failed", "err", err)
		os.Exit(1)
	}
	if stats.Skipped {
		return
	}
	log.Info("import done",
		"companies", stats.CompaniesLoaded,
		"large_companies", stats.LargeCompanies,
		"person_links", stats.PersonLinksLoaded,
		"payments", stats.PaymentsLoaded,
		"self_payments", stats.SelfPayments,
		"payments_merged", stats.PaymentsMerged,
		"ambiguous_ids", stats.AmbiguousCompanyIDs,
		"companies_nulled", stats.Companies.Nulled,
		"rejected", stats.Companies.Rejected+stats.PersonLinks.Rejected+stats.Payments.Rejected,
	)
}
