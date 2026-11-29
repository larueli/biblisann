package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/db"
)

func TestAdvisoryGateReservesPoolCapacity(t *testing.T) {
	for _, size := range []int32{1, 2, 3, 4} {
		cfg, err := pgxpool.ParseConfig("postgres://localhost/example")
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = size
		p, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		gate := db.NewAdvisoryGate(p)
		for i := int32(0); i < size-2; i++ {
			if err := gate.Acquire(context.Background()); err != nil {
				t.Fatalf("size %d slot %d: %v", size, i, err)
			}
		}
		if err := gate.Acquire(context.Background()); err == nil {
			t.Fatalf("size %d: did not fail fast", size)
		}
		for i := int32(0); i < size-2; i++ {
			gate.Release()
		}
		p.Close()
	}
}
