// Package worker hosts the long-running goroutines that pull from
// PostgreSQL queues. The review processor uses SELECT ... FOR UPDATE
// SKIP LOCKED so multiple API replicas can claim disjoint items
// concurrently without a separate broker.
package worker

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db/sqlc"
)

// ReviewProcessor polls review_queue for PENDING rows and hands each to a
// notifier. The MVP implementation is a single goroutine per replica with a
// poll interval; horizontal scale comes from running more replicas (the
// SKIP LOCKED query keeps them from stepping on each other).
type ReviewProcessor struct {
	logger     *zap.Logger
	queries    *sqlc.Queries
	notifier   async.Notifier
	workerID   string
	pollEvery  time.Duration
	emptyDelay time.Duration
}

type ReviewProcessorOptions struct {
	WorkerID   string        // identifier persisted as review_queue.claimed_by
	PollEvery  time.Duration // back-off when DB is unhealthy
	EmptyDelay time.Duration // back-off when no PENDING rows are available
}

func NewReviewProcessor(logger *zap.Logger, pool *db.Pool, notifier async.Notifier, opts ReviewProcessorOptions) *ReviewProcessor {
	if opts.PollEvery <= 0 {
		opts.PollEvery = 2 * time.Second
	}
	if opts.EmptyDelay <= 0 {
		opts.EmptyDelay = 1 * time.Second
	}
	if opts.WorkerID == "" {
		opts.WorkerID = "review-worker"
	}
	return &ReviewProcessor{
		logger:     logger,
		queries:    sqlc.New(pool.Pool),
		notifier:   notifier,
		workerID:   opts.WorkerID,
		pollEvery:  opts.PollEvery,
		emptyDelay: opts.EmptyDelay,
	}
}

// Run blocks until ctx is cancelled. Safe to call as `go rp.Run(ctx)`.
func (rp *ReviewProcessor) Run(ctx context.Context) {
	rp.logger.Info("review processor starting", zap.String("worker_id", rp.workerID))
	for {
		if ctx.Err() != nil {
			rp.logger.Info("review processor stopping")
			return
		}
		claimedBy := pgtype.Text{String: rp.workerID, Valid: true}
		item, err := rp.queries.ClaimReviewItem(ctx, claimedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			sleep(ctx, rp.emptyDelay)
			continue
		}
		if err != nil {
			rp.logger.Error("claim review item", zap.Error(err))
			sleep(ctx, rp.pollEvery)
			continue
		}

		if rp.notifier != nil {
			rp.notifier.Notify(ctx, async.ReviewNotification{
				ReviewID:   db.UUIDString(item.ID),
				DecisionID: db.UUIDString(item.DecisionID),
				PipelineID: db.UUIDString(item.PipelineID),
				Verdict:    "REVIEW",
			})
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// uuidString / formatUUID moved to internal/db/uuid.go (task 21).
