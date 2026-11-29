package jobs

import (
	"context"
	"testing"

	"github.com/larueli/biblisann/internal/db"
	"github.com/larueli/biblisann/internal/dbtest"
)

func TestExclusiveJobLock(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	held, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback(ctx) }()
	if _, err := held.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "biblisann.job.cover_check"); err != nil {
		t.Fatal(err)
	}
	called := false
	gate := db.NewAdvisoryGate(pool)
	if err := runExclusive(ctx, pool, gate, "cover_check", func(context.Context) error { called = true; return nil }); err == nil || called {
		t.Fatalf("overlap not deferred: called=%v error=%v", called, err)
	}
	if err := held.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := runExclusive(ctx, pool, gate, "cover_check", func(context.Context) error { called = true; return nil }); err != nil || !called {
		t.Fatalf("unlocked run: called=%v error=%v", called, err)
	}
}

func TestCoverCheckSharesMaintenanceLock(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	held, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback(ctx) }()
	if _, err := held.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", MaintenanceLockKey); err != nil {
		t.Fatal(err)
	}
	called := false
	w := coverCheckWorker{pool: pool, gate: &gateRef{gate: db.NewAdvisoryGate(pool)}, check: func(context.Context) error { called = true; return nil }}
	if err := w.Work(ctx, nil); err == nil || called {
		t.Fatalf("cover repair ran during maintenance: called=%v error=%v", called, err)
	}
	if err := held.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(ctx, nil); err != nil || !called {
		t.Fatalf("cover repair did not run after maintenance: called=%v error=%v", called, err)
	}
}
