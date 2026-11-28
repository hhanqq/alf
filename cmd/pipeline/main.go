// Команда pipeline обрабатывает очередь новостей: отправляет пачки в ML (/v1/rank) и пишет сюжеты и персональную ленту.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alf/internal/backgroundwork"
	"alf/internal/db"
	"alf/internal/mlapi"
	"alf/internal/pipeline"

	"github.com/jackc/pgx/v5/pgxpool"
)

type options struct {
	once, rescoreOnly bool
	idle, rescore     time.Duration
	reclassifyLegacy  time.Duration
	reclassifyLimit   int
}

func parseOptions(args []string) (options, error) {
	var opts options
	flags := flag.NewFlagSet("pipeline", flag.ContinueOnError)
	flags.BoolVar(&opts.once, "once", false, "обработать очередь и выйти")
	flags.DurationVar(&opts.idle, "idle", 20*time.Second, "пауза, когда очередь пуста")
	flags.DurationVar(&opts.rescore, "rescore", 7*24*time.Hour, "при старте пересчитать ленту сюжетов с новостями за период (0 — не пересчитывать)")
	flags.BoolVar(&opts.rescoreOnly, "rescore-only", false, "только пересчитать готовую разметку и выйти; нужен явный положительный -rescore, очередь не обрабатывается")
	flags.DurationVar(&opts.reclassifyLegacy, "reclassify-legacy", 0, "явно повторно разметить старые stub/prefilter RSS за период и выйти; нужен положительный -reclassify-limit")
	flags.IntVar(&opts.reclassifyLimit, "reclassify-limit", 0, "максимум legacy-новостей для повторной разметки; только с -reclassify-legacy")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	var explicitRescore, explicitLegacy, explicitLimit bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "rescore" {
			explicitRescore = true
		}
		if f.Name == "reclassify-legacy" {
			explicitLegacy = true
		}
		if f.Name == "reclassify-limit" {
			explicitLimit = true
		}
	})
	if opts.rescoreOnly && (!explicitRescore || opts.rescore <= 0) {
		return opts, errors.New("-rescore-only requires an explicit positive -rescore interval, e.g. -rescore 168h")
	}
	if explicitLegacy || explicitLimit {
		if !explicitLegacy || !explicitLimit || opts.reclassifyLegacy <= 0 || opts.reclassifyLimit <= 0 {
			return opts, errors.New("legacy reclassification requires explicit positive -reclassify-legacy and -reclassify-limit")
		}
		if opts.rescoreOnly || (explicitRescore && opts.rescore > 0) {
			return opts, errors.New("legacy reclassification cannot be combined with rescore")
		}
	}
	if flags.NArg() != 0 {
		return opts, errors.New("unexpected positional arguments")
	}
	return opts, nil
}

func main() {
	opts, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		slog.Error("pipeline flags", "err", err)
		os.Exit(2)
	}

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
	run := execute
	if !opts.once && !opts.rescoreOnly && opts.reclassifyLegacy == 0 {
		run = func(ctx context.Context, p pipelineRunner, opts options, log *slog.Logger) error {
			return executeBackground(ctx, pool, p, opts, log)
		}
	}
	if err := run(ctx, p, opts, log); err != nil {
		log.Error("pipeline failed", "err", err)
		os.Exit(1)
	}
}

type pipelineRunner interface {
	Rescore(context.Context, time.Duration) (int, error)
	RunOnce(context.Context) (pipeline.Stats, error)
	ReclassifyLegacy(context.Context, time.Duration, int) (pipeline.ReclassifyStats, error)
}

func executeBackground(ctx context.Context, pool *pgxpool.Pool, p pipelineRunner, opts options, log *slog.Logger) error {
	for ctx.Err() == nil {
		readCtx, cancelRead := context.WithTimeout(ctx, backgroundwork.CheckInterval)
		state, err := backgroundwork.Read(readCtx, pool)
		cancelRead()
		if err != nil && ctx.Err() == nil {
			log.Warn("read background work setting", "err", err)
		}
		if err == nil && state.Enabled {
			workCtx, cancel := backgroundwork.Watch(ctx, pool, state.Revision)
			if workCtx.Err() == nil {
				err = execute(workCtx, p, opts, log)
				// Perform the startup rescore at most once per process, even across pauses.
				opts.rescore = 0
			}
			cancel()
			if err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(backgroundwork.CheckInterval):
		}
	}
	return nil
}

func execute(ctx context.Context, p pipelineRunner, opts options, log *slog.Logger) error {
	if opts.reclassifyLegacy > 0 {
		st, err := p.ReclassifyLegacy(ctx, opts.reclassifyLegacy, opts.reclassifyLimit)
		log.Info("legacy reclassification", "taken", st.Taken, "ranked", st.Ranked, "irrelevant", st.Irrelevant,
			"feed_items", st.FeedItems, "batches", st.Batches)
		return err
	}
	if opts.rescore > 0 {
		n, err := p.Rescore(ctx, opts.rescore)
		if err != nil {
			log.Error("rescore", "err", err)
		} else {
			log.Info("feed rescored", "feed_items", n)
		}
		if opts.rescoreOnly {
			return err
		}
	}
	if opts.rescoreOnly {
		return errors.New("-rescore-only requires a positive -rescore interval")
	}

	for ctx.Err() == nil {
		st, err := p.RunOnce(ctx)
		if err != nil {
			log.Error("pipeline pass", "err", err)
		}
		if st.Taken > 0 {
			log.Info("pipeline pass", "taken", st.Taken, "prefiltered", st.Prefiltered, "irrelevant", st.Irrelevant,
				"matched", st.Matched, "feed_items", st.FeedItems, "failed", st.Failed)
		}
		if st.Taken == 0 || err != nil {
			if opts.once {
				return nil
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(opts.idle):
			}
		}
	}
	return nil
}
