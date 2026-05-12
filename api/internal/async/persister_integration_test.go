// Integration tests for the persister against a real Postgres. Locks in
// the audit_log.details contract that the unit normaliser (task 15)
// guards at the boundary, end-to-end through pgx + JSONB encoding.
//
// Build-tagged behind `persister_integration` so plain `go test ./...`
// skips it. CI runs it with the tag against the docker-compose Postgres.
//
//	docker compose -f tests/e2e/docker-compose.yml up -d postgres
//	psql "$BF_PERSISTER_TEST_DB" -f api/schema/schema.sql
//	BF_PERSISTER_TEST_DB=postgres://admin:admin@localhost:5432/bias_firewall?sslmode=disable \
//	  go test -tags=persister_integration -count=1 ./api/internal/async/...

//go:build persister_integration

package async

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/config"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
)

// Three input shapes the handler can produce; the column must come back
// as a JSON array every time. This is the wire-level guarantee that
// dashboard CSV export and audit-archive both rely on.
func TestPersister_AuditDetailsAlwaysArray(t *testing.T) {
	dbURL := os.Getenv("BF_PERSISTER_TEST_DB")
	if dbURL == "" {
		t.Skip("set BF_PERSISTER_TEST_DB to enable persister integration tests")
	}

	ctx := context.Background()
	pool, cleanup := setupTestPool(t, ctx, dbURL)
	defer cleanup()

	persister := NewPersister(zap.NewNop(), pool, PersisterOptions{})
	persister.Start(ctx)
	defer persister.Stop()

	seedPipeline(t, ctx, pool, "11111111-1111-1111-1111-111111111111")

	cases := []struct {
		name          string
		metricResults []byte
		wantJSONShape string // shape we expect to read back
	}{
		{
			name:          "nil MetricResults (engine ALLOW path)",
			metricResults: nil,
			wantJSONShape: "[]",
		},
		{
			name:          "literal null bytes (json.Marshal of typed nil)",
			metricResults: []byte("null"),
			wantJSONShape: "[]",
		},
		{
			name: "real metric array (BLOCK path) round-trips intact",
			metricResults: []byte(
				`[{"rule_id":"r1","metric":"disparate_impact","threshold":0.8,"actual":0.61,"passed":false}]`,
			),
			wantJSONShape: `[{"rule_id":"r1","metric":"disparate_impact","threshold":0.8,"actual":0.61,"passed":false}]`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			submitted := persister.Submit(EvaluationEvent{
				PipelineID:    "11111111-1111-1111-1111-111111111111",
				Verdict:       "ALLOW",
				Decision:      "approve",
				Attributes:    map[string]interface{}{"gender": "F"},
				MetricResults: c.metricResults,
				ReceivedAt:    time.Now().UTC(),
			})
			if !submitted {
				t.Fatal("Submit returned false — buffer is full or persister has stopped")
			}

			// Read back the most recently inserted audit_log row for this
			// pipeline. The persister worker runs async, so poll briefly.
			var got string
			deadline := time.Now().Add(2 * time.Second)
			for {
				err := pool.Pool.QueryRow(ctx,
					`SELECT a.details::text
					   FROM audit_log a
					   JOIN decisions d ON a.decision_id = d.id
					  WHERE d.pipeline_id = $1
					  ORDER BY a.created_at DESC
					  LIMIT 1`,
					"11111111-1111-1111-1111-111111111111",
				).Scan(&got)
				if err == nil && got != "" {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("audit_log row never arrived: err=%v", err)
				}
				time.Sleep(20 * time.Millisecond)
			}

			// Compare JSON-shape, not byte-for-byte: Postgres normalises
			// whitespace and key ordering in jsonb, so the stored repr
			// won't match the input string literally.
			assertJSONShape(t, got, c.wantJSONShape)

			// Hard guard: the column must never be JSON null. dashboard
			// export and audit-archive both crash on null.
			if got == "null" {
				t.Fatalf("audit_log.details was JSON null — normaliser failed to engage")
			}

			// Truncate so the next subcase starts clean.
			truncateRows(t, ctx, pool)
		})
	}
}

// ----- helpers ---------------------------------------------------------------

func setupTestPool(t *testing.T, ctx context.Context, url string) (*db.Pool, func()) {
	t.Helper()
	cfg := config.DatabaseConfig{
		URL: url, MaxConns: 4, MinConns: 1,
		MaxConnLifetime: 5 * time.Minute, MaxConnIdleTime: time.Minute,
	}
	pool, err := db.NewPostgresPool(ctx, cfg)
	if err != nil {
		t.Fatalf("postgres pool: %v", err)
	}
	// Wipe any leftover state from previous test runs.
	truncateRows(t, ctx, pool)
	return pool, pool.Close
}

func seedPipeline(t *testing.T, ctx context.Context, pool *db.Pool, pipelineID string) {
	t.Helper()
	seeds := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, clerk_id, email)
		  VALUES ('00000000-0000-0000-0000-000000000001','user_persister_test','p@test.com')
		  ON CONFLICT DO NOTHING`, nil},
		{`INSERT INTO pipelines (id, user_id, name)
		  VALUES ($1,'00000000-0000-0000-0000-000000000001','pipe_persister_test')
		  ON CONFLICT DO NOTHING`, []any{pipelineID}},
	}
	for _, s := range seeds {
		if _, err := pool.Pool.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
}

func truncateRows(t *testing.T, ctx context.Context, pool *db.Pool) {
	t.Helper()
	// audit_log has DELETE revoked from PUBLIC (task 3) and the BEFORE-DELETE
	// trigger only exempts bias_archive (task 4). The test DB role we use
	// here is the schema owner, so we disable the trigger for the truncate.
	// Same pattern audit-archive will follow once role-separation lands in
	// every env.
	_, _ = pool.Pool.Exec(ctx, "ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_delete")
	_, _ = pool.Pool.Exec(ctx, "ALTER TABLE audit_log DISABLE TRIGGER audit_log_no_update")
	defer func() {
		_, _ = pool.Pool.Exec(ctx, "ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_delete")
		_, _ = pool.Pool.Exec(ctx, "ALTER TABLE audit_log ENABLE TRIGGER audit_log_no_update")
	}()
	for _, table := range []string{"audit_log", "review_queue", "decisions"} {
		if _, err := pool.Pool.Exec(ctx, "DELETE FROM "+table); err != nil {
			t.Fatalf("truncate %s: %v", table, err)
		}
	}
}

func assertJSONShape(t *testing.T, got, want string) {
	t.Helper()
	var gotV, wantV any
	if err := json.Unmarshal([]byte(got), &gotV); err != nil {
		t.Fatalf("invalid JSON returned by pg: %q (err=%v)", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantV); err != nil {
		t.Fatalf("invalid JSON in expected: %q (err=%v)", want, err)
	}
	gotN, _ := json.Marshal(gotV)
	wantN, _ := json.Marshal(wantV)
	if string(gotN) != string(wantN) {
		t.Fatalf("audit_log.details mismatch\n got: %s\nwant: %s", gotN, wantN)
	}
}
