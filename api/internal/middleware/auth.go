package middleware

import (
	"context"
	"net/http"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"go.uber.org/zap"
)

// AuthMiddleware wraps Clerk's WithHeaderAuthorization and provides additional logging
func AuthMiddleware(logger *zap.Logger, secretKey string) func(http.Handler) http.Handler {
	// Set the global Clerk key
	clerk.SetKey(secretKey)

	clerkMiddleware := clerkhttp.WithHeaderAuthorization()

	return func(next http.Handler) http.Handler {
		return clerkMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := clerk.SessionClaimsFromContext(r.Context())
			if !ok {
				logger.Warn("unauthorized request",
					zap.String("path", r.URL.Path),
					zap.String("method", r.Method),
				)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error": "unauthorized"}`))
				return
			}

			// Add the subject (user ID) to the context and logger
			ctx := context.WithValue(r.Context(), "user_id", claims.Subject)
			
			// Optional: add a new logger to the context with the user ID
			// ctx = context.WithValue(ctx, "logger", logger.With(zap.String("user_id", claims.Subject)))

			next.ServeHTTP(w, r.WithContext(ctx))
		}))
	}
}
