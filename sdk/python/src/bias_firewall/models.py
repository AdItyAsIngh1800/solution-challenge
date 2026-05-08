"""Pydantic models mirroring the Intercept API request/response shapes."""

from __future__ import annotations

from enum import Enum
from typing import Any, Dict, List, Optional

from pydantic import BaseModel, ConfigDict, Field


class Verdict(str, Enum):
    ALLOW = "ALLOW"
    BLOCK = "BLOCK"
    REVIEW = "REVIEW"


class GroupStats(BaseModel):
    """Aggregate outcome statistics for a single demographic group."""

    model_config = ConfigDict(extra="forbid")

    n: int = 0
    selection_rate: float = 0.0
    tpr: float = 0.0
    fpr: float = 0.0


class EvaluateRequest(BaseModel):
    """Payload sent to POST /v1/evaluate."""

    model_config = ConfigDict(extra="forbid")

    pipeline_id: str
    decision: str
    attributes: Dict[str, Any]
    model_output: Optional[Dict[str, Any]] = None
    cohort_stats: Optional[Dict[str, Dict[str, GroupStats]]] = None
    context: Optional[Dict[str, Any]] = None


class MetricResult(BaseModel):
    model_config = ConfigDict(extra="ignore")

    rule_id: str
    metric: str
    threshold: float
    actual: float
    passed: bool
    reason: Optional[str] = None
    insufficient: bool = False


class EvaluateResponse(BaseModel):
    model_config = ConfigDict(extra="ignore")

    verdict: Verdict
    failed_rule_id: Optional[str] = None
    reason: Optional[str] = None
    metric_results: List[MetricResult] = Field(default_factory=list)
