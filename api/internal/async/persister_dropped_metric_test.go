package async

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
)

// Wires a manual MeterProvider through the global so the persister picks
// it up from otel.Meter(meterName). Returns the reader so the test can
// pull recorded data points without standing up an OTLP collector.
func installManualMeter(t *testing.T) *metric.ManualReader {
	t.Helper()
	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(mp)
	t.Cleanup(func() { otel.SetMeterProvider(prev) })
	return reader
}

// readDroppedByVerdict pulls the bias_firewall.persister.dropped_total
// counter out of the reader and indexes the totals by their verdict
// attribute so a test can assert per-verdict accounting.
func readDroppedByVerdict(t *testing.T, reader *metric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	totals := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "bias_firewall.persister.dropped_total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("expected Sum[int64], got %T", m.Data)
			}
			for _, dp := range sum.DataPoints {
				v, _ := dp.Attributes.Value(attribute.Key("verdict"))
				totals[v.AsString()] += dp.Value
			}
		}
	}
	return totals
}

// Overflow scenario: buffer size = 1, submit 5 events without starting the
// worker, the counter must increment by 4 with the right verdict labels.
func TestPersister_DroppedCounter_IncrementsWithVerdictAttribute(t *testing.T) {
	reader := installManualMeter(t)

	// nil pool/queries are fine — Submit never touches them on the drop path.
	p := NewPersister(zap.NewNop(), (*db.Pool)(nil), PersisterOptions{BufferSize: 1})
	// Worker is NOT started — channel will fill after the first Submit.

	events := []EvaluationEvent{
		{Verdict: "BLOCK"},  // 1st: enqueued
		{Verdict: "BLOCK"},  // 2nd onward: dropped
		{Verdict: "REVIEW"},
		{Verdict: "BLOCK"},
		{Verdict: "ALLOW"},
	}
	enqueued, dropped := 0, 0
	for _, ev := range events {
		if p.Submit(ev) {
			enqueued++
		} else {
			dropped++
		}
	}
	if enqueued != 1 || dropped != 4 {
		t.Fatalf("expected 1 enqueued / 4 dropped, got %d / %d", enqueued, dropped)
	}

	got := readDroppedByVerdict(t, reader)
	want := map[string]int64{"BLOCK": 2, "REVIEW": 1, "ALLOW": 1}
	if len(got) != len(want) {
		t.Fatalf("verdict labels mismatch\n got: %v\nwant: %v", got, want)
	}
	for v, w := range want {
		if got[v] != w {
			t.Fatalf("verdict=%q: got %d drops, want %d (full map: %v)", v, got[v], w, got)
		}
	}
}

// No-overflow scenario: buffer is large enough, counter stays at zero — we
// must never spuriously increment on the happy path.
func TestPersister_DroppedCounter_QuietOnHappyPath(t *testing.T) {
	reader := installManualMeter(t)
	p := NewPersister(zap.NewNop(), (*db.Pool)(nil), PersisterOptions{BufferSize: 8})

	for i := 0; i < 8; i++ {
		if !p.Submit(EvaluationEvent{Verdict: "ALLOW"}) {
			t.Fatalf("unexpected drop at event %d (buffer should fit 8)", i)
		}
	}
	got := readDroppedByVerdict(t, reader)
	if len(got) != 0 {
		t.Fatalf("counter should be quiet on happy path; got: %v", got)
	}
}
