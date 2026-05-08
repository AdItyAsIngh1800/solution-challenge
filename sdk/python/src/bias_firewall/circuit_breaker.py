"""Tiny in-process circuit breaker.

State machine:
    CLOSED ──fail_threshold consecutive failures──> OPEN
    OPEN   ──reset_timeout elapsed────────────────> HALF_OPEN
    HALF_OPEN ──success─> CLOSED;   ──failure─> OPEN

The breaker is intentionally simple: one shared state per client, monotonic
clock for timing, no sliding-window stats. Phase 7 may swap this out for a
richer implementation.
"""

from __future__ import annotations

import threading
import time
from enum import Enum


class State(str, Enum):
    CLOSED = "closed"
    OPEN = "open"
    HALF_OPEN = "half_open"


class CircuitBreaker:
    def __init__(self, fail_threshold: int = 5, reset_timeout: float = 30.0):
        self._fail_threshold = fail_threshold
        self._reset_timeout = reset_timeout
        self._state = State.CLOSED
        self._failures = 0
        self._opened_at = 0.0
        self._lock = threading.Lock()

    @property
    def state(self) -> State:
        with self._lock:
            self._maybe_half_open()
            return self._state

    def allow(self) -> bool:
        with self._lock:
            self._maybe_half_open()
            return self._state != State.OPEN

    def record_success(self) -> None:
        with self._lock:
            self._failures = 0
            self._state = State.CLOSED

    def record_failure(self) -> None:
        with self._lock:
            self._failures += 1
            if self._state == State.HALF_OPEN or self._failures >= self._fail_threshold:
                self._state = State.OPEN
                self._opened_at = time.monotonic()

    def _maybe_half_open(self) -> None:
        if self._state == State.OPEN and (time.monotonic() - self._opened_at) >= self._reset_timeout:
            self._state = State.HALF_OPEN
