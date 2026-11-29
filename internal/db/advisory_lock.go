package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAdvisoryBusy means another process holds the lock or lock capacity is exhausted.
var ErrAdvisoryBusy = errors.New("database advisory lock unavailable")

// WithAdvisoryLock runs work under a cross-replica lock. It monitors the lock connection and
// cancels work if it is lost. The callback must honor its context.
func WithAdvisoryLock(ctx context.Context, pool *pgxpool.Pool, gate *AdvisoryGate, key string, work func(context.Context) error) error {
	if err := gate.Acquire(ctx); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrAdvisoryBusy
	}
	defer gate.Release()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin advisory lock: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	for _, setting := range []string{"SET LOCAL idle_in_transaction_session_timeout = 0", "SET LOCAL transaction_timeout = 0"} {
		if _, err := tx.Exec(ctx, setting); err != nil {
			return fmt.Errorf("configure advisory lock: %w", err)
		}
	}
	var acquired bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))", key).Scan(&acquired); err != nil {
		return fmt.Errorf("acquire advisory lock: %w", err)
	}
	if !acquired {
		return ErrAdvisoryBusy
	}
	workCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workCtx.Done():
				done <- nil
				return
			case <-ticker.C:
				heartbeatCtx, heartbeatCancel := context.WithTimeout(workCtx, 5*time.Second)
				_, err := tx.Exec(heartbeatCtx, "SELECT 1")
				heartbeatCancel()
				if err != nil {
					if workCtx.Err() != nil {
						done <- nil
						return
					}
					done <- err
					cancel()
					return
				}
			}
		}
	}()
	workErr := work(workCtx)
	cancel()
	lockErr := <-done
	if lockErr != nil && ctx.Err() == nil {
		return fmt.Errorf("advisory lock connection lost: %w", lockErr)
	}
	return workErr
}
