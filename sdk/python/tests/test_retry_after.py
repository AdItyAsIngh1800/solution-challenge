"""Retry-After honouring on 429.

These tests pin the exact wire behaviour the Go API emits (see
api/internal/middleware/ratelimit.go): 429, Retry-After: 1, and a JSON
body {"error":"rate_limit_exceeded"}.

We use respx instead of httpx-mock so the same fixture style works for
both sync and async clients.
"""

from __future__ import annotations

import time
from unittest import mock

import httpx
import pytest
import respx

from bias_firewall import AsyncBiasFirewall, BiasFirewall
from bias_firewall.client import _parse_retry_after


# ---------- header parsing unit tests --------------------------------------

def _make_response(headers):
    return httpx.Response(429, headers=headers)


def test_parse_retry_after_integer_seconds():
    assert _parse_retry_after(_make_response({"Retry-After": "1"})) == 1.0
    assert _parse_retry_after(_make_response({"Retry-After": "0"})) == 0.0
    assert _parse_retry_after(_make_response({"Retry-After": "  5 "})) == 5.0


def test_parse_retry_after_clamped_to_60s():
    # A server saying "wait 10 minutes" gets capped at 60s so a misbehaving
    # peer cannot park the SDK longer than our circuit-breaker window.
    assert _parse_retry_after(_make_response({"Retry-After": "600"})) == 60.0


def test_parse_retry_after_absent_or_garbage():
    assert _parse_retry_after(_make_response({})) is None
    assert _parse_retry_after(_make_response({"Retry-After": "soon"})) is None


def test_parse_retry_after_http_date_form():
    # An HTTP-date in the future returns a positive delta, clamped to 60s.
    future = "Mon, 11 May 2099 12:00:00 GMT"
    parsed = _parse_retry_after(_make_response({"Retry-After": future}))
    assert parsed is not None
    assert parsed == 60.0  # clamped


# ---------- end-to-end retry-loop behaviour --------------------------------

def _server_emits_429_then_200(route):
    route.side_effect = [
        httpx.Response(
            429,
            headers={"Retry-After": "1", "Content-Type": "application/json"},
            json={"error": "rate_limit_exceeded"},
        ),
        httpx.Response(200, json={"verdict": "ALLOW"}),
    ]


@respx.mock
def test_sync_client_honours_retry_after_then_succeeds():
    route = respx.post("https://api.example.test/v1/evaluate")
    _server_emits_429_then_200(route)

    sleeps: list[float] = []
    with mock.patch("bias_firewall.client.time.sleep", side_effect=sleeps.append):
        fw = BiasFirewall(
            api_key="bf_test",
            base_url="https://api.example.test",
            max_retries=2,
            retry_base_delay=0.001,  # ensures exponential fallback is tiny
            fallback_verdict=None,
        )
        result = fw.evaluate(
            pipeline_id="pipe_1",
            decision="reject",
            attributes={"gender": "F"},
        )
        fw.close()

    assert result.verdict.value == "ALLOW"
    assert route.call_count == 2
    # The first retry sleep MUST come from the Retry-After header (1.0s), not
    # the exponential backoff (~0.001s with jitter). This is the contract.
    assert sleeps and sleeps[0] == 1.0


@respx.mock
def test_sync_client_falls_back_to_backoff_when_header_absent():
    route = respx.post("https://api.example.test/v1/evaluate")
    route.side_effect = [
        httpx.Response(503, text="upstream blip"),
        httpx.Response(200, json={"verdict": "ALLOW"}),
    ]
    sleeps: list[float] = []
    with mock.patch("bias_firewall.client.time.sleep", side_effect=sleeps.append):
        fw = BiasFirewall(
            api_key="bf_test",
            base_url="https://api.example.test",
            max_retries=2,
            retry_base_delay=0.002,
            fallback_verdict=None,
        )
        fw.evaluate(pipeline_id="p", decision="x", attributes={"a": 1})
        fw.close()
    # No Retry-After header → exponential backoff path. With base 0.002s and
    # jitter range [0.5, 1.0) the first sleep is in [0.001, 0.002).
    assert sleeps and 0.0 < sleeps[0] < 0.05


@pytest.mark.asyncio
@respx.mock
async def test_async_client_honours_retry_after_then_succeeds():
    route = respx.post("https://api.example.test/v1/evaluate")
    _server_emits_429_then_200(route)

    sleeps: list[float] = []

    async def _fake_sleep(s):
        sleeps.append(s)

    with mock.patch("bias_firewall.client.asyncio.sleep", side_effect=_fake_sleep):
        fw = AsyncBiasFirewall(
            api_key="bf_test",
            base_url="https://api.example.test",
            max_retries=2,
            retry_base_delay=0.001,
            fallback_verdict=None,
        )
        result = await fw.evaluate(
            pipeline_id="pipe_1",
            decision="reject",
            attributes={"gender": "F"},
        )
        await fw.aclose()

    assert result.verdict.value == "ALLOW"
    assert route.call_count == 2
    assert sleeps and sleeps[0] == 1.0
