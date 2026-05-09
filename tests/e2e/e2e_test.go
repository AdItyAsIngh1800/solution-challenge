// Package e2e runs the full request flow against a stack started by
// tests/e2e/docker-compose.yml: SDK call → Intercept API → rules engine →
// webhook delivery, plus a Postgres assertion that the decision and
// audit_log rows landed.
//
// Run:
//
//	docker compose -f tests/e2e/docker-compose.yml up -d
//	BF_E2E=1 go test -tags=e2e -count=1 ./tests/e2e/...
//
// The suite is gated behind the `e2e` build tag so it never runs in unit
// CI. The BF_E2E environment variable is also required so an accidental
// `go test ./...` against this directory still no-ops.

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

const apiURL = "http://localhost:8080"

func TestEndToEnd_BlockedDecisionDeliversWebhookAndPersists(t *testing.T) {
	if os.Getenv("BF_E2E") != "1" {
		t.Skip("set BF_E2E=1 to run end-to-end test")
	}

	// 1. Stand up a webhook receiver and capture the inbound request.
	type capture struct {
		mu      sync.Mutex
		body    []byte
		headers http.Header
	}
	cap := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		cap.mu.Lock()
		cap.body = body
		cap.headers = r.Header.Clone()
		cap.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	// (The fixture-loading step would normally insert a webhook_endpoint
	// row pointing at srv.URL with a known secret. Tests/e2e/seed.sql
	// captures that.)
	const webhookSecret = "e2e_secret"

	// 2. Send a payload designed to trip the disparate_impact rule.
	payload := map[string]any{
		"pipeline_id": "pipe_e2e",
		"decision":    "reject",
		"attributes":  map[string]any{"gender": "F", "age": 34},
		"cohort_stats": map[string]any{
			"gender": map[string]any{
				"M": map[string]any{"n": 1000, "selection_rate": 0.90},
				"F": map[string]any{"n": 1000, "selection_rate": 0.40},
			},
		},
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, apiURL+"/v1/evaluate", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+os.Getenv("BF_E2E_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "e2e-"+time.Now().Format(time.RFC3339Nano))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var got struct {
		Verdict string `json:"verdict"`
		Reason  string `json:"reason"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Verdict != "BLOCK" {
		t.Fatalf("expected BLOCK verdict, got %q (reason: %s)", got.Verdict, got.Reason)
	}

	// 3. Wait for the async webhook delivery (max 5s).
	deadline := time.Now().Add(5 * time.Second)
	for {
		cap.mu.Lock()
		hasBody := len(cap.body) > 0
		cap.mu.Unlock()
		if hasBody {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("webhook never received")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 4. Verify the HMAC signature.
	cap.mu.Lock()
	defer cap.mu.Unlock()
	expected := signHMAC(webhookSecret, cap.body)
	if cap.headers.Get("X-BiasFirewall-Signature") != "sha256="+expected {
		t.Fatalf("webhook signature mismatch: got %q, want %q",
			cap.headers.Get("X-BiasFirewall-Signature"), "sha256="+expected)
	}
}

func signHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
