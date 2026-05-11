// Append-only enforcement for audit_log (SOC 2 PI1.4).
//
// Build-tagged behind `audit_immutability` because it needs a real Postgres
// instance and exercises role-level grants. CI runs it against the same
// docker-compose stack used by the e2e suite. Unit `go test ./...` runs
// skip it.
//
//	docker compose -f tests/e2e/docker-compose.yml up -d postgres
//	psql "$BF_AUDIT_TEST_ADMIN_URL" -f api/schema/schema.sql
//	BF_AUDIT_TEST_ADMIN_URL=postgres://admin:admin@localhost:5432/bias_firewall?sslmode=disable \
//	BF_AUDIT_TEST_APP_URL=postgres://bias_app:app_pwd@localhost:5432/bias_firewall?sslmode=disable \
//	BF_AUDIT_TEST_ARCHIVE_URL=postgres://bias_archive:archive_pwd@localhost:5432/bias_firewall?sslmode=disable \
//	  go test -tags=audit_immutability -count=1 ./api/internal/db/...

//go:build audit_immutability

package db

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Five-case truth table from ROADMAP task 5 / docs/compliance/soc2-readiness.md PI1.4:
//
//	role          | INSERT  | UPDATE  | DELETE
//	bias_app      |  ✓      |  ✗      |  ✗      (GRANT-blocked)
//	bias_archive  |  ✗      |  ✗      |  ✓      (GRANT + WHEN-exempt trigger)
//	owner/admin   |  ✓      |  ✗      |  ✗      (trigger-blocked; GRANT bypassed)
//
// Each case is its own subtest so a regression points at the exact column.
func TestAuditLogImmutability(t *testing.T) {
	ctx := context.Background()

	adminURL := requireEnv(t, "BF_AUDIT_TEST_ADMIN_URL")
	appURL := requireEnv(t, "BF_AUDIT_TEST_APP_URL")
	archiveURL := requireEnv(t, "BF_AUDIT_TEST_ARCHIVE_URL")

	admin := mustConnect(t, ctx, adminURL)
	defer admin.Close()
	app := mustConnect(t, ctx, appURL)
	defer app.Close()
	archive := mustConnect(t, ctx, archiveURL)
	defer archive.Close()

	// Seed: decision row + one audit_log row owned by the seeded decision.
	// pgx's prepared-statement path doesn't accept multi-statement bodies, so
	// each INSERT goes through its own Exec.
	seedDecisionID := "11111111-1111-1111-1111-111111111111"
	seeds := []struct {
		label string
		sql   string
		args  []any
	}{
		{
			"users",
			`INSERT INTO users (id, clerk_id, email)
			 VALUES ('00000000-0000-0000-0000-000000000001','user_audit_test','audit@test.com')
			 ON CONFLICT DO NOTHING`,
			nil,
		},
		{
			"pipelines",
			`INSERT INTO pipelines (id, user_id, name)
			 VALUES ('00000000-0000-0000-0000-0000000000a1','00000000-0000-0000-0000-000000000001','pipe_audit_test')
			 ON CONFLICT DO NOTHING`,
			nil,
		},
		{
			"decisions",
			`INSERT INTO decisions (id, pipeline_id, verdict)
			 VALUES ($1,'00000000-0000-0000-0000-0000000000a1','BLOCK')
			 ON CONFLICT DO NOTHING`,
			[]any{seedDecisionID},
		},
	}
	for _, s := range seeds {
		if _, err := admin.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("seed %s: %v", s.label, err)
		}
	}

	t.Run("bias_app can INSERT", func(t *testing.T) {
		var id string
		err := app.QueryRow(ctx,
			`INSERT INTO audit_log (decision_id, details) VALUES ($1, '{"role":"app"}') RETURNING id::text`,
			seedDecisionID).Scan(&id)
		if err != nil {
			t.Fatalf("expected INSERT to succeed for bias_app, got: %v", err)
		}
	})

	t.Run("bias_app cannot UPDATE", func(t *testing.T) {
		_, err := app.Exec(ctx, `UPDATE audit_log SET details = '{}'`)
		assertDenied(t, err, "bias_app UPDATE")
	})

	t.Run("bias_app cannot DELETE", func(t *testing.T) {
		_, err := app.Exec(ctx, `DELETE FROM audit_log`)
		assertDenied(t, err, "bias_app DELETE")
	})

	t.Run("schema_owner UPDATE is trigger-blocked", func(t *testing.T) {
		_, err := admin.Exec(ctx, `UPDATE audit_log SET details = '{}'`)
		assertImmutableTrigger(t, err, "owner UPDATE")
	})

	t.Run("schema_owner DELETE is trigger-blocked", func(t *testing.T) {
		_, err := admin.Exec(ctx, `DELETE FROM audit_log WHERE details->>'role' = 'app'`)
		assertImmutableTrigger(t, err, "owner DELETE")
	})

	t.Run("bias_archive cannot INSERT", func(t *testing.T) {
		_, err := archive.Exec(ctx,
			`INSERT INTO audit_log (decision_id, details) VALUES ($1, '{}')`, seedDecisionID)
		assertDenied(t, err, "bias_archive INSERT")
	})

	t.Run("bias_archive cannot UPDATE", func(t *testing.T) {
		_, err := archive.Exec(ctx, `UPDATE audit_log SET details = '{}'`)
		assertDenied(t, err, "bias_archive UPDATE")
	})

	t.Run("bias_archive CAN DELETE", func(t *testing.T) {
		// Run *last* because it removes the rows seeded above.
		tag, err := archive.Exec(ctx, `DELETE FROM audit_log WHERE details->>'role' = 'app'`)
		if err != nil {
			t.Fatalf("expected DELETE to succeed for bias_archive, got: %v", err)
		}
		if tag.RowsAffected() == 0 {
			t.Fatal("expected bias_archive DELETE to remove the seeded row, got 0 rows")
		}
	})
}

func requireEnv(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Skipf("missing %s — set it to enable audit immutability tests", key)
	}
	return v
}

func mustConnect(t *testing.T, ctx context.Context, url string) *pgxpool.Pool {
	t.Helper()
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(cctx, url)
	if err != nil {
		t.Fatalf("connect %s: %v", url, err)
	}
	if err := pool.Ping(cctx); err != nil {
		t.Fatalf("ping %s: %v", url, err)
	}
	return pool
}

func assertDenied(t *testing.T, err error, label string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected permission denied, got nil", label)
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("%s: expected 'permission denied', got: %v", label, err)
	}
}

func assertImmutableTrigger(t *testing.T, err error, label string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected immutability trigger to raise, got nil", label)
	}
	if !strings.Contains(err.Error(), "audit_log is append-only") {
		t.Fatalf("%s: expected 'audit_log is append-only', got: %v", label, err)
	}
}
