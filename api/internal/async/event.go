package async

import "time"

// EvaluationEvent is the payload published by the /v1/evaluate handler for
// background processing (audit log persistence, review-queue enqueueing,
// webhook delivery). All fields are caller-owned snapshots; the async pipeline
// must not retain references to the request body.
type EvaluationEvent struct {
	PipelineID    string                 // hex UUID
	Verdict       string                 // ALLOW | BLOCK | REVIEW
	FailedRuleID  string                 // optional — populated on BLOCK/REVIEW
	Reason        string                 // optional — populated on BLOCK/REVIEW
	Decision      string                 // caller-supplied decision identifier
	Attributes    map[string]interface{} // protected attributes submitted
	ModelOutput   map[string]interface{}
	MetricResults []byte                 // pre-marshalled JSON of MetricResult slice
	ReceivedAt    time.Time
}
