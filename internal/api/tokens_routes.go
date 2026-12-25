package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/i18n"
	"github.com/larueli/biblisann/internal/notify"
	"github.com/larueli/biblisann/internal/tokens"
)

// TokenBody describes an access token, without its secret.
type TokenBody struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	Kind       string      `json:"kind" enum:"pat,feed,scim"`
	Scopes     []string    `json:"scopes" nullable:"false"`
	LibraryIDs []uuid.UUID `json:"library_ids,omitempty" doc:"When set, the token only reaches these libraries."`
	ExpiresAt  *time.Time  `json:"expires_at,omitempty"`
	LastUsed   *time.Time  `json:"last_used,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

type channelBody struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind" enum:"email,webpush,webhook,ntfy"`
	Target    string    `json:"target"`
	Enabled   bool      `json:"enabled"`
	Confirmed bool      `json:"confirmed" doc:"Email channels receive nothing until the code sent to the address is confirmed."`
	Secret    string    `json:"secret,omitempty" doc:"Webhook signing secret, returned once at creation."`
}

func (s *Server) registerTokens(a huma.API) {
	Register(a, huma.Operation{OperationID: "list-tokens", Method: http.MethodGet, Path: "/v1/me/tokens",
		Summary: "My access tokens (secrets are never shown again)", Tags: []string{"tokens"}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*struct{ Body []TokenBody }, error) {
			rows, err := s.TokenSvc.List(ctx)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := make([]TokenBody, len(rows))
			for i, r := range rows {
				out[i] = TokenBody{r.ID, r.Name, r.Kind, r.Scopes, r.LibraryIds, r.ExpiresAt, r.LastUsed, r.CreatedAt}
			}
			return &struct{ Body []TokenBody }{out}, nil
		})
	Register(a, huma.Operation{OperationID: "create-token", Method: http.MethodPost, Path: "/v1/me/tokens",
		Summary:     "Create a personal access token (for scripts and MCP clients) or a calendar feed token",
		Description: "The secret is returned once. A token never exceeds your own rights. Use scope read for read-only access.",
		Tags:        []string{"tokens"}, DefaultStatus: http.StatusCreated, Errors: []int{403, 422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Body struct {
				Name       string      `json:"name" minLength:"1" maxLength:"100"`
				Kind       string      `json:"kind,omitempty" enum:"pat,feed,scim" default:"pat"`
				Scopes     []string    `json:"scopes,omitempty" doc:"read and/or write (personal access tokens)."`
				LibraryIDs []uuid.UUID `json:"library_ids,omitempty"`
				ExpiresAt  *time.Time  `json:"expires_at,omitempty"`
			}
		}) (*struct {
			Body struct {
				TokenBody
				Token string `json:"token" doc:"The secret. Shown once."`
			}
		}, error) {
			if err := s.requireStepUp(ctx); err != nil {
				return nil, err
			}
			kind := in.Body.Kind
			if kind == "" {
				kind = tokens.KindPAT
			}
			c, err := s.TokenSvc.Create(ctx, kind, in.Body.Name, in.Body.Scopes, in.Body.LibraryIDs, in.Body.ExpiresAt)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := &struct {
				Body struct {
					TokenBody
					Token string `json:"token" doc:"The secret. Shown once."`
				}
			}{}
			m := c.Meta
			out.Body.TokenBody = TokenBody{m.ID, m.Name, m.Kind, m.Scopes, m.LibraryIds, m.ExpiresAt, nil, m.CreatedAt}
			out.Body.Token = c.Token
			return out, nil
		})
	Register(a, huma.Operation{OperationID: "revoke-token", Method: http.MethodDelete, Path: "/v1/me/tokens/{id}",
		Summary: "Revoke a token", Tags: []string{"tokens"}, DefaultStatus: http.StatusNoContent}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{}, error) {
			return nil, mapError(s.Log, s.TokenSvc.Revoke(ctx, in.ID))
		})

	// notification channels
	Register(a, huma.Operation{OperationID: "list-channels", Method: http.MethodGet, Path: "/v1/me/notification-channels",
		Summary: "Where I get notified, and which kinds this server can deliver", Tags: []string{"notifications"}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*struct {
			Body struct {
				Available  []string      `json:"available" nullable:"false"`
				Channels   []channelBody `json:"channels" nullable:"false"`
				WebPushKey string        `json:"webpush_public_key,omitempty" doc:"VAPID public key for browser push subscriptions."`
			}
		}, error) {
			p, err := userID(ctx)
			if err != nil {
				return nil, err
			}
			rows, err := s.Channels.List(ctx, p)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			out := &struct {
				Body struct {
					Available  []string      `json:"available" nullable:"false"`
					Channels   []channelBody `json:"channels" nullable:"false"`
					WebPushKey string        `json:"webpush_public_key,omitempty" doc:"VAPID public key for browser push subscriptions."`
				}
			}{}
			out.Body.WebPushKey = s.WebPushKey
			out.Body.Available = []string{}
			if s.Notify != nil {
				out.Body.Available = s.Notify.Available()
			}
			out.Body.Channels = []channelBody{}
			for _, r := range rows {
				out.Body.Channels = append(out.Body.Channels, channelBody{ID: r.ID, Kind: r.Kind, Target: r.Target, Enabled: r.Enabled, Confirmed: r.ConfirmedAt != nil})
			}
			return out, nil
		})
	Register(a, huma.Operation{OperationID: "create-channel", Method: http.MethodPost, Path: "/v1/me/notification-channels",
		Summary: "Add a notification channel", Tags: []string{"notifications"}, DefaultStatus: http.StatusCreated, Errors: []int{422}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			Body struct {
				Kind   string          `json:"kind" enum:"email,webpush,webhook,ntfy"`
				Target string          `json:"target" maxLength:"2000" doc:"Email address, push endpoint, webhook URL or ntfy topic URL."`
				Config json.RawMessage `json:"config,omitempty" doc:"webpush: {p256dh, auth}. ntfy: {token}. Never returned."`
			}
		}) (*struct{ Body channelBody }, error) {
			p, err := sessionUserID(ctx)
			if err != nil {
				return nil, err
			}
			if !notify.ValidTarget(in.Body.Kind, in.Body.Target) {
				return nil, huma.Error422UnprocessableEntity("invalid target for this kind of channel")
			}
			cfg := map[string]any{}
			if len(in.Body.Config) > 0 {
				if json.Unmarshal(in.Body.Config, &cfg) != nil || len(in.Body.Config) > 4096 {
					return nil, huma.Error422UnprocessableEntity("invalid config")
				}
			}
			secret := ""
			if in.Body.Kind == "webhook" {
				b := make([]byte, 24)
				_, _ = rand.Read(b)
				secret = base64.RawURLEncoding.EncodeToString(b)
				cfg["secret"] = secret
			}
			raw, _ := json.Marshal(cfg)
			ch, err := s.Channels.Create(ctx, p, in.Body.Kind, in.Body.Target, raw)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			if in.Body.Kind == "email" {
				// The channel stays silent until the recipient confirms the code we mail now.
				if err := s.Channels.SendCode(ctx, p, ch.ID); err != nil {
					s.Log.Warn("confirmation code not sent", "error", err)
				}
			}
			return &struct{ Body channelBody }{channelBody{ch.ID, ch.Kind, ch.Target, ch.Enabled, ch.ConfirmedAt != nil, secret}}, nil
		})
	Register(a, huma.Operation{OperationID: "confirm-channel", Method: http.MethodPost, Path: "/v1/me/notification-channels/{id}/confirm",
		Summary: "Confirm an email channel with the code sent to the address", Tags: []string{"notifications"}, DefaultStatus: http.StatusNoContent,
		Errors: []int{404, 422, 429}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID   uuid.UUID `path:"id"`
			Body struct {
				Code string `json:"code" maxLength:"16"`
			}
		}) (*struct{}, error) {
			p, err := sessionUserID(ctx)
			if err != nil {
				return nil, err
			}
			return nil, channelErr(s.Channels.Confirm(ctx, p, in.ID, in.Body.Code))
		})
	Register(a, huma.Operation{OperationID: "resend-channel-code", Method: http.MethodPost, Path: "/v1/me/notification-channels/{id}/code",
		Summary: "Send a new confirmation code to an unconfirmed email channel", Tags: []string{"notifications"}, DefaultStatus: http.StatusNoContent,
		Errors: []int{404, 429, 503}}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{}, error) {
			p, err := sessionUserID(ctx)
			if err != nil {
				return nil, err
			}
			if err := s.throttle(ctx, "channel-code", p.String()); err != nil {
				return nil, err
			}
			return nil, channelErr(s.Channels.SendCode(ctx, p, in.ID))
		})
	Register(a, huma.Operation{OperationID: "delete-channel", Method: http.MethodDelete, Path: "/v1/me/notification-channels/{id}",
		Summary: "Remove a notification channel", Tags: []string{"notifications"}, DefaultStatus: http.StatusNoContent}, PermAuthenticated,
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*struct{}, error) {
			p, err := sessionUserID(ctx)
			if err != nil {
				return nil, err
			}
			n, err := s.Channels.Delete(ctx, p, in.ID)
			if err != nil {
				return nil, mapError(s.Log, err)
			}
			if n == 0 {
				return nil, huma.Error404NotFound("not found")
			}
			return nil, nil
		})
	Register(a, huma.Operation{OperationID: "test-notification", Method: http.MethodPost, Path: "/v1/me/notification-channels/test",
		Summary: "Send a test notification to all my enabled channels", Tags: []string{"notifications"}, DefaultStatus: http.StatusNoContent,
		Errors: []int{502}}, PermAuthenticated,
		func(ctx context.Context, _ *struct{}) (*struct{}, error) {
			sess := SessionFrom(ctx)
			lang := ""
			if sess != nil {
				lang = sess.Locale
			}
			if s.Notify == nil {
				return nil, huma.Error503ServiceUnavailable("notifications are not configured")
			}
			p, err := sessionUserID(ctx)
			if err != nil {
				return nil, err
			}
			if s.Limiter != nil {
				if ok, _ := s.Limiter.Allow("notify-test|" + p.String()); !ok {
					return nil, huma.NewError(http.StatusTooManyRequests, "too many test notifications, try again later")
				}
			}
			if err := s.Notify.Deliver(ctx, p, notify.Message{Event: "test", Title: i18n.T(lang, "test.title"), Body: i18n.T(lang, "test.body")}); err != nil {
				s.Log.Warn("test notification failed", "error", err)
				return nil, huma.NewError(http.StatusBadGateway, "delivery failed")
			}
			return nil, nil
		})
}

