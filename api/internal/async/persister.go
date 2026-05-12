package async

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db/sqlc"
)

// defaultOverflowWriteTimeout caps the durable-fallback INSERT in Submit so
// a degraded Postgres can't drag the < 50ms SLA hot path along with it.
const defaultOverflowWriteTimeout = 5 * time.Millisecond

// meterName scopes the OTel meter for this package; matches the import path
// convention used elsewhere in the codebase (engine.tracerName etc.).
const meterName = "github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"

// Notifier is the cross-cutting interface used by the persister to notify
// external systems (SNS, webhooks). Both implementations live in their own
// packages; the persister doesn't care about the transport.
type Notifier interface {
	Notify(ctx context.Context, event ReviewNotification)
}

// ReviewNotification is the payload sent to subscribers when a verdict
// requires human attention (BLOCK or REVIEW). Mirrors review_queue + the
// originating decision's verdict so consumers don't need to round-trip Postgres.
type ReviewNotification struct {
	ReviewID   string `json:"review_id"`
	DecisionID string `json:"decision_id"`
	PipelineID string `json:"pipeline_id"`
	Verdict    string `json:"verdict"`
	Reason     string `json:"reason,omitempty"`
}

// Persister is the central async writer. The hot request path calls Submit,
// which is fire-and-forget; a single worker goroutine consumes the channel
// and performs the DB writes (decision row, audit log, review queue).
type Persister struct {
	logger   *zap.Logger
	pool     *db.Pool
	queries  *sqlc.Queries
	webhooks *WebhookDeliverer // optional
	notifier Notifier          // optional

	queue  chan EvaluationEvent
	wg     sync.WaitGroup
	closed chan struct{}

	// droppedTotal increments whenever Submit could neither enqueue the event
	// nor persist it to the persister_overflow table — i.e. real audit loss.
	// Exposed as bias_firewall.persister.dropped_total with a verdict
	// attribute so alerts can scope to BLOCK-loss specifically. SOC 2 PI1.4
	// rate alert lives on this.
	//
	// overflowedTotal increments when the in-memory channel was full but the
	// synchronous fallback INSERT into persister_overflow succeeded. The
	// event is durable and will be replayed by cmd/persister-drain — NOT a
	// loss. Tracked separately so dashboards can distinguish "system is
	// shedding to the overflow table" (operational signal) from "events are
	// being lost" (page).
	droppedTotal    metric.Int64Counter
	overflowedTotal metric.Int64Counter

	// overflowWriteTimeout caps the synchronous fallback INSERT on Submit's
	// back-pressure path. 5ms leaves comfortable headroom under the 55ms
	// /v1/evaluate SLA so a degraded Postgres can't drag the hot path along
	// with it.
	overflowWriteTimeout time.Duration
}

type PersisterOptions struct {
	BufferSize int
	Webhooks   *WebhookDeliverer
	Notifier   Notifier
}

func NewPersister(logger *zap.Logger, pool *db.Pool, opts PersisterOptions) *Persister {
	if opts.BufferSize <= 0 {
		opts.BufferSize = 4096
	}
	meter := otel.Meter(meterName)
	droppedTotal, err := meter.Int64Counter(
		"bias_firewall.persister.dropped_total",
		metric.WithDescription("EvaluationEvents lost because neither the in-memory queue nor the persister_overflow fallback accepted the event"),
		metric.WithUnit("{event}"),
	)
	if err != nil {
		// metric init only fails for invalid names; we control the name above.
		// Log and fall back to the otel no-op counter so the request path is
		// never blocked by a telemetry bug.
		logger.Error("failed to register persister dropped_total counter; falling back to no-op", zap.Error(err))
		droppedTotal, _ = noopCounter()
	}
	overflowedTotal, err := meter.Int64Counter(
		"bias_firewall.persister.overflowed_total",
		metric.WithDescription("EvaluationEvents that took the synchronous persister_overflow fallback (durable, replayed by cmd/persister-drain)"),
		metric.WithUnit("{event}"),
	)
	if err != nil {
		logger.Error("failed to register persister overflowed_total counter; falling back to no-op", zap.Error(err))
		overflowedTotal, _ = noopCounter()
	}
	p := &Persister{
		logger:               logger,
		pool:                 pool,
		webhooks:             opts.Webhooks,
		notifier:             opts.Notifier,
		queue:                make(chan EvaluationEvent, opts.BufferSize),
		closed:               make(chan struct{}),
		droppedTotal:         droppedTotal,
		overflowedTotal:      overflowedTotal,
		overflowWriteTimeout: defaultOverflowWriteTimeout,
	}
	// queries is only touched by the worker goroutine in persist(). The Submit
	// drop path doesn't need it, so a nil pool is tolerated (used by metric/
	// concurrency unit tests that exercise Submit without standing up a DB).
	if pool != nil {
		p.queries = sqlc.New(pool.Pool)
	}
	return p
}

