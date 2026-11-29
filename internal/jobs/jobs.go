// Package jobs runs background work on a PostgreSQL queue (River): loan reminders,
// notification delivery and housekeeping. Jobs are safe to retry.
package jobs

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/db"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/i18n"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/notify"
)

// Migrate applies River's own schema migrations. Call it after the application migrations.
// River serializes concurrent callers itself; the advisory lock only keeps replicas calm.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("jobs: acquire: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext('biblisann.river.migrate'))"); err != nil {
		return fmt.Errorf("jobs: lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext('biblisann.river.migrate'))")
	}()
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("jobs: migrator: %w", err)
	}
	if _, err := m.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("jobs: migrate: %w", err)
	}
	return nil
}

// ReminderArgs triggers a scan of open loans.
type ReminderArgs struct{}

// Kind implements river.JobArgs.
func (ReminderArgs) Kind() string { return "loan_reminders" }

// NotifyArgs delivers one message to a user's channels.
type NotifyArgs struct {
	UserID uuid.UUID  `json:"user_id"`
	LoanID *uuid.UUID `json:"loan_id,omitempty"`
	Event  string     `json:"event"`
	Title  string     `json:"title"`
	Body   string     `json:"body"`
}

// Kind implements river.JobArgs.
func (NotifyArgs) Kind() string { return "notify" }

// HardcoverArgs refreshes ratings from Hardcover for the works that are due.
type HardcoverArgs struct{}

// Kind implements river.JobArgs.
func (HardcoverArgs) Kind() string { return "hardcover_sync" }

// Syncer refreshes external ratings within a request budget (see hardcover.Service.Sync).
type Syncer interface {
	Sync(ctx context.Context, budget int) (processed int, retryAfter time.Duration, err error)
}

// UserSyncArgs synchronizes the users whose Hardcover link is due.
type UserSyncArgs struct{}

// Kind implements river.JobArgs.
func (UserSyncArgs) Kind() string { return "hardcover_user_sync" }

// UserSyncer runs the per-user Hardcover synchronization (see hcsync.Service).
type UserSyncer interface {
	DueUsers(ctx context.Context, limit int) ([]uuid.UUID, error)
	SyncUserForJob(ctx context.Context, userID uuid.UUID) error
}

// MetadataRefreshArgs asks the providers again about books they did not know. Without fields it is
// the weekly run over the whole instance; administrators start narrower or wider runs on demand.
type MetadataRefreshArgs struct {
	LibraryID    *uuid.UUID `json:"library_id,omitempty"`
	IncludeKnown bool       `json:"include_known,omitempty"`
	IgnoreWait   bool       `json:"ignore_wait,omitempty"`
}

// Kind implements river.JobArgs.
func (MetadataRefreshArgs) Kind() string { return "metadata_refresh" }

// MetadataRefresher refreshes catalog editions in batches (catalog.Service).
type MetadataRefresher interface {
	RefreshBatch(ctx context.Context, sc catalog.RefreshScope, pause time.Duration) (catalog.RefreshReport, error)
}

// MaintenanceArgs removes expired sessions and old idempotency keys.
type MaintenanceArgs struct{}

// Kind implements river.JobArgs.
func (MaintenanceArgs) Kind() string { return "maintenance" }

// MaintenanceLockKey coordinates cleanup with cover repair and the gc command.
const MaintenanceLockKey = "biblisann.job.maintenance"

// CoverCheckArgs looks for covers whose files are missing from the cover storage.
type CoverCheckArgs struct{}

// Kind implements river.JobArgs.
func (CoverCheckArgs) Kind() string { return "cover_check" }

// Reminder classifies an open loan against today's date.
type Reminder struct {
	Kind   string // due_soon, due_today, overdue
	Bucket int    // overdue repeats every 7 days
}

// Classify returns the reminder due for a loan, if any.
func Classify(today, due time.Time) (Reminder, bool) {
	days := int(due.Sub(today).Hours() / 24)
	switch {
	case days == 1:
		return Reminder{"due_soon", 0}, true
	case days == 0:
		return Reminder{"due_today", 0}, true
	case days < 0:
		return Reminder{"overdue", (-days - 1) / 7}, true
	}
	return Reminder{}, false
}

