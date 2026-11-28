// Package backgroundwork coordinates automatic ML work between the API and pipeline.
package backgroundwork

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const CheckInterval = time.Second

type State struct {
	Enabled  bool  `json:"enabled"`
	Revision int64 `json:"revision"`
}

func Read(ctx context.Context, db *pgxpool.Pool) (State, error) {
	var state State
	err := db.QueryRow(ctx, "SELECT enabled, revision FROM background_work WHERE singleton").
		Scan(&state.Enabled, &state.Revision)
	return state, err
}

func Set(ctx context.Context, db *pgxpool.Pool, enabled bool) (State, error) {
	var state State
	err := db.QueryRow(ctx, `UPDATE background_work SET enabled=$1,
		revision=revision+CASE WHEN enabled<>$1 THEN 1 ELSE 0 END
		WHERE singleton RETURNING enabled, revision`, enabled).Scan(&state.Enabled, &state.Revision)
	return state, err
}

// Watch cancels a job when it is no longer authorized by the same enabled revision.
// An unavailable setting also stops automatic work.
func Watch(parent context.Context, db *pgxpool.Pool, revision int64) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	check := func() bool {
		readCtx, stop := context.WithTimeout(ctx, CheckInterval)
		defer stop()
		state, err := Read(readCtx, db)
		return err == nil && state.Enabled && state.Revision == revision
	}
	if !check() {
		cancel()
		return ctx, cancel
	}
	go func() {
		ticker := time.NewTicker(CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !check() {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}
