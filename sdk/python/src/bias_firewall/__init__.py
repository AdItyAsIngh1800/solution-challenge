"""Bias Firewall Python SDK — pre-execution fairness checks for ML decisions."""

from .client import AsyncBiasFirewall, BiasFirewall
from .errors import (
    BiasFirewallError,
    CircuitOpenError,
    EvaluationTimeout,
    TransportError,
)
from .models import (
    EvaluateRequest,
    EvaluateResponse,
    GroupStats,
    MetricResult,
    Verdict,
)

__all__ = [
    "AsyncBiasFirewall",
    "BiasFirewall",
    "BiasFirewallError",
    "CircuitOpenError",
    "EvaluateRequest",
    "EvaluateResponse",
    "EvaluationTimeout",
    "GroupStats",
    "MetricResult",
    "TransportError",
    "Verdict",
]

__version__ = "0.1.0"