// Client wraps the River client.
type Client struct {
	c         *river.Client[pgx.Tx]
	pool      *pgxpool.Pool
	available map[string]bool
	gate      *gateRef
}

type gateRef struct{ gate *db.AdvisoryGate }

// New builds the client with its workers and periodic jobs. Call Start to begin processing.
func New(pool *pgxpool.Pool, d *notify.Dispatcher, log *slog.Logger, purge func(context.Context) error, hc Syncer, us UserSyncer, mr MetadataRefresher, coverCheck func(context.Context) error) (*Client, error) {
	workers := river.NewWorkers()
	gate := &gateRef{gate: db.NewAdvisoryGate(pool)}
	q := dbsqlc.New(pool)
	access := library.NewService(pool)
	river.AddWorker(workers, &reminderWorker{pool: pool, gate: gate, q: q, access: access})
	river.AddWorker(workers, &notifyWorker{d: d, q: q, access: access})
	river.AddWorker(workers, &maintenanceWorker{pool: pool, gate: gate, purge: purge, q: q})
	periodic := []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return ReminderArgs{}, nil
		}, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(6*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return MaintenanceArgs{}, nil
		}, nil),
	}
	if hc != nil {
		river.AddWorker(workers, &hardcoverWorker{pool: pool, gate: gate, s: hc, log: log})
		// Unique: a long run is never doubled by the next tick.
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(10*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return HardcoverArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 9 * time.Minute}}
		}, &river.PeriodicJobOpts{RunOnStart: true}))
	}
	if us != nil {
		river.AddWorker(workers, &userSyncWorker{s: us, log: log})
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(5*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return UserSyncArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 4 * time.Minute}}
		}, &river.PeriodicJobOpts{RunOnStart: true}))
	}
	if mr != nil {
		river.AddWorker(workers, &metadataRefreshWorker{pool: pool, gate: gate, r: mr, log: log})
		// Weekly: books no provider knew get another chance (a provider may have learned them since).
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(7*24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return MetadataRefreshArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 6 * 24 * time.Hour}}
		}, nil))
	}
	if coverCheck != nil {
		river.AddWorker(workers, &coverCheckWorker{pool: pool, gate: gate, check: coverCheck})
		// Weekly: a missing file is not urgent, but it should not stay unnoticed.
		periodic = append(periodic, river.NewPeriodicJob(river.PeriodicInterval(7*24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return CoverCheckArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 6 * 24 * time.Hour}}
		}, nil))
	}
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:       map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 4}},
		Workers:      workers,
		Logger:       log,
		PeriodicJobs: periodic,
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: client: %w", err)
	}
	return &Client{c: c, pool: pool, gate: gate, available: map[string]bool{
		ReminderArgs{}.Kind(): true, MaintenanceArgs{}.Kind(): true,
		HardcoverArgs{}.Kind(): hc != nil, UserSyncArgs{}.Kind(): us != nil,
		MetadataRefreshArgs{}.Kind(): mr != nil, CoverCheckArgs{}.Kind(): coverCheck != nil,
	}}, nil
}

// SetAdvisoryGate shares lock capacity with other services; call before Start.
func (c *Client) SetAdvisoryGate(gate *db.AdvisoryGate) { c.gate.gate = gate }

// Start begins processing in the background.
func (c *Client) Start(ctx context.Context) error { return c.c.Start(ctx) }

// Stop waits for running jobs to finish (bounded by ctx).
func (c *Client) Stop(ctx context.Context) error { return c.c.Stop(ctx) }

// Periodic describes a scheduled job that an instance administrator can start.
type Periodic struct {
	Kind      string
	Available bool
}

// ErrUnknownPeriodic means the job is not available for manual execution.
var ErrUnknownPeriodic = errors.New("jobs: unknown or unavailable periodic job")

// ErrIdempotencyConflict means the same key was used for a different request.
var ErrIdempotencyConflict = errors.New("jobs: idempotency key reused with a different request")

