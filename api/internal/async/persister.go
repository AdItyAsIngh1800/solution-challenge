package async

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db/sqlc"
)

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
	logger     *zap.Logger
	pool       *db.Pool
	queries    *sqlc.Queries
	webhooks   *WebhookDeliverer // optional
	notifier   Notifier          // optional

	queue   chan EvaluationEvent
	wg      sync.WaitGroup
	closed  chan struct{}
	dropped uint64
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
	return &Persister{
		logger:   logger,
		pool:     pool,
		queries:  sqlc.New(pool.Pool),
		webhooks: opts.Webhooks,
		notifier: opts.Notifier,
		queue:    make(chan EvaluationEvent, opts.BufferSize),
		closed:   make(chan struct{}),
	}
}

// Submit drops the event onto the async channel. Returns false if the queue
// is full — the request path treats this as best-effort and never blocks.
func (p *Persister) Submit(event EvaluationEvent) bool {
	select {
	case p.queue <- event:
		return true
	default:
		p.dropped++
		p.logger.Warn("audit queue full, dropping event",
			zap.String("verdict", event.Verdict),
			zap.String("pipeline_id", event.PipelineID),
		)
		return false
	}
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

	decision, err := p.queries.CreateDecision(ctx, sqlc.CreateDecisionParams{
		PipelineID: pipelineUUID,
		Verdict:    ev.Verdict,
		Metadata:   metadata,
	})
	if err != nil {
		return fmt.Errorf("create decision: %w", err)
	}

	if _, err := p.queries.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		DecisionID: decision.ID,
		Details:    normaliseAuditDetails(ev.MetricResults),
	}); err != nil {
		return fmt.Errorf("create audit_log: %w", err)
	}

	if ev.Verdict == "BLOCK" || ev.Verdict == "REVIEW" {
		review, err := p.queries.EnqueueReview(ctx, sqlc.EnqueueReviewParams{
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
