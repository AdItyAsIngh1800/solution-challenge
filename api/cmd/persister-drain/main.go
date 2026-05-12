// Command persister-drain claims rows from persister_overflow and replays
// them through the normal persister pipeline (decisions + audit_log +
// review_queue + webhooks). Designed to run hourly via an EventBridge →
// ECS scheduled task. Closes the SOC 2 PI1.4 audit-durability loop opened
// by task 19's synchronous fallback.
//
// At-least-once semantics:
//
//	Each batch runs in a single transaction —
//	  BEGIN → ClaimOverflowBatch (FOR UPDATE SKIP LOCKED) → Replay each row
//	  → DeleteOverflow(ids) → COMMIT.
//	If anything fails, the entire batch rolls back and the rows remain
//	claimable on the next drain cycle.
//
// Webhook + SNS side effects are best-effort and may fire even on a
// transaction rollback (the webhook deliverer reads from an in-memory
// channel that doesn't participate in pgx transactions). Customer
// receivers and SNS subscribers must remain idempotent on decision_id —
// which they already are for the live request path.
//
// Required environment:
//
//	DATABASE_URL                       Postgres connection string
//	REDIS_URL                          (unused but required by config.Load)
//	CLERK_SECRET_KEY                   (unused but required by config.Load)
//
// Optional:
//
//	DRAIN_BATCH_SIZE                   Rows per transaction (default 100)
//	DRAIN_MAX_BATCHES                  Cap per invocation (default 0 = unbounded)
//	REVIEW_NOTIFICATION_SNS_TOPIC_ARN  Re-fires SNS on REVIEW rows during replay
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db/sqlc"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/notify"
)

func main() {
	logger, _ := zap.NewProduction()
	defer logger.Sync() //nolint:errcheck

	if err := run(context.Background(), logger); err != nil {
		logger.Fatal("persister-drain failed", zap.Error(err))
	}
}

func run(ctx context.Context, logger *zap.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	batchSize := int32(envInt("DRAIN_BATCH_SIZE", 100))
	maxBatches := envInt("DRAIN_MAX_BATCHES", 0)

	pool, err := db.NewPostgresPool(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	// Webhook deliverer + notifier so a replayed BLOCK still notifies the
	// customer and a REVIEW still fans out to SNS — matches the side
	// effects the live request would have produced.
	drainCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	notifier := buildNotifier(drainCtx, logger)
	webhooks := async.NewWebhookDeliverer(logger, pool, async.WebhookOptions{})
	webhooks.Start(drainCtx)
	defer webhooks.Stop()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		logger.Info("signal received, cancelling drain")
		cancel()
	}()

	// persister.Start() is intentionally NOT called: the drain replays
	// events synchronously via Replay(); the worker goroutine would just
	// consume an empty channel.
	persister := async.NewPersister(logger, pool, async.PersisterOptions{
		Webhooks: webhooks,
		Notifier: notifier,
	})

	totalRows, batches := 0, 0
	for {
		if maxBatches > 0 && batches >= maxBatches {
			logger.Info("max batches reached", zap.Int("batches", batches))
			break
		}
		n, err := drainBatch(drainCtx, logger, pool, persister, batchSize)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				logger.Info("drain cancelled; partial progress preserved")
				return nil
			}
			return err
		}
		if n == 0 {
			break // table empty
		}
		totalRows += n
		batches++
	}

	logger.Info("drain complete", zap.Int("rows", totalRows), zap.Int("batches", batches))
	return nil
}

// drainBatch claims, replays, and deletes one transaction's worth of
// overflow rows. Returns the row count, or (0, nil) when the table is
// empty (signal to the caller to exit the loop).
func drainBatch(
	ctx context.Context,
	logger *zap.Logger,
	pool *db.Pool,
	persister *async.Persister,
	batchSize int32,
) (int, error) {
	tx, err := pool.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	q := sqlc.New(tx)
	rows, err := q.ClaimOverflowBatch(ctx, batchSize)
	if err != nil {
		return 0, fmt.Errorf("claim batch: %w", err)
	}
	if len(rows) == 0 {
		return 0, nil
	}

	ids := make([]pgtype.UUID, 0, len(rows))
	for _, row := range rows {
		var ev async.EvaluationEvent
		if err := json.Unmarshal(row.Payload, &ev); err != nil {
			// Malformed payload poisons just this row, not the batch.
			// Skipping (not deleting) leaves it for human triage — the
			// row will surface again on the next cycle but won't block
			// the rest.
			logger.Error("malformed overflow payload, skipping",
				zap.String("overflow_id", uuidText(row.ID)),
				zap.Error(err),
			)
			continue
		}
		if err := persister.Replay(ctx, q, ev); err != nil {
			return 0, fmt.Errorf("replay overflow id=%s: %w", uuidText(row.ID), err)
		}
		ids = append(ids, row.ID)
	}

	if len(ids) > 0 {
		if err := q.DeleteOverflow(ctx, ids); err != nil {
			return 0, fmt.Errorf("delete batch: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return len(ids), nil
}

// ----- helpers --------------------------------------------------------------

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("invalid int env %s=%q", key, v)
	}
	return n
}

func buildNotifier(ctx context.Context, logger *zap.Logger) async.Notifier {
	topicARN := os.Getenv("REVIEW_NOTIFICATION_SNS_TOPIC_ARN")
	if topicARN == "" {
		return notify.NoopNotifier{Logger: logger}
	}
	n, err := notify.NewSNSNotifier(ctx, logger, topicARN)
	if err != nil {
		logger.Warn("SNS notifier init failed; falling back to noop", zap.Error(err))
		return notify.NoopNotifier{Logger: logger}
	}
	return n
}

func uuidText(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	const hex = "0123456789abcdef"
	out := make([]byte, 36)
	j := 0
	for i := 0; i < 16; i++ {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			out[j] = '-'
			j++
		}
		out[j] = hex[u.Bytes[i]>>4]
		out[j+1] = hex[u.Bytes[i]&0x0f]
		j += 2
	}
	return string(out)
}