// noopCounter is a defensive fallback for the (impossible-in-practice) case
// where meter.Int64Counter rejects our name — we never want a metric error
// to crash the request path.
func noopCounter() (metric.Int64Counter, error) {
	return otel.Meter("noop").Int64Counter("noop")
}

// Submit hands an EvaluationEvent off to the async pipeline. Two-tier
// best-effort:
//
//  1. Channel enqueue (the fast path; zero I/O, sub-microsecond).
//  2. Synchronous INSERT into persister_overflow under a 5ms context.
//     cmd/persister-drain replays these rows back through the normal
//     persister pipeline; the audit row lands eventually.
//  3. Only when both the channel AND the overflow write fail is the event
//     counted as dropped — i.e. real loss.
//
// Returns true when the event is durably accepted (enqueued OR overflowed),
// false only when both fallbacks failed. Callers don't need to distinguish
// the two success cases — that's what the metrics are for:
//
//	bias_firewall.persister.overflowed_total {verdict}  — operational warn
//	bias_firewall.persister.dropped_total    {verdict}  — page (SOC 2 PI1.4)
func (p *Persister) Submit(event EvaluationEvent) bool {
	select {
	case p.queue <- event:
		return true
	default:
	}

	// Channel full — try the durable fallback.
	if p.queries != nil {
		if ok := p.writeOverflow(event); ok {
			p.overflowedTotal.Add(context.Background(), 1,
				metric.WithAttributes(attribute.String("verdict", event.Verdict)),
			)
			p.logger.Warn("audit queue full, fell back to persister_overflow",
				zap.String("verdict", event.Verdict),
				zap.String("pipeline_id", event.PipelineID),
			)
			return true
		}
	}

	// Both paths failed — real loss.
	p.droppedTotal.Add(context.Background(), 1,
		metric.WithAttributes(attribute.String("verdict", event.Verdict)),
	)
	p.logger.Error("audit event lost (queue full + overflow write failed)",
		zap.String("verdict", event.Verdict),
		zap.String("pipeline_id", event.PipelineID),
	)
	return false
}

// writeOverflow attempts a synchronous INSERT into persister_overflow under
// the configured 5ms timeout. Marshals the event to JSON (matches the shape
// the worker decodes inside persist() so a drain replay is byte-equivalent).
func (p *Persister) writeOverflow(event EvaluationEvent) bool {
	payload, err := json.Marshal(event)
	if err != nil {
		p.logger.Error("overflow marshal failed", zap.Error(err))
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.overflowWriteTimeout)
	defer cancel()
	if _, err := p.queries.CreateOverflow(ctx, payload); err != nil {
		p.logger.Error("overflow write failed", zap.Error(err))
		return false
	}
	return true
}

// Start launches the worker goroutine. Cancelling ctx causes a graceful
// drain: the worker keeps consuming until the channel is closed by Stop.
func (p *Persister) Start(ctx context.Context) {
	p.wg.Add(1)
	go p.run(ctx)
}

// Stop closes the input channel and waits for the worker to drain.
func (p *Persister) Stop() {
	close(p.queue)
	p.wg.Wait()
	close(p.closed)
}

func (p *Persister) run(ctx context.Context) {
	defer p.wg.Done()
	for ev := range p.queue {
		if err := p.persist(ctx, ev); err != nil {
			p.logger.Error("persist evaluation event failed",
				zap.String("verdict", ev.Verdict),
				zap.String("pipeline_id", ev.PipelineID),
				zap.Error(err),
			)
		}
	}
}

