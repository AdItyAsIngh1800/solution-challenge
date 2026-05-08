package engine

import "math"

// GroupStats describes outcome statistics for a single demographic group
// over a recent cohort window. The Intercept API expects callers to attach
// these aggregates under context.cohort_stats[<protected_attribute>] when
// they want a fairness rule of the corresponding metric to be evaluated.
type GroupStats struct {
	N             int     `json:"n"`
	SelectionRate float64 `json:"selection_rate"`
	TPR           float64 `json:"tpr"`
	FPR           float64 `json:"fpr"`
}

// disparateImpactRatio = unprivileged.selection_rate / privileged.selection_rate
// Fails when the ratio falls below the configured threshold (e.g. 0.80 for the EEOC 4/5ths rule).
func disparateImpactRatio(privileged, unprivileged GroupStats) (float64, bool) {
	if privileged.SelectionRate == 0 {
		return 0, false
	}
	return unprivileged.SelectionRate / privileged.SelectionRate, true
}

// demographicParityDifference = |privileged.selection_rate - unprivileged.selection_rate|
// Fails when the absolute gap exceeds the configured threshold.
func demographicParityDifference(privileged, unprivileged GroupStats) float64 {
	return math.Abs(privileged.SelectionRate - unprivileged.SelectionRate)
}

// equalizedOddsDifference = max(|TPR_p - TPR_u|, |FPR_p - FPR_u|)
// Fails when either the true-positive or false-positive rate gap exceeds the configured threshold.
func equalizedOddsDifference(privileged, unprivileged GroupStats) float64 {
	tprGap := math.Abs(privileged.TPR - unprivileged.TPR)
	fprGap := math.Abs(privileged.FPR - unprivileged.FPR)
	if tprGap > fprGap {
		return tprGap
	}
	return fprGap
}
