# Engine performance baseline

Benchmarks live in `engine_bench_test.go`. Run them with:

```bash
go test -bench=BenchmarkEvaluate -run=^$ ./internal/engine/
```

## Current numbers (Apple M4, Go 1.24)

| Bench | ns/op | allocs/op |
|---|---:|---:|
| `BenchmarkEvaluate` (3 rules, all metrics) | ~242 | 6 |
| `BenchmarkEvaluateNoRules` | ~125 | 5 |

That's ~4M evaluations/sec on a single core, leaving the entire 50ms P99
SLA budget to network, Postgres pool, and the async submit. If a future
optimization regresses past **500 ns/op** the SLA becomes vulnerable —
treat that as the alert threshold for the bench in CI.

## Tuning notes

- `RuleCache.Get` is a single-flight cache hit on the read lock; misses
  re-check under the write lock to avoid stampedes on Redis. The cache
  is already sub-microsecond on hits and not a hot-path bottleneck.
- `engine.Evaluate` allocates one `MetricResult` slice and a small
  result struct per call. A future optimization could pool the slice
  via `sync.Pool` if alloc count becomes an issue, but at 6 allocs/op
  there's no signal yet.
- Metrics math is straight float arithmetic — no heap. The dominant
  cost is the cohort_stats map lookup; if rules grow into the hundreds
  per pipeline we should pre-resolve groups into a slice indexed by
  rule ordinal at cache-load time.
