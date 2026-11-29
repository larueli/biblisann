package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/larueli/biblisann/internal/jobs"
)

type periodicJobBody struct {
	Kind      string `json:"kind" doc:"Job identifier."`
	Available bool   `json:"available" doc:"Whether the worker is configured."`
}

type failedNotificationBody struct {
	ID          int64      `json:"id"`
	AttemptedAt *time.Time `json:"attempted_at,omitempty"`
}

func (s *Server) registerJobs(a huma.API) {
	Register(a, huma.Operation{OperationID: "admin-list-failed-notifications", Method: http.MethodGet, Path: "/v1/admin/jobs/notifications/failed", Summary: "List up to 50 discarded notification jobs", Tags: []string{"administration"}, Errors: []int{404, 503}}, PermInstanceAdmin,
		func(ctx context.Context, _ *struct{}) (*struct{ Body []failedNotificationBody }, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			rows, err := s.Jobs.FailedNotifications(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := make([]failedNotificationBody, 0, len(rows))
			for _, row := range rows {
				out = append(out, failedNotificationBody{ID: row.ID, AttemptedAt: row.AttemptedAt})
			}
			return &struct{ Body []failedNotificationBody }{Body: out}, nil
		})
	Register(a, huma.Operation{OperationID: "admin-retry-notification", Method: http.MethodPost, Path: "/v1/admin/jobs/notifications/{id}/retry", Summary: "Retry a discarded notification", Description: "A notification already delivered to some channels may be delivered again. The idempotency key is retained for seven days.", Tags: []string{"administration"}, DefaultStatus: http.StatusAccepted, Errors: []int{404, 409, 429, 503}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			ID             int64  `path:"id" minimum:"1"`
			IdempotencyKey string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			if err := s.throttle(ctx, "admin-retry-notification", ""); err != nil {
				return nil, err
			}
			if err := s.Jobs.RetryNotification(ctx, in.ID, in.IdempotencyKey); err != nil {
				if errors.Is(err, jobs.ErrUnknownPeriodic) {
					return nil, huma.Error404NotFound("notification job not found or not retryable")
				}
				if errors.Is(err, jobs.ErrIdempotencyConflict) {
					return nil, huma.Error409Conflict("idempotency key reused with a different request")
				}
				return nil, mapError(s.Log, err)
			}
			return nil, nil
		})
	Register(a, huma.Operation{OperationID: "admin-list-jobs", Method: http.MethodGet, Path: "/v1/admin/jobs", Summary: "List periodic jobs available to administrators", Tags: []string{"administration"}, Errors: []int{404, 503}}, PermInstanceAdmin,
		func(ctx context.Context, _ *struct{}) (*struct{ Body []periodicJobBody }, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			rows, err := s.Jobs.PeriodicJobs(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := make([]periodicJobBody, 0, len(rows))
			for _, row := range rows {
				out = append(out, periodicJobBody{Kind: row.Kind, Available: row.Available})
			}
			return &struct{ Body []periodicJobBody }{Body: out}, nil
		})
	Register(a, huma.Operation{OperationID: "admin-run-job", Method: http.MethodPost, Path: "/v1/admin/jobs/{kind}/run", Summary: "Start a periodic job", Description: "Starts the same bounded work as the periodic run. Repeated requests in the same ten-minute window are coalesced. The idempotency key is retained for seven days.", Tags: []string{"administration"}, DefaultStatus: http.StatusAccepted, Errors: []int{404, 409, 429, 503}}, PermInstanceAdmin,
		func(ctx context.Context, in *struct {
			Kind           string `path:"kind" maxLength:"64"`
			IdempotencyKey string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		}) (*struct{}, error) {
			if _, err := requireAdmin(ctx); err != nil {
				return nil, err
			}
			if s.Jobs == nil {
				return nil, huma.Error503ServiceUnavailable("background jobs are not running")
			}
			if err := s.throttle(ctx, "admin-run-job", ""); err != nil {
				return nil, err
			}
			if err := s.Jobs.EnqueuePeriodic(ctx, in.Kind, in.IdempotencyKey); err != nil {
				if errors.Is(err, jobs.ErrUnknownPeriodic) {
					return nil, huma.Error404NotFound("job not found or unavailable")
				}
				if errors.Is(err, jobs.ErrIdempotencyConflict) {
					return nil, huma.Error409Conflict("idempotency key reused with a different request")
				}
				return nil, mapError(s.Log, err)
			}
			return nil, nil
		})
}