func (p *Persister) persist(ctx context.Context, ev EvaluationEvent) error {
	return p.persistWithQueries(ctx, p.queries, ev)
}

// Replay re-applies an EvaluationEvent through the persistence pipeline,
// scoped to a caller-supplied *sqlc.Queries (typically obtained from
// sqlc.New(tx) on an in-flight transaction). Used by cmd/persister-drain
// to wrap the claim-replay-delete sequence in a single transaction for
// at-least-once semantics: if anything fails, the whole batch rolls back
// and the overflow rows remain reclaimable on the next drain cycle.
//
// Webhook and notifier side effects are best-effort and may fire even if
// the enclosing transaction later rolls back — consumers must remain
// idempotent on decision_id, which they already are for the live path.
func (p *Persister) Replay(ctx context.Context, q *sqlc.Queries, ev EvaluationEvent) error {
	return p.persistWithQueries(ctx, q, ev)
}

func (p *Persister) persistWithQueries(ctx context.Context, q *sqlc.Queries, ev EvaluationEvent) error {
	pipelineUUID, err := parseUUID(ev.PipelineID)
	if err != nil {
		return fmt.Errorf("invalid pipeline_id: %w", err)
	}

	metadata, err := json.Marshal(map[string]interface{}{
		"decision":       ev.Decision,
		"attributes":     ev.Attributes,
		"model_output":   ev.ModelOutput,
		"failed_rule_id": ev.FailedRuleID,
		"reason":         ev.Reason,
		"received_at":    ev.ReceivedAt,
	})
	if err != nil {
		return fmt.Errorf("marshal decision metadata: %w", err)
	}

	decision, err := q.CreateDecision(ctx, sqlc.CreateDecisionParams{
		PipelineID: pipelineUUID,
		Verdict:    ev.Verdict,
		Metadata:   metadata,
	})
	if err != nil {
		return fmt.Errorf("create decision: %w", err)
	}

	if _, err := q.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		DecisionID: decision.ID,
		Details:    normaliseAuditDetails(ev.MetricResults),
	}); err != nil {
		return fmt.Errorf("create audit_log: %w", err)
	}

	if ev.Verdict == "BLOCK" || ev.Verdict == "REVIEW" {
		review, err := q.EnqueueReview(ctx, sqlc.EnqueueReviewParams{
			DecisionID: decision.ID,
			PipelineID: pipelineUUID,
		})
		if err != nil {
			return fmt.Errorf("enqueue review: %w", err)
		}
		notif := ReviewNotification{
			ReviewID:   uuidString(review.ID),
			DecisionID: uuidString(decision.ID),
			PipelineID: ev.PipelineID,
			Verdict:    ev.Verdict,
			Reason:     ev.Reason,
		}
		if p.notifier != nil {
			p.notifier.Notify(ctx, notif)
		}
	}

	if ev.Verdict == "BLOCK" && p.webhooks != nil {
		p.webhooks.Submit(WebhookEvent{
			PipelineID: ev.PipelineID,
			DecisionID: uuidString(decision.ID),
			Verdict:    ev.Verdict,
			Reason:     ev.Reason,
			RuleID:     ev.FailedRuleID,
			Decision:   ev.Decision,
		})
	}

	return nil
}

// normaliseAuditDetails coerces the JSON-encoded MetricResults bytes into a
// shape that's safe to store as audit_log.details JSONB and read back as an
// array by downstream consumers (dashboard CSV export, audit_log → S3
// archive). Two cases need rewriting:
//
//	nil / empty   → "[]"   (the handler may marshal an empty MetricResults
//	                       slice when the engine returned VerdictAllow;
//	                       this would otherwise be written as nothing, which
//	                       pgx encodes as SQL NULL on a non-null column)
//	literal "null" → "[]"  (json.Marshal of a nil slice yields the four bytes
//	                       'null'; storing JSON null breaks details->'…'
//	                       accessors and downstream CSV export)
//
// Anything else is assumed to be a valid JSON array of MetricResult and
// passed through unchanged.
func normaliseAuditDetails(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("[]")
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return []byte("[]")
	}
	return raw
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return u, err
	}
	return u, nil
}

func uuidString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}