// FailedNotification identifies a discarded notification without exposing its contents.
type FailedNotification struct {
	ID          int64
	AttemptedAt *time.Time
}

// FailedNotifications lists at most 50 discarded notification deliveries.
func (c *Client) FailedNotifications(ctx context.Context) ([]FailedNotification, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	rows, err := c.c.JobList(ctx, river.NewJobListParams().Kinds(NotifyArgs{}.Kind()).States(rivertype.JobStateDiscarded).First(50))
	if err != nil {
		return nil, fmt.Errorf("jobs: list failed notifications: %w", err)
	}
	out := make([]FailedNotification, 0, len(rows.Jobs))
	for _, row := range rows.Jobs {
		out = append(out, FailedNotification{ID: row.ID, AttemptedAt: row.AttemptedAt})
	}
	return out, nil
}

// RetryNotification retries one discarded notification; completed and other job kinds are rejected.
func (c *Client) RetryNotification(ctx context.Context, id int64, key string) error {
	if err := requireAdmin(ctx); err != nil {
		return err
	}
	if id <= 0 || len(key) < 8 || len(key) > 128 {
		return ErrUnknownPeriodic
	}
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("jobs: begin retry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", p.UserID.String()+key); err != nil {
		return fmt.Errorf("jobs: lock idempotency key: %w", err)
	}
	q := dbsqlc.New(tx)
	hash := sha256.Sum256([]byte(fmt.Sprintf("admin-retry-notification|%d", id)))
	prev, err := q.GetIdempotency(ctx, dbsqlc.GetIdempotencyParams{UserID: p.UserID, Key: key})
	if err == nil {
		if string(prev.RequestHash) != string(hash[:]) {
			return ErrIdempotencyConflict
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("jobs: lookup idempotency: %w", err)
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", fmt.Sprintf("biblisann.notification.retry.%d", id)); err != nil {
		return fmt.Errorf("jobs: lock retry: %w", err)
	}
	job, err := c.c.JobGetTx(ctx, tx, id)
	if errors.Is(err, rivertype.ErrNotFound) {
		return ErrUnknownPeriodic
	}
	if err != nil {
		return fmt.Errorf("jobs: get notification: %w", err)
	}
	if job.Kind != (NotifyArgs{}).Kind() || job.State != rivertype.JobStateDiscarded {
		return ErrUnknownPeriodic
	}
	if _, err := c.c.JobRetryTx(ctx, tx, id); err != nil {
		return fmt.Errorf("jobs: retry notification: %w", err)
	}
	if err := q.PutIdempotency(ctx, dbsqlc.PutIdempotencyParams{UserID: p.UserID, Key: key, RequestHash: hash[:], ResponseStatus: 202, ResponseBody: []byte(`{}`)}); err != nil {
		return fmt.Errorf("jobs: record idempotency: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("jobs: commit retry: %w", err)
	}
	return nil
}

func requireAdmin(ctx context.Context) error {
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	if !p.IsAdmin || p.Via != "session" {
		return authz.ErrNotFound
	}
	return nil
}

// PeriodicJobs lists the supported periodic jobs and whether their workers are configured.
func (c *Client) PeriodicJobs(ctx context.Context) ([]Periodic, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	kinds := []string{ReminderArgs{}.Kind(), MaintenanceArgs{}.Kind(), HardcoverArgs{}.Kind(), UserSyncArgs{}.Kind(), MetadataRefreshArgs{}.Kind(), CoverCheckArgs{}.Kind()}
	out := make([]Periodic, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, Periodic{Kind: kind, Available: c.available[kind]})
	}
	return out, nil
}

// EnqueuePeriodic starts a supported periodic job. An identical request within ten minutes is
// coalesced. Jobs with per-event arguments such as notifications cannot be created this way.
func (c *Client) EnqueuePeriodic(ctx context.Context, kind, key string) error {
	if err := requireAdmin(ctx); err != nil {
		return err
	}
	if !c.available[kind] {
		return ErrUnknownPeriodic
	}
	if len(key) < 8 || len(key) > 128 {
		return errors.New("jobs: invalid idempotency key")
	}
	var a river.JobArgs
	switch kind {
	case (ReminderArgs{}).Kind():
		a = ReminderArgs{}
	case (MaintenanceArgs{}).Kind():
		a = MaintenanceArgs{}
	case (HardcoverArgs{}).Kind():
		a = HardcoverArgs{}
	case (UserSyncArgs{}).Kind():
		a = UserSyncArgs{}
	case (MetadataRefreshArgs{}).Kind():
		a = MetadataRefreshArgs{}
	case (CoverCheckArgs{}).Kind():
		a = CoverCheckArgs{}
	default:
		return ErrUnknownPeriodic
	}
	p, err := authz.From(ctx)
	if err != nil {
		return err
	}
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("jobs: begin enqueue: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", p.UserID.String()+key); err != nil {
		return fmt.Errorf("jobs: lock idempotency key: %w", err)
	}
	q := dbsqlc.New(tx)
	hash := sha256.Sum256([]byte("admin-job|" + kind))
	prev, err := q.GetIdempotency(ctx, dbsqlc.GetIdempotencyParams{UserID: p.UserID, Key: key})
	if err == nil {
		if string(prev.RequestHash) != string(hash[:]) {
			return ErrIdempotencyConflict
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("jobs: lookup idempotency: %w", err)
	}
	_, err = c.c.InsertTx(ctx, tx, a, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 10 * time.Minute}})
	if err != nil {
		return fmt.Errorf("jobs: enqueue periodic job: %w", err)
	}
	if err := q.PutIdempotency(ctx, dbsqlc.PutIdempotencyParams{UserID: p.UserID, Key: key, RequestHash: hash[:], ResponseStatus: 202, ResponseBody: []byte(`{}`)}); err != nil {
		return fmt.Errorf("jobs: record idempotency: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("jobs: commit enqueue: %w", err)
	}
	return nil
}

// EnqueueMetadataRefresh starts a metadata refresh in the background (administrator action). The
// same request twice within ten minutes is one job.
func (c *Client) EnqueueMetadataRefresh(ctx context.Context, a MetadataRefreshArgs) error {
	_, err := c.c.Insert(ctx, a, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 10 * time.Minute}})
	return err
}

