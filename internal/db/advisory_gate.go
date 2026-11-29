package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvisoryGate limits long-lived advisory-lock transactions, reserving pool connections for work.
type AdvisoryGate struct{ slots chan struct{} }

// Validate requires at least one lock slot in addition to the two reserved connections.
func (g *AdvisoryGate) Validate() error {
	if cap(g.slots) == 0 {
		return errors.New("database pool must allow at least three connections for background jobs")
	}
	return nil
}

// NewAdvisoryGate reserves two connections for application work and limits held locks.
func NewAdvisoryGate(pool *pgxpool.Pool) *AdvisoryGate {
	n := int(pool.Config().MaxConns) - 2
	if n < 0 {
		n = 0
	}
	return &AdvisoryGate{slots: make(chan struct{}, n)}
}

// Acquire reserves capacity without waiting indefinitely; callers may retry later.
func (g *AdvisoryGate) Acquire(ctx context.Context) error {
	if err := g.Validate(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case g.slots <- struct{}{}:
		return nil
	default:
		return errors.New("background advisory lock capacity exhausted")
	}
}

// Release frees a previously acquired slot.
func (g *AdvisoryGate) Release() { <-g.slots }
