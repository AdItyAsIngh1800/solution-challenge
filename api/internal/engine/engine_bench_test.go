package engine

import (
	"context"
	"testing"
)

// BenchmarkEvaluate establishes the rules-engine baseline. The hot path is
// pure CPU and the engine must stay under ~5µs per call so the < 50ms P99
// budget is dominated by network and Postgres, not by us.
//
// Run: `go test -bench=BenchmarkEvaluate -run=^$ ./internal/engine/`
func BenchmarkEvaluate(b *testing.B) {
	rules := []Rule{
		{
			ID: "r1", Metric: MetricDisparateImpact,
			ProtectedAttribute: "gender", PrivilegedClass: "M", UnprivilegedClass: "F",
			Threshold: 0.8, ActionOnFail: VerdictBlock,
		},
		{
			ID: "r2", Metric: MetricDemographicParity,
			ProtectedAttribute: "race", PrivilegedClass: "white", UnprivilegedClass: "non_white",
			Threshold: 0.05, ActionOnFail: VerdictReview,
		},
		{
			ID: "r3", Metric: MetricEqualizedOdds,
			ProtectedAttribute: "age_band", PrivilegedClass: "25_45", UnprivilegedClass: "over_45",
			Threshold: 0.10, ActionOnFail: VerdictReview,
		},
	}
	cohort := map[string]map[string]GroupStats{
		"gender": {
			"M": {N: 1000, SelectionRate: 0.62, TPR: 0.7, FPR: 0.1},
			"F": {N: 1000, SelectionRate: 0.55, TPR: 0.65, FPR: 0.11},
		},
		"race": {
			"white":     {SelectionRate: 0.62},
			"non_white": {SelectionRate: 0.60},
		},
		"age_band": {
			"25_45":   {TPR: 0.70, FPR: 0.10},
			"over_45": {TPR: 0.65, FPR: 0.12},
		},
	}
	ctx := EvaluationContext{
		Attributes:  map[string]interface{}{"gender": "F", "age": 34},
		CohortStats: cohort,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := EvaluateWithContext(context.Background(), ctx, rules)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEvaluateNoRules(b *testing.B) {
	ctx := EvaluationContext{Attributes: map[string]interface{}{"gender": "F"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = EvaluateWithContext(context.Background(), ctx, nil)
	}
}
