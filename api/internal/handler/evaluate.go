package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/async"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/db"
	"github.com/AdItyAsIngh1800/solution-challenge/api/internal/engine"
)

const idempotencyTTL = 60 * time.Second

// MaxEvaluateBodyBytes caps the request body for POST /v1/evaluate. The
// documented payload (pipeline_id, decision, attributes, optional model_output
// / cohort_stats / context) is comfortably < 16 KiB even with rich cohort
// stats; 64 KiB leaves headroom without giving a malicious caller a way to
// burn memory.
const MaxEvaluateBodyBytes int64 = 64 << 10

type EvaluateHandler struct {
	logger    *zap.Logger
	pgPool    *db.Pool
	redis     *db.RedisClient
	rules     *engine.RuleCache
	persister *async.Persister
}

func NewEvaluateHandler(logger *zap.Logger, pgPool *db.Pool, redisClient *db.RedisClient, rules *engine.RuleCache, persister *async.Persister) *EvaluateHandler {
	return &EvaluateHandler{
		logger:    logger,
		pgPool:    pgPool,
		redis:     redisClient,
		rules:     rules,
		persister: persister,
	}
}

type EvaluateRequest struct {
	PipelineID  string                                  `json:"pipeline_id"`
	Decision    string                                  `json:"decision"`
	Attributes  map[string]interface{}                  `json:"attributes"`
	ModelOutput map[string]interface{}                  `json:"model_output,omitempty"`
	CohortStats map[string]map[string]engine.GroupStats `json:"cohort_stats,omitempty"`
	Context     map[string]interface{}                  `json:"context,omitempty"`
}

type EvaluateResponse struct {
	Verdict       string                 `json:"verdict"`
	FailedRuleID  string                 `json:"failed_rule_id,omitempty"`
	Reason        string                 `json:"reason,omitempty"`
	MetricResults []engine.MetricResult  `json:"metric_results,omitempty"`
}

func (h *EvaluateHandler) Evaluate(w http.ResponseWriter, r *http.Request) {
	// Cap the body before any allocation. MaxBytesReader hooks into the
	// ResponseWriter so once tripped the connection is also closed cleanly
	// instead of being held open by a malicious client streaming gigabytes.
	r.Body = http.MaxBytesReader(w, r.Body, MaxEvaluateBodyBytes)

	var req EvaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			h.logger.Warn("evaluate body exceeded limit",
				zap.Int64("limit_bytes", maxBytesErr.Limit),
			)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{
				"error": "request body exceeds 64 KiB",
			})
			return
		}
		h.logger.Error("failed to decode request body", zap.Error(err))
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request payload"})
		return
	}

	if req.PipelineID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pipeline_id is required"})
		return
	}
	if req.Decision == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "decision is required"})
		return
	}
	if len(req.Attributes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "attributes are required"})
		return
	}

	// Idempotency check (Task 2.3)
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey != "" {
		redisKey := "idempotency:" + idempotencyKey
		val, err := h.redis.Get(r.Context(), redisKey).Result()
		if err == nil && val != "" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Idempotency-Cache", "HIT")
			_, _ = w.Write([]byte(val))
			return
		} else if err != nil && !errors.Is(err, goredis.Nil) {
			h.logger.Warn("idempotency cache read failed", zap.Error(err))
		}
	}

	rules, err := h.rules.Get(r.Context(), req.PipelineID)
	if err != nil {
		h.logger.Error("failed to load rules", zap.String("pipeline_id", req.PipelineID), zap.Error(err))
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load rules"})
		return
	}

	result, err := engine.EvaluateWithContext(r.Context(), engine.EvaluationContext{
		Attributes:  req.Attributes,
		ModelOutput: req.ModelOutput,
		CohortStats: req.CohortStats,
	}, rules)
	if err != nil {
		h.logger.Error("evaluation failed", zap.Error(err))
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "evaluation failed"})
		return
	}

	resp := EvaluateResponse{
		Verdict:       string(result.Verdict),
		FailedRuleID:  result.FailedRuleID,
		Reason:        result.FailureReason,
		MetricResults: result.MetricResults,
	}

	respBytes, err := json.Marshal(resp)
	if err != nil {
		h.logger.Error("failed to marshal response", zap.Error(err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if h.persister != nil {
		metricsJSON, _ := json.Marshal(result.MetricResults)
		h.persister.Submit(async.EvaluationEvent{
			PipelineID:    req.PipelineID,
			Verdict:       string(result.Verdict),
			FailedRuleID:  result.FailedRuleID,
			Reason:        result.FailureReason,
			Decision:      req.Decision,
			Attributes:    req.Attributes,
			ModelOutput:   req.ModelOutput,
			MetricResults: metricsJSON,
			ReceivedAt:    time.Now().UTC(),
		})
	}

	if idempotencyKey != "" {
		redisKey := "idempotency:" + idempotencyKey
		if err := h.redis.Set(r.Context(), redisKey, string(respBytes), idempotencyTTL).Err(); err != nil {
			h.logger.Warn("idempotency cache write failed", zap.Error(err))
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(respBytes)
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
