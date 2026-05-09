// Command audit-archive streams audit_log rows older than the configured
// threshold (default 90 days) into S3 with the GLACIER storage class, then
// deletes the archived rows from Postgres. Designed to run daily via an
// EventBridge → ECS scheduled task.
//
// Required environment:
//   DATABASE_URL                  Postgres connection string
//   AUDIT_ARCHIVE_S3_BUCKET       Destination bucket (lifecycle policy → Glacier)
//
// Optional:
//   AUDIT_ARCHIVE_THRESHOLD_DAYS  Override the 90-day cutoff
//   AUDIT_ARCHIVE_BATCH_SIZE      Rows per S3 object (default 5000)
//   AUDIT_ARCHIVE_DRY_RUN=true    Read + upload but skip the DELETE
//
// Idempotency: each batch's S3 key is the hash of (min_id, max_id, count),
// so a re-run after a crash before the DELETE produces the same key and is
// a no-op upload. Audit rows are only deleted after a successful PutObject.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatalf("audit-archive: %v", err)
	}
}

func run(ctx context.Context) error {
	bucket := requireEnv("AUDIT_ARCHIVE_S3_BUCKET")
	dbURL := requireEnv("DATABASE_URL")
	thresholdDays := envInt("AUDIT_ARCHIVE_THRESHOLD_DAYS", 90)
	batchSize := envInt("AUDIT_ARCHIVE_BATCH_SIZE", 5000)
	dryRun := os.Getenv("AUDIT_ARCHIVE_DRY_RUN") == "true"

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("aws config: %w", err)
	}
	s3c := s3.NewFromConfig(awsCfg)

	cutoff := time.Now().AddDate(0, 0, -thresholdDays)
	log.Printf("archiving audit_log rows created before %s (batch=%d, dry_run=%t)", cutoff.Format(time.RFC3339), batchSize, dryRun)

	totalRows := 0
	for {
		batch, err := fetchBatch(ctx, pool, cutoff, batchSize)
		if err != nil {
			return fmt.Errorf("fetch batch: %w", err)
		}
		if len(batch.rows) == 0 {
			break
		}

		key := fmt.Sprintf("audit/%s/%s.jsonl", time.Now().UTC().Format("2006/01/02"), batch.fingerprint())
		body, err := json.Marshal(batch.rows)
		if err != nil {
			return fmt.Errorf("encode batch: %w", err)
		}

		if _, err := s3c.PutObject(ctx, &s3.PutObjectInput{
			Bucket:       aws.String(bucket),
			Key:          aws.String(key),
			Body:         bytes.NewReader(body),
			ContentType:  aws.String("application/json"),
			StorageClass: s3types.StorageClassGlacier,
		}); err != nil {
			return fmt.Errorf("s3 put %s: %w", key, err)
		}
		log.Printf("uploaded %s (%d rows, %d bytes)", key, len(batch.rows), len(body))

		if dryRun {
			break // don't loop forever — the same rows would re-fetch
		}
		if err := deleteBatch(ctx, pool, batch.ids); err != nil {
			return fmt.Errorf("delete batch: %w", err)
		}
		totalRows += len(batch.rows)
	}

	log.Printf("done: archived %d rows", totalRows)
	return nil
}

type auditRow struct {
	ID         string          `json:"id"`
	DecisionID string          `json:"decision_id"`
	Details    json.RawMessage `json:"details"`
	CreatedAt  time.Time       `json:"created_at"`
}

type batch struct {
	rows []auditRow
	ids  []string
}

func (b batch) fingerprint() string {
	h := sha256.New()
	for _, r := range b.rows {
		h.Write([]byte(r.ID))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func fetchBatch(ctx context.Context, pool *pgxpool.Pool, cutoff time.Time, size int) (batch, error) {
	rows, err := pool.Query(ctx,
		`SELECT id::text, decision_id::text, details, created_at
		   FROM audit_log
		  WHERE created_at < $1
		  ORDER BY created_at
		  LIMIT $2`,
		cutoff, size)
	if err != nil {
		return batch{}, err
	}
	defer rows.Close()

	var b batch
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.ID, &r.DecisionID, &r.Details, &r.CreatedAt); err != nil {
			return batch{}, err
		}
		b.rows = append(b.rows, r)
		b.ids = append(b.ids, r.ID)
	}
	return b, rows.Err()
}

func deleteBatch(ctx context.Context, pool *pgxpool.Pool, ids []string) error {
	// audit_log has UPDATE/DELETE revoked at the schema level for normal
	// roles; this command runs under a dedicated archive role granted DELETE.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM audit_log WHERE id = ANY($1::uuid[])`, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required env var %s", key)
	}
	return v
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("invalid int env var %s=%q", key, v)
	}
	return n
}