// Notify enqueues a notification inside an existing transaction.
func (c *Client) Notify(ctx context.Context, tx pgx.Tx, a NotifyArgs) error {
	_, err := c.c.InsertTx(ctx, tx, a, nil)
	return err
}

type notifyWorker struct {
	river.WorkerDefaults[NotifyArgs]
	d      *notify.Dispatcher
	q      *dbsqlc.Queries
	access *library.Service
}

func (w *notifyWorker) Work(ctx context.Context, job *river.Job[NotifyArgs]) error {
	a := job.Args
	if strings.HasPrefix(a.Event, "loan.") {
		// Old queued notifications have no loan ID and cannot be re-authorized safely.
		if a.LoanID == nil {
			return nil
		}
		allowed, err := reminderAllowed(ctx, w.q, w.access, a.UserID, *a.LoanID)
		if err != nil || !allowed {
			return err
		}
	}
	return w.d.Deliver(ctx, a.UserID, notify.Message{Event: a.Event, Title: a.Title, Body: a.Body})
}

// reminderAllowed checks current account and loan permissions, including group/profile grants.
func reminderAllowed(ctx context.Context, q *dbsqlc.Queries, access *library.Service, userID, loanID uuid.UUID) (bool, error) {
	u, err := q.GetUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if u.DisabledAt != nil {
		return false, nil
	}
	l, err := q.GetLoan(ctx, loanID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if l.OwnerID != userID || l.ReturnedOn != nil {
		return false, nil
	}
	ctx = authz.With(ctx, &authz.Principal{UserID: userID})
	_, err = access.RequirePerm(ctx, q, l.LibraryID, authz.PermLoan)
	if errors.Is(err, authz.ErrForbidden) || errors.Is(err, authz.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

type maintenanceWorker struct {
	river.WorkerDefaults[MaintenanceArgs]
	pool  *pgxpool.Pool
	gate  *gateRef
	purge func(context.Context) error
	q     *dbsqlc.Queries
}

func (w *maintenanceWorker) Work(ctx context.Context, _ *river.Job[MaintenanceArgs]) error {
	return runExclusiveKey(ctx, w.pool, w.gate.gate, MaintenanceLockKey, func(runCtx context.Context) error {
		if w.purge != nil {
			if err := w.purge(runCtx); err != nil {
				return err
			}
		}
		_, err := w.q.DeleteOldIdempotency(runCtx)
		return err
	})
}

type reminderWorker struct {
	river.WorkerDefaults[ReminderArgs]
	pool   *pgxpool.Pool
	gate   *gateRef
	q      *dbsqlc.Queries
	access *library.Service
}

func (w *reminderWorker) Work(ctx context.Context, _ *river.Job[ReminderArgs]) error {
	return runExclusive(ctx, w.pool, w.gate.gate, ReminderArgs{}.Kind(), func(runCtx context.Context) error { return w.Run(runCtx, time.Now()) })
}

// Run enqueues reminders for loans due by tomorrow. Marking and enqueueing share a transaction,
// so a loan is never notified twice for the same reminder and never silently skipped.
func (w *reminderWorker) Run(ctx context.Context, now time.Time) error {
	today := now.UTC().Truncate(24 * time.Hour)
	loans, err := w.q.OpenLoansDueBy(ctx, &[]time.Time{today.AddDate(0, 0, 1)}[0])
	if err != nil {
		return fmt.Errorf("jobs: open loans: %w", err)
	}
	client := river.ClientFromContext[pgx.Tx](ctx)
	for _, l := range loans {
		if l.DueOn == nil {
			continue
		}
		r, ok := Classify(today, *l.DueOn)
		if !ok {
			continue
		}
		if err := w.notifyOnce(ctx, client, l, r); err != nil {
			return err
		}
	}
	return nil
}

func (w *reminderWorker) notifyOnce(ctx context.Context, client *river.Client[pgx.Tx], l dbsqlc.OpenLoansDueByRow, r Reminder) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := w.q.WithTx(tx)
	allowed, err := reminderAllowed(ctx, q, w.access, l.OwnerID, l.ID)
	if err != nil || !allowed {
		return err
	}
	sent, err := q.LoanNotificationSent(ctx, dbsqlc.LoanNotificationSentParams{LoanID: l.ID, Kind: r.Kind, Bucket: int32(r.Bucket)})
	if err != nil || sent {
		return err
	}
	if err := q.MarkLoanNotified(ctx, dbsqlc.MarkLoanNotifiedParams{LoanID: l.ID, Kind: r.Kind, Bucket: int32(r.Bucket)}); err != nil {
		return err
	}
	if _, err := client.InsertTx(ctx, tx, Compose(l, r), nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Compose builds the notification for a loan reminder in the owner's language.
func Compose(l dbsqlc.OpenLoansDueByRow, r Reminder) NotifyArgs {
	who := l.Counterparty
	bodyKey := "loan.lent.body"
	if l.Direction == "borrowed" {
		bodyKey = "loan.borrowed.body"
	}
	due := l.DueOn.Format("2006-01-02")
	return NotifyArgs{
		UserID: l.OwnerID,
		LoanID: &l.ID,
		Event:  "loan." + r.Kind,
		Title:  i18n.T(l.OwnerLocale, "loan."+r.Kind+".title", l.Title),
		Body:   i18n.T(l.OwnerLocale, bodyKey, l.Title, who, due),
	}
}

type hardcoverWorker struct {
	river.WorkerDefaults[HardcoverArgs]
	pool *pgxpool.Pool
	gate *gateRef
	s    Syncer
	log  *slog.Logger
}

// Timeout: a run makes up to 50 requests spaced by the rate limit.
func (w *hardcoverWorker) Timeout(*river.Job[HardcoverArgs]) time.Duration { return 10 * time.Minute }

func (w *hardcoverWorker) Work(ctx context.Context, _ *river.Job[HardcoverArgs]) error {
	return runExclusive(ctx, w.pool, w.gate.gate, HardcoverArgs{}.Kind(), func(runCtx context.Context) error {
		n, after, err := w.s.Sync(runCtx, 50)
		if err != nil {
			return err // River retries with backoff
		}
		if n > 0 {
			w.log.InfoContext(ctx, "hardcover ratings refreshed", "works", n)
		}
		if after > 0 {
			w.log.WarnContext(ctx, "hardcover asked to slow down", "retry_after", after.String())
			return river.JobSnooze(after)
		}
		return nil
	})
}

type userSyncWorker struct {
	river.WorkerDefaults[UserSyncArgs]
	s   UserSyncer
	log *slog.Logger
}

func (w *userSyncWorker) Timeout(*river.Job[UserSyncArgs]) time.Duration { return 15 * time.Minute }

// Work syncs a few due users per run; a failing user is recorded on their own link and never
// stops the others.
func (w *userSyncWorker) Work(ctx context.Context, _ *river.Job[UserSyncArgs]) error {
	ids, err := w.s.DueUsers(ctx, 5)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := w.s.SyncUserForJob(ctx, id); err != nil {
			w.log.WarnContext(ctx, "hardcover user sync failed", "user", id.String(), "error", err)
		}
	}
	return nil
}

type metadataRefreshWorker struct {
	river.WorkerDefaults[MetadataRefreshArgs]
	pool *pgxpool.Pool
	gate *gateRef
	r    MetadataRefresher
	log  *slog.Logger
}

func (w *metadataRefreshWorker) Timeout(*river.Job[MetadataRefreshArgs]) time.Duration {
	return 30 * time.Minute
}

// Work refreshes up to a bounded number of editions, one lookup per second, so providers are not
// hammered; what is left waits for the next run.
func (w *metadataRefreshWorker) Work(ctx context.Context, job *river.Job[MetadataRefreshArgs]) error {
	return runExclusive(ctx, w.pool, w.gate.gate, MetadataRefreshArgs{}.Kind(), func(runCtx context.Context) error {
		a := job.Args
		rep, err := w.r.RefreshBatch(runCtx, catalog.RefreshScope{LibraryID: a.LibraryID, IncludeKnown: a.IncludeKnown, IgnoreWait: a.IgnoreWait, Limit: 500}, time.Second)
		if err != nil {
			return err
		}
		w.log.InfoContext(ctx, "metadata refresh", "checked", rep.Checked, "updated", rep.Updated, "not_found", rep.NotFound, "providers_unavailable", rep.Stopped)
		return nil
	})
}

type coverCheckWorker struct {
	river.WorkerDefaults[CoverCheckArgs]
	pool  *pgxpool.Pool
	gate  *gateRef
	check func(context.Context) error
}

func (w *coverCheckWorker) Timeout(*river.Job[CoverCheckArgs]) time.Duration { return 15 * time.Minute }

func (w *coverCheckWorker) Work(ctx context.Context, _ *river.Job[CoverCheckArgs]) error {
	return runExclusiveKey(ctx, w.pool, w.gate.gate, MaintenanceLockKey, func(runCtx context.Context) error { return w.check(runCtx) })
}

// runExclusive prevents a scheduled and manual run from overlapping across replicas.
// Snoozing keeps the queued run available after the current run completes.
func runExclusive(ctx context.Context, pool *pgxpool.Pool, gate *db.AdvisoryGate, kind string, fn func(context.Context) error) error {
	return runExclusiveKey(ctx, pool, gate, "biblisann.job."+kind, fn)
}

func runExclusiveKey(ctx context.Context, pool *pgxpool.Pool, gate *db.AdvisoryGate, key string, fn func(context.Context) error) error {
	err := db.WithAdvisoryLock(ctx, pool, gate, key, fn)
	if errors.Is(err, db.ErrAdvisoryBusy) {
		return river.JobSnooze(time.Minute)
	}
	return err
}
