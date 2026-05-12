package handler

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// EvaluateHandler.Evaluate must short-circuit at MaxBytesReader with 413 BEFORE
// the JSON decoder allocates, so a malicious client streaming GiB never
// touches the heap and the connection is closed cleanly.
//
// We don't need Postgres/Redis/RuleCache/Persister here — the body cap fires
// in the first ~3 lines of the handler. Nil dependencies are fine; the test
// exits before any of them are touched.
func TestEvaluate_BodyExceedingLimitReturns413(t *testing.T) {
	h := &EvaluateHandler{logger: zap.NewNop()}

	// Build a body that looks like the start of a valid evaluate payload so
	// the JSON decoder happily reads bytes from the wire — then keeps reading
	// into a giant string field, tripping MaxBytesReader before the decoder
	// can finish. A garbage payload would error at the *first* byte (invalid
	// JSON) and never exercise the size cap.
	prefix := []byte(`{"pipeline_id":"p","decision":"reject","attributes":{"big":"`)
	filler := bytes.Repeat([]byte("A"), int(MaxEvaluateBodyBytes)+1)
	over := append(prefix, filler...) // no closing quote/brace; decoder reads until cap

	req := httptest.NewRequest(http.MethodPost, "/v1/evaluate", bytes.NewReader(over))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.Evaluate(rr, req)

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want 413 (body=%s)", rr.Code, rr.Body.String())
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type: got %q, want application/json", ct)
	}
	if !strings.Contains(rr.Body.String(), "64 KiB") {
		t.Fatalf("expected body to mention 64 KiB limit, got %q", rr.Body.String())
	}
}

// A body just *under* the cap must NOT trigger 413. We send invalid JSON so
// the handler errors at decode (400) — that's the next branch and confirms
// MaxBytesReader is sized correctly, not off-by-one.
func TestEvaluate_BodyUnderLimitFallsThroughToDecode(t *testing.T) {
	h := &EvaluateHandler{logger: zap.NewNop()}

	// 1 KiB of garbage — under the cap, but not valid JSON.
	under := bytes.Repeat([]byte("?"), 1024)
	req := httptest.NewRequest(http.MethodPost, "/v1/evaluate", bytes.NewReader(under))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.Evaluate(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400 (body=%s)", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "invalid request payload") {
		t.Fatalf("expected decode error, got %q", rr.Body.String())
	}
}

// The cap constant itself shouldn't drift silently — pin it at 64 KiB so a
// future "let's bump it for ergonomics" change requires editing this test.
func TestEvaluate_MaxBodyConstantIs64KiB(t *testing.T) {
	if got, want := MaxEvaluateBodyBytes, int64(64<<10); got != want {
		t.Fatalf("MaxEvaluateBodyBytes = %d, want %d (%s)",
			got, want, fmt.Sprintf("%dKiB", want>>10))
	}
}
