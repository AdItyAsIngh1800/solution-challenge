"""Sync and async Bias Firewall clients."""

from __future__ import annotations

import asyncio
import random
import time
import uuid
from typing import Any, Dict, Optional

import httpx

from .circuit_breaker import CircuitBreaker
from .errors import ApiError, CircuitOpenError, EvaluationTimeout, TransportError
from .models import EvaluateRequest, EvaluateResponse, GroupStats, Verdict

_USER_AGENT = "bias-firewall-python/0.1.0"

# 429 is retryable but special: the server tells us how long to wait via
# `Retry-After`. 502/503/504 use our own exponential backoff.
_RETRYABLE_STATUS = {429, 502, 503, 504}


def _parse_retry_after(resp: httpx.Response) -> Optional[float]:
    """Parse a Retry-After header.

    RFC 7231 §7.1.3 allows either an integer number of seconds (e.g. ``"1"``)
    or an HTTP-date (e.g. ``"Wed, 21 Oct 2026 07:28:00 GMT"``). Returns the
    delay in seconds, or ``None`` if absent or malformed. The result is
    clamped to ``[0, 60]`` so a misbehaving server can't park the SDK for
    longer than our own circuit-breaker window.
    """
    raw = resp.headers.get("Retry-After")
    if not raw:
        return None
    raw = raw.strip()
    # Integer-seconds form.
    try:
        return min(60.0, max(0.0, float(raw)))
    except ValueError:
        pass
    # HTTP-date form. parsedate_to_datetime returns a tz-aware datetime.
    try:
        from email.utils import parsedate_to_datetime
        import datetime as _dt

        dt = parsedate_to_datetime(raw)
        delta = (dt - _dt.datetime.now(tz=dt.tzinfo)).total_seconds()
        return min(60.0, max(0.0, delta))
    except (TypeError, ValueError):
        return None


class _ClientBase:
    """Shared configuration for sync/async clients."""

    def __init__(
        self,
        api_key: str,
        base_url: str = "https://api.bias-firewall.com",
        *,
        timeout: float = 0.250,
        max_retries: int = 2,
        retry_base_delay: float = 0.05,
        circuit_fail_threshold: int = 5,
        circuit_reset_timeout: float = 30.0,
        fallback_verdict: Optional[Verdict] = Verdict.BLOCK,
    ):
        if not api_key:
            raise ValueError("api_key is required")
        self._base_url = base_url.rstrip("/")
        self._timeout = timeout
        self._max_retries = max_retries
        self._retry_base_delay = retry_base_delay
        self._fallback_verdict = fallback_verdict
        self._headers = {
            "Authorization": f"Bearer {api_key}",
            "User-Agent": _USER_AGENT,
            "Content-Type": "application/json",
        }
        self._breaker = CircuitBreaker(
            fail_threshold=circuit_fail_threshold,
            reset_timeout=circuit_reset_timeout,
        )

    def _build_request(
        self,
        pipeline_id: str,
        decision: str,
        attributes: Dict[str, Any],
        *,
        model_output: Optional[Dict[str, Any]],
        cohort_stats: Optional[Dict[str, Dict[str, GroupStats]]],
        context: Optional[Dict[str, Any]],
    ) -> EvaluateRequest:
        return EvaluateRequest(
            pipeline_id=pipeline_id,
            decision=decision,
            attributes=attributes,
            model_output=model_output,
            cohort_stats=cohort_stats,
            context=context,
        )

    def _backoff(self, attempt: int) -> float:
        # Exponential backoff with jitter, capped at 1s.
        return min(1.0, self._retry_base_delay * (2**attempt)) * (0.5 + random.random() / 2)

    def _fallback(self) -> Optional[EvaluateResponse]:
        if self._fallback_verdict is None:
            return None
        return EvaluateResponse(
            verdict=self._fallback_verdict,
            reason="bias_firewall fallback (transport unavailable)",
        )


