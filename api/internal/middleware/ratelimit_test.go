package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"go.uber.org/zap"
)

// stuffSession primes a request context with a Clerk subject so the limiter's
// keyer treats requests as if they came from the given tenant. Avoids needing
// a real Clerk JWT exchange in tests.
func stuffSession(req *http.Request, subject string) *http.Request {
	claims := &clerk.SessionClaims{
		RegisteredClaims: clerk.RegisteredClaims{Subject: subject},
	}
	ctx := clerk.ContextWithSessionClaims(req.Context(), claims)
	return req.WithContext(ctx)
}

func TestRateLimit_AllowsUnderCap(t *testing.T) {
	logger := zap.NewNop()
	limit := RateLimit(logger, 5, time.Second, 1)

	srv := limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 5; i++ {
		req := stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-a")
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, rr.Code)
		}
	}
}

func TestRateLimit_429AndRetryAfterOnceOverCap(t *testing.T) {
	logger := zap.NewNop()
	const cap = 3
	const retryAfter = 1
	limit := RateLimit(logger, cap, time.Second, retryAfter)

	srv := limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Burn the cap.
	for i := 0; i < cap; i++ {
		req := stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-b")
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("setup request %d: expected 200, got %d", i+1, rr.Code)
		}
	}

	// (cap+1)th must 429 with Retry-After + json body.
	req := stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-b")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d (body=%s)", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Retry-After"); got != strconv.Itoa(retryAfter) {
		t.Fatalf("Retry-After: got %q, want %q", got, strconv.Itoa(retryAfter))
	}
	if got := rr.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type: got %q, want application/json", got)
	}
	if want := `{"error":"rate_limit_exceeded"}`; rr.Body.String() != want {
		t.Fatalf("body: got %q, want %q", rr.Body.String(), want)
	}
}

func TestRateLimit_TenantsIsolated(t *testing.T) {
	logger := zap.NewNop()
	const cap = 2
	limit := RateLimit(logger, cap, time.Second, 1)

	srv := limit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Tenant-c burns its cap.
	for i := 0; i < cap; i++ {
		req := stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-c")
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("tenant-c request %d: expected 200, got %d", i+1, rr.Code)
		}
	}
	// One more from tenant-c → 429.
	req := stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-c")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("tenant-c over-cap: expected 429, got %d", rr.Code)
	}

	// Tenant-d should be unaffected.
	req = stuffSession(httptest.NewRequest(http.MethodGet, "/v1/evaluate", nil), "tenant-d")
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("tenant-d should be isolated: got %d", rr.Code)
	}
}
