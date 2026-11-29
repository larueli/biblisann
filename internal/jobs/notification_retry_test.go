package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/dbtest"
)

func TestRetryDiscardedNotification(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	svc, err := auth.NewService(pool, auth.RegistrationOpen)
	if err != nil {
		t.Fatal(err)
	}
	user, err := svc.Register(ctx, "admin@example.org", "tulips in the garden", "Admin")
	if err != nil {
		t.Fatal(err)
	}
	admin := authz.With(ctx, &authz.Principal{UserID: user.ID, IsAdmin: true, Via: "session"})
	ordinary := authz.With(ctx, &authz.Principal{UserID: user.ID, Via: "session"})
	client, err := New(pool, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := client.c.Insert(ctx, NotifyArgs{UserID: user.ID, Event: "test", Title: "example", Body: "example"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := inserted.Job.ID
	if _, err := pool.Exec(ctx, "UPDATE river_job SET state = 'discarded', finalized_at = now() WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := client.FailedNotifications(ordinary); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("ordinary list: %v", err)
	}
	if err := client.RetryNotification(ordinary, id, "retry-key-0001"); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("ordinary retry: %v", err)
	}
	rows, err := client.FailedNotifications(admin)
	if err != nil || len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("list: %v %v", rows, err)
	}
	if err := client.RetryNotification(admin, id, "retry-key-0001"); err != nil {
		t.Fatal(err)
	}
	if err := client.RetryNotification(admin, id, "retry-key-0001"); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if err := client.RetryNotification(admin, id, "retry-key-0002"); !errors.Is(err, ErrUnknownPeriodic) {
		t.Fatalf("retry twice: %v", err)
	}
	if err := client.EnqueuePeriodic(admin, "maintenance", "retry-key-0001"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("cross-command key: %v", err)
	}
}
