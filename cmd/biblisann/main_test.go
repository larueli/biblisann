package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/larueli/biblisann/internal/auth"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/dbtest"
)

func TestRun(t *testing.T) {
	t.Setenv("BIBLISANN_DATABASE_URL", "")
	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"version", []string{"version"}, 0, ""},
		{"help", []string{"help"}, 0, "usage:"},
		{"unknown", []string{"frobnicate"}, 2, ""},
		{"serve without database fails", []string{"serve"}, 1, ""},
		{"file migration needs distinct backends", []string{"migrate-file-data", "local", "local"}, 1, ""},
		{"legacy migration command removed", []string{"migrate-covers", "local", "s3"}, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := run(context.Background(), tt.args, &out, &errb); got != tt.code {
				t.Fatalf("exit = %d, want %d (stderr %s)", got, tt.code, errb.String())
			}
			if !strings.Contains(out.String(), tt.out) {
				t.Errorf("stdout = %q", out.String())
			}
		})
	}
}

func TestManageUser(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	svc, err := auth.NewService(pool, auth.RegistrationOpen)
	if err != nil {
		t.Fatal(err)
	}
	u, err := svc.Register(ctx, "reader@example.org", "books on a tall shelf", "Reader")
	if err != nil {
		t.Fatal(err)
	}
	q := dbsqlc.New(pool)
	for _, tc := range []struct {
		action, value string
		admin         bool
	}{{"admin", "false", false}, {"admin", "true", true}} {
		if err := manageUser(ctx, pool, []string{tc.action, u.Email, tc.value}, strings.NewReader(""), &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		got, err := q.GetUser(ctx, u.ID)
		if err != nil || got.IsAdmin != tc.admin {
			t.Fatalf("admin = %v, error = %v", got.IsAdmin, err)
		}
	}
	if err := manageUser(ctx, pool, []string{"password", u.Email, "set"}, strings.NewReader("another strong book phrase\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, u.Email, "another strong book phrase", ""); err != nil {
		t.Fatal(err)
	}
	if err := manageUser(ctx, pool, []string{"password", u.Email, "disable"}, strings.NewReader(""), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, u.Email, "another strong book phrase", ""); err == nil {
		t.Fatal("password login still works")
	}
	sessions, err := svc.Sessions(ctx, u.ID, "")
	if err != nil || len(sessions) != 0 {
		t.Fatalf("sessions after removal: %d, %v", len(sessions), err)
	}
}

func TestOpenAPICommandOutputsValidJSON(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"openapi"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatal("exit", code)
	}
	var v map[string]any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil || v["openapi"] == nil {
		t.Errorf("not an OpenAPI document: %v", err)
	}
}
