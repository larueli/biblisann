package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/larueli/biblisann/internal/db"
	"github.com/larueli/biblisann/internal/dbtest"
)

func TestAdvisoryLockLossCancelsWork(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := db.WithAdvisoryLock(ctx, pool, db.NewAdvisoryGate(pool), "biblisann.test.lock-loss", func(workCtx context.Context) error {
		var pid int
		if err := pool.QueryRow(ctx, "SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND pid <> pg_backend_pid() LIMIT 1").Scan(&pid); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
			return err
		}
		<-workCtx.Done()
		return workCtx.Err()
	})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lock loss should stop work: %v", err)
	}
}
