package engine

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

const tracerName = "github.com/AdItyAsIngh1800/solution-challenge/api/internal/engine"

// Verdict represents the outcome of a rule evaluation
type Verdict string

const (
	VerdictAllow  Verdict = "ALLOW"
	VerdictBlock  Verdict = "BLOCK"
	VerdictReview Verdict = "REVIEW"
)

// MetricType defines the supported fairness metrics
type MetricType string

const (
	MetricDisparateImpact   MetricType = "disparate_impact"
	MetricDemographicParity MetricType = "demographic_parity"
	MetricEqualizedOdds     MetricType = "equalized_odds"
)

// Rule represents a fairness rule to evaluate
type Rule struct {
	ID                 string     `json:"id"`
	PipelineID         string     `json:"pipeline_id"`
	Metric             MetricType `json:"metric"`
	ProtectedAttribute string     `json:"protected_attribute"`
	PrivilegedClass    string     `json:"privileged_class"`
	UnprivilegedClass  string     `json:"unprivileged_class"`
	Threshold          float64    `json:"threshold"`
	ActionOnFail       Verdict    `json:"action_on_fail"`
}

// EvaluationContext is the input passed to the rules engine for a single decision.
type EvaluationContext struct {
	Attributes  map[string]interface{}
	ModelOutput map[string]interface{}
	// CohortStats[protectedAttribute][groupValue] — caller-supplied aggregates
	// used by the fairness metrics. See engine/metrics.go for the shape.
	CohortStats map[string]map[string]GroupStats
}

// MetricResult is the per-rule numeric outcome reported back to the caller.
type MetricResult struct {
	RuleID     string     `json:"rule_id"`
	Metric     MetricType `json:"metric"`
	Threshold  float64    `json:"threshold"`
	Actual     float64    `json:"actual"`
	Passed     bool       `json:"passed"`
	Reason     string     `json:"reason,omitempty"`
	Insufficient bool     `json:"insufficient,omitempty"`
}

// EvaluationResult represents the detailed result of an evaluation
type EvaluationResult struct {
	Verdict       Verdict        `json:"verdict"`
	FailedRuleID  string         `json:"failed_rule_id,omitempty"`
	FailureReason string         `json:"failure_reason,omitempty"`
	MetricResults []MetricResult `json:"metric_results,omitempty"`
}

// Evaluate evaluates a decision against a set of rules with zero I/O.
// Order of precedence on failure: the first BLOCK wins, otherwise the first REVIEW.
func Evaluate(ctx EvaluationContext, rules []Rule) (EvaluationResult, error) {
	return EvaluateWithContext(context.Background(), ctx, rules)
}

// EvaluateWithContext is the trace-aware variant; the handler should always
// call this so the engine span is parented to the HTTP span.
func EvaluateWithContext(traceCtx context.Context, ctx EvaluationContext, rules []Rule) (EvaluationResult, error) {
	_, span := otel.Tracer(tracerName).Start(traceCtx, "engine.Evaluate")
	defer span.End()
	span.SetAttributes(attribute.Int("rules.count", len(rules)))

	if len(rules) == 0 {
		span.SetAttributes(attribute.String("verdict", string(VerdictAllow)))
		return EvaluationResult{Verdict: VerdictAllow}, nil
	}

	results := make([]MetricResult, 0, len(rules))
	var firstBlock, firstReview *MetricResult

	for _, rule := range rules {
		mr, err := evaluateRule(ctx, rule)
		if err != nil {
			return EvaluationResult{}, fmt.Errorf("evaluate rule %s: %w", rule.ID, err)
		}
		results = append(results, mr)
		if mr.Passed {
			continue
		}
		// Insufficient cohort data downgrades to REVIEW regardless of rule.ActionOnFail.
		action := rule.ActionOnFail
		if mr.Insufficient {
			action = VerdictReview
		}
		switch action {
		case VerdictBlock:
			if firstBlock == nil {
				cp := mr
				firstBlock = &cp
			}
		case VerdictReview:
			if firstReview == nil {
				cp := mr
				firstReview = &cp
			}
		}
	}

	switch {
	case firstBlock != nil:
		span.SetAttributes(attribute.String("verdict", string(VerdictBlock)), attribute.String("rule.failed", firstBlock.RuleID))
		return EvaluationResult{
			Verdict:       VerdictBlock,
			FailedRuleID:  firstBlock.RuleID,
			FailureReason: firstBlock.Reason,
			MetricResults: results,
		}, nil
	case firstReview != nil:
		span.SetAttributes(attribute.String("verdict", string(VerdictReview)), attribute.String("rule.failed", firstReview.RuleID))
		return EvaluationResult{
			Verdict:       VerdictReview,
			FailedRuleID:  firstReview.RuleID,
			FailureReason: firstReview.Reason,
			MetricResults: results,
		}, nil
	default:
		span.SetAttributes(attribute.String("verdict", string(VerdictAllow)))
		return EvaluationResult{
			Verdict:       VerdictAllow,
			MetricResults: results,
		}, nil
	}
}

func evaluateRule(ctx EvaluationContext, rule Rule) (MetricResult, error) {
	mr := MetricResult{
		RuleID:    rule.ID,
		Metric:    rule.Metric,
		Threshold: rule.Threshold,
	}

	priv, unpriv, ok := lookupGroups(ctx, rule)
	if !ok {
		mr.Passed = false
		mr.Insufficient = true
		mr.Reason = fmt.Sprintf("insufficient cohort_stats for attribute %q (privileged=%q, unprivileged=%q)",
			rule.ProtectedAttribute, rule.PrivilegedClass, rule.UnprivilegedClass)
		return mr, nil
	}

	switch rule.Metric {
	case MetricDisparateImpact:
		ratio, valid := disparateImpactRatio(priv, unpriv)
		if !valid {
			mr.Passed = false
			mr.Insufficient = true
			mr.Reason = "privileged selection_rate is zero; disparate impact undefined"
			return mr, nil
		}
		mr.Actual = ratio
		mr.Passed = ratio >= rule.Threshold
		if !mr.Passed {
			mr.Reason = fmt.Sprintf("disparate impact ratio %.3f < threshold %.3f", ratio, rule.Threshold)
		}
	case MetricDemographicParity:
		diff := demographicParityDifference(priv, unpriv)
		mr.Actual = diff
		mr.Passed = diff <= rule.Threshold
		if !mr.Passed {
			mr.Reason = fmt.Sprintf("demographic parity difference %.3f > threshold %.3f", diff, rule.Threshold)
		}
	case MetricEqualizedOdds:
		diff := equalizedOddsDifference(priv, unpriv)
		mr.Actual = diff
		mr.Passed = diff <= rule.Threshold
		if !mr.Passed {
			mr.Reason = fmt.Sprintf("equalized odds difference %.3f > threshold %.3f", diff, rule.Threshold)
		}
	default:
		return mr, fmt.Errorf("unknown metric type: %s", rule.Metric)
	}

	return mr, nil
}

func lookupGroups(ctx EvaluationContext, rule Rule) (GroupStats, GroupStats, bool) {
	if ctx.CohortStats == nil {
		return GroupStats{}, GroupStats{}, false
	}
	groups, ok := ctx.CohortStats[rule.ProtectedAttribute]
	if !ok {
		return GroupStats{}, GroupStats{}, false
	}
	priv, pok := groups[rule.PrivilegedClass]
	unpriv, uok := groups[rule.UnprivilegedClass]
	if !pok || !uok {
		return GroupStats{}, GroupStats{}, false
	}
	return priv, unpriv, true
}
