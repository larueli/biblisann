package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/auth"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
)

const userUsage = "usage: biblisann user admin <email> <true|false> | biblisann user password <email> <set|disable> (set reads password from stdin)"

func userCmd(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) != 3 || (args[0] != "admin" && args[0] != "password") ||
		(args[0] == "admin" && args[2] != "true" && args[2] != "false") ||
		(args[0] == "password" && args[2] != "set" && args[2] != "disable") {
		return errors.New(userUsage)
	}
	_, pool, err := openPool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	return manageUser(ctx, pool, args, in, out)
}

func manageUser(ctx context.Context, pool *pgxpool.Pool, args []string, in io.Reader, out io.Writer) error {
	email, err := auth.NormalizeEmail(args[1])
	if err != nil {
		return err
	}
	q := dbsqlc.New(pool)
	user, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("user: account lookup failed: %w", err)
	}
	if args[0] == "admin" {
		if err := q.SetUserAdmin(ctx, dbsqlc.SetUserAdminParams{ID: user.ID, IsAdmin: args[2] == "true"}); err != nil {
			return fmt.Errorf("user: update administrator status: %w", err)
		}
	} else {
		service, err := auth.NewService(pool, auth.RegistrationClosed)
		if err != nil {
			return err
		}
		if args[2] == "disable" {
			err = service.AdminDisablePassword(ctx, user.ID)
		} else {
			data, readErr := io.ReadAll(io.LimitReader(in, 4097))
			if readErr != nil {
				return fmt.Errorf("user: read password: %w", readErr)
			}
			if len(data) > 4096 {
				return errors.New("user: password input too long")
			}
			password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
			err = service.AdminSetPassword(ctx, user.ID, password)
		}
		if err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(out, "User updated.")
	return err
}