// sessionUserID is userID for operations a token must not perform (notification channels can leak
// every future reminder to a third party).
func sessionUserID(ctx context.Context) (uuid.UUID, error) {
	p, err := authz.From(ctx)
	if err != nil {
		return uuid.Nil, huma.Error401Unauthorized("authentication required")
	}
	if p.Via != "session" {
		return uuid.Nil, huma.Error403Forbidden("this action needs a browser session")
	}
	return p.UserID, nil
}

func userID(ctx context.Context) (uuid.UUID, error) {
	p, err := authz.From(ctx)
	if err != nil {
		return uuid.Nil, huma.Error401Unauthorized("authentication required")
	}
	return p.UserID, nil
}

func channelErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, notify.ErrNotFound), errors.Is(err, notify.ErrAlreadyActive):
		return huma.Error404NotFound("not found")
	case errors.Is(err, notify.ErrBadCode):
		return huma.Error422UnprocessableEntity(err.Error())
	case errors.Is(err, notify.ErrTooManyTries), errors.Is(err, notify.ErrDailyCap):
		return huma.NewError(http.StatusTooManyRequests, err.Error())
	case errors.Is(err, notify.ErrNoMailer):
		return huma.Error503ServiceUnavailable(err.Error())
	}
	return huma.NewError(http.StatusBadGateway, "the email could not be sent")
}
