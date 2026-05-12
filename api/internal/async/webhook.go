package async

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db/sqlc"
)

// WebhookEvent is what callers submit to the deliverer. The deliverer fans
// out to every active webhook_endpoint configured for the pipeline.
type WebhookEvent struct {
	PipelineID string
	DecisionID string
	Verdict    string
	Reason     string
	RuleID     string
	Decision   string
}

type webhookPayload struct {
	DecisionID string    `json:"decision_id"`
	PipelineID string    `json:"pipeline_id"`
	Verdict    string    `json:"verdict"`
	Reason     string    `json:"reason,omitempty"`
	RuleID     string    `json:"failed_rule_id,omitempty"`
	Decision   string    `json:"decision,omitempty"`
	DeliveredAt time.Time `json:"delivered_at"`
}

// WebhookDeliverer signs and POSTs blocked-decision events to every active
// webhook_endpoint configured for the originating pipeline. Delivery is
// best-effort with bounded exponential-backoff retry; failures are logged
// rather than persisted (Phase 7+ may add a dead-letter table).
type WebhookDeliverer struct {
	logger    *zap.Logger
	queries   *sqlc.Queries
	http      *http.Client
	queue     chan WebhookEvent
	wg        sync.WaitGroup
	maxRetry  int
}

type WebhookOptions struct {
	BufferSize int
	Timeout    time.Duration
	MaxRetries int
}

func NewWebhookDeliverer(logger *zap.Logger, pool *db.Pool, opts WebhookOptions) *WebhookDeliverer {
	if opts.BufferSize <= 0 {
		opts.BufferSize = 1024
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	if opts.MaxRetries <= 0 {
		opts.MaxRetries = 3
	}
	return &WebhookDeliverer{
		logger:   logger,
		queries:  sqlc.New(pool.Pool),
		http:     &http.Client{Timeout: opts.Timeout},
		queue:    make(chan WebhookEvent, opts.BufferSize),
		maxRetry: opts.MaxRetries,
	}
}

func (w *WebhookDeliverer) Submit(event WebhookEvent) bool {
	select {
	case w.queue <- event:
		return true
	default:
		w.logger.Warn("webhook queue full, dropping event",
			zap.String("decision_id", event.DecisionID),
		)
		return false
	}
}

func (w *WebhookDeliverer) Start(ctx context.Context) {
	w.wg.Add(1)
	go w.run(ctx)
}

func (w *WebhookDeliverer) Stop() {
	close(w.queue)
	w.wg.Wait()
}

func (w *WebhookDeliverer) run(ctx context.Context) {
	defer w.wg.Done()
	for ev := range w.queue {
		if err := w.deliver(ctx, ev); err != nil {
			w.logger.Error("webhook delivery failed",
				zap.String("decision_id", ev.DecisionID),
				zap.Error(err),
			)
		}
	}
}

func (w *WebhookDeliverer) deliver(ctx context.Context, ev WebhookEvent) error {
	pipelineUUID, err := db.ParseUUID(ev.PipelineID)
	if err != nil {
		return fmt.Errorf("invalid pipeline_id: %w", err)
	}
	endpoints, err := w.queries.ListActiveWebhooksForPipeline(ctx, pipelineUUID)
	if err != nil {
		return fmt.Errorf("list webhooks: %w", err)
	}
	if len(endpoints) == 0 {
		return nil
	}

	payload := webhookPayload{
		DecisionID:  ev.DecisionID,
		PipelineID:  ev.PipelineID,
		Verdict:     ev.Verdict,
		Reason:      ev.Reason,
		RuleID:      ev.RuleID,
		Decision:    ev.Decision,
		DeliveredAt: time.Now().UTC(),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal webhook payload: %w", err)
	}

	for _, endpoint := range endpoints {
		w.deliverOne(ctx, endpoint, body)
	}
	return nil
}

func (w *WebhookDeliverer) deliverOne(ctx context.Context, endpoint sqlc.WebhookEndpoint, body []byte) {
	signature := signHMAC(endpoint.Secret, body)

	for attempt := 0; attempt <= w.maxRetry; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.Url, bytes.NewReader(body))
		if err != nil {
			w.logger.Error("build webhook request", zap.Error(err))
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "bias-firewall-webhook/1")
		req.Header.Set("X-BiasFirewall-Signature", "sha256="+signature)

		resp, err := w.http.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 400 {
				return
			}
			if resp.StatusCode < 500 {
				// 4xx is a definitive client misconfiguration — don't retry.
				w.logger.Warn("webhook returned 4xx, abandoning",
					zap.String("url", endpoint.Url),
					zap.Int("status", resp.StatusCode),
				)
				return
			}
		} else {
			w.logger.Warn("webhook attempt failed", zap.String("url", endpoint.Url), zap.Error(err))
		}

		if attempt < w.maxRetry {
			backoff := time.Duration(1<<attempt) * 500 * time.Millisecond
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
		}
	}
	w.logger.Error("webhook delivery exhausted retries", zap.String("url", endpoint.Url))
}

func signHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
