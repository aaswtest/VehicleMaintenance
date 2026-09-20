package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type ctxKey int

const accountKey ctxKey = 0

// WithAccountID stores the authenticated account on the request context.
func WithAccountID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, accountKey, id)
}

// AccountID returns the authenticated account, if the request went through the
// auth middleware.
func AccountID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(accountKey).(uuid.UUID)
	return id, ok
}

// MustAccountID is for handlers mounted behind RequireAuth, where the absence of
// an account is a routing bug rather than a client error.
func MustAccountID(ctx context.Context) uuid.UUID {
	id, ok := AccountID(ctx)
	if !ok {
		panic("httpx: MustAccountID called on an unauthenticated request")
	}
	return id
}

// There is deliberately no Tier helper here.
//
// One used to exist, carrying the entitlement tier from the access-token claim
// so handlers could gate "without a second database read". That saved a lookup
// and cost correctness: the claim is fixed when the token is minted, so an
// account that had just paid went on being refused for the remainder of the
// token's life. Authorization decisions read the entitlements table.

// RequestLogger emits one structured line per request. Health checks are logged
// at debug so they do not drown out real traffic.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		level := slog.LevelInfo
		switch {
		case r.URL.Path == "/healthz":
			level = slog.LevelDebug
		case ww.Status() >= 500:
			level = slog.LevelError
		}

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", ww.Status(),
			"bytes", ww.BytesWritten(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", middleware.GetReqID(r.Context()),
		}
		if id, ok := AccountID(r.Context()); ok {
			attrs = append(attrs, "account_id", id)
		}
		slog.Log(r.Context(), level, "http request", attrs...)
	})
}