class BiasFirewall(_ClientBase):
    """Synchronous client."""

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self._http = httpx.Client(
            base_url=self._base_url,
            timeout=self._timeout,
            headers=self._headers,
        )

    def __enter__(self) -> "BiasFirewall":
        return self

    def __exit__(self, *exc) -> None:
        self.close()

    def close(self) -> None:
        self._http.close()

    def evaluate(
        self,
        pipeline_id: str,
        decision: str,
        attributes: Dict[str, Any],
        *,
        model_output: Optional[Dict[str, Any]] = None,
        cohort_stats: Optional[Dict[str, Dict[str, GroupStats]]] = None,
        context: Optional[Dict[str, Any]] = None,
        idempotency_key: Optional[str] = None,
    ) -> EvaluateResponse:
        if not self._breaker.allow():
            fb = self._fallback()
            if fb is not None:
                return fb
            raise CircuitOpenError("bias-firewall circuit breaker is open")

        req = self._build_request(
            pipeline_id, decision, attributes,
            model_output=model_output, cohort_stats=cohort_stats, context=context,
        )
        headers = {"Idempotency-Key": idempotency_key or str(uuid.uuid4())}
        body = req.model_dump(exclude_none=True)

        last_exc: Optional[Exception] = None
        for attempt in range(self._max_retries + 1):
            sleep_for: Optional[float] = None
            try:
                resp = self._http.post("/v1/evaluate", json=body, headers=headers)
            except httpx.TimeoutException as e:
                last_exc = EvaluationTimeout(str(e))
            except httpx.HTTPError as e:
                last_exc = TransportError(str(e))
            else:
                if resp.status_code < 400:
                    self._breaker.record_success()
                    return EvaluateResponse.model_validate(resp.json())
                if resp.status_code in _RETRYABLE_STATUS:
                    last_exc = ApiError(resp.status_code, resp.text)
                    # The server tells us the wait on 429; honour it.
                    sleep_for = _parse_retry_after(resp)
                else:
                    self._breaker.record_success()  # 4xx is a definitive answer
                    raise ApiError(resp.status_code, resp.text)
            if attempt < self._max_retries:
                time.sleep(sleep_for if sleep_for is not None else self._backoff(attempt))

        self._breaker.record_failure()
        fb = self._fallback()
        if fb is not None:
            return fb
        assert last_exc is not None
        raise last_exc


class AsyncBiasFirewall(_ClientBase):
    """Async client (httpx.AsyncClient)."""

    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self._http = httpx.AsyncClient(
            base_url=self._base_url,
            timeout=self._timeout,
            headers=self._headers,
        )

    async def __aenter__(self) -> "AsyncBiasFirewall":
        return self

    async def __aexit__(self, *exc) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        await self._http.aclose()

    async def evaluate(
        self,
        pipeline_id: str,
        decision: str,
        attributes: Dict[str, Any],
        *,
        model_output: Optional[Dict[str, Any]] = None,
        cohort_stats: Optional[Dict[str, Dict[str, GroupStats]]] = None,
        context: Optional[Dict[str, Any]] = None,
        idempotency_key: Optional[str] = None,
    ) -> EvaluateResponse:
        if not self._breaker.allow():
            fb = self._fallback()
            if fb is not None:
                return fb
            raise CircuitOpenError("bias-firewall circuit breaker is open")

        req = self._build_request(
            pipeline_id, decision, attributes,
            model_output=model_output, cohort_stats=cohort_stats, context=context,
        )
        headers = {"Idempotency-Key": idempotency_key or str(uuid.uuid4())}
        body = req.model_dump(exclude_none=True)

        last_exc: Optional[Exception] = None
        for attempt in range(self._max_retries + 1):
            sleep_for: Optional[float] = None
            try:
                resp = await self._http.post("/v1/evaluate", json=body, headers=headers)
            except httpx.TimeoutException as e:
                last_exc = EvaluationTimeout(str(e))
            except httpx.HTTPError as e:
                last_exc = TransportError(str(e))
            else:
                if resp.status_code < 400:
                    self._breaker.record_success()
                    return EvaluateResponse.model_validate(resp.json())
                if resp.status_code in _RETRYABLE_STATUS:
                    last_exc = ApiError(resp.status_code, resp.text)
                    sleep_for = _parse_retry_after(resp)
                else:
                    self._breaker.record_success()
                    raise ApiError(resp.status_code, resp.text)
            if attempt < self._max_retries:
                await asyncio.sleep(sleep_for if sleep_for is not None else self._backoff(attempt))

        self._breaker.record_failure()
        fb = self._fallback()
        if fb is not None:
            return fb
        assert last_exc is not None
        raise last_exc
