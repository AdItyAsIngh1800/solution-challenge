// Per-tenant rate limiter for the protected API surface. Keyed on the Clerk
// subject pulled from the request context (set by AuthMiddleware), so one
// noisy tenant can't drown the rest. Must be installed AFTER AuthMiddleware.
package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"go.uber.org/zap"
)

// RateLimit returns a middleware that allows `rps` requests per `window`
// per Clerk subject. The retryAfter value (seconds) is embedded in the
// `Retry-After` response header on 429 so SDK retry loops can back off.
//
// Defaults match docs/api.md §rate-limit: 1000 req/s per tenant, Retry-After 1.
func RateLimit(logger *zap.Logger, rps int, window time.Duration, retryAfter int) func(http.Handler) http.Handler {
	return httprate.Limit(
		rps, window,
		httprate.WithKeyFuncs(tenantKey),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			logger.Warn("rate limit exceeded",
				zap.String("tenant", subjectFromContext(r)),
				zap.String("path", r.URL.Path),
				zap.String("request_id", middleware.GetReqID(r.Context())),
			)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate_limit_exceeded"}`))
		}),
	)
}

// tenantKey is the httprate KeyFunc. Pulls the Clerk subject from the
// request context. Falls back to the caller IP when there is no session —
// callers inside the protected group always have claims, so this is purely
// defensive.
func tenantKey(r *http.Request) (string, error) {
	if sub := subjectFromContext(r); sub != "" {
		return "tenant:" + sub, nil
	}
	return httprate.KeyByIP(r)
}

func subjectFromContext(r *http.Request) string {
	if c, ok := clerk.SessionClaimsFromContext(r.Context()); ok && c != nil {
		return c.Subject
	}
	return ""
}
