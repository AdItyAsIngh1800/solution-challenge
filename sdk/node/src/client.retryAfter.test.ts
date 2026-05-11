// Retry-After honouring on 429.
//
// Pins the exact wire behaviour the Go API emits (see
// api/internal/middleware/ratelimit.go): 429, Retry-After: 1, JSON body
// {"error":"rate_limit_exceeded"}.
//
// We stub axios directly rather than using a network mock so the sleep
// observations are deterministic across CI environments.

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import axios, { AxiosError } from "axios";

import { BiasFirewall } from "./client";

// Patch the real timers so the SDK's await sleep(...) resolves immediately
// while still letting us *observe* the duration each call was given.
function captureSleepCalls() {
  const calls: number[] = [];
  vi.spyOn(globalThis, "setTimeout").mockImplementation(((cb: () => void, ms?: number) => {
    if (typeof ms === "number") calls.push(ms);
    cb();
    return 0 as unknown as NodeJS.Timeout;
  }) as typeof setTimeout);
  return calls;
}

function fake429(retryAfter: string | undefined): AxiosError {
  const err = new AxiosError("Request failed with status 429");
  err.response = {
    status: 429,
    statusText: "Too Many Requests",
    data: { error: "rate_limit_exceeded" },
    headers: retryAfter ? { "retry-after": retryAfter } : {},
    config: {} as never,
  };
  // axios.isAxiosError returns true only when this flag is set.
  (err as unknown as { isAxiosError: boolean }).isAxiosError = true;
  return err;
}

describe("BiasFirewall — Retry-After", () => {
  let postSpy: ReturnType<typeof vi.fn>;
  let sleepCalls: number[];

  beforeEach(() => {
    // Replace axios.create's returned client with a stub whose .post is a vi.fn.
    postSpy = vi.fn();
    vi.spyOn(axios, "create").mockReturnValue({
      post: postSpy,
      defaults: {},
      interceptors: { request: { use: vi.fn() }, response: { use: vi.fn() } },
    } as never);
    sleepCalls = captureSleepCalls();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("honours integer Retry-After then succeeds", async () => {
    postSpy.mockRejectedValueOnce(fake429("1"));
    postSpy.mockResolvedValueOnce({ data: { verdict: "ALLOW", metric_results: [] } });

    const fw = new BiasFirewall({
      apiKey: "bf_test",
      maxRetries: 2,
      retryBaseDelayMs: 5, // exponential fallback would be tiny; differentiates from 1000ms
      fallbackVerdict: null,
    });

    const result = await fw.evaluate({
      pipelineId: "p",
      decision: "x",
      attributes: { a: 1 },
    });

    expect(result.verdict).toBe("ALLOW");
    expect(postSpy).toHaveBeenCalledTimes(2);
    // The first sleep MUST come from the Retry-After header (1000ms),
    // not from exponential backoff (~5ms with jitter).
    expect(sleepCalls[0]).toBe(1000);
  });

  it("clamps absurd Retry-After to 60s", async () => {
    postSpy.mockRejectedValueOnce(fake429("600")); // 10 minutes
    postSpy.mockResolvedValueOnce({ data: { verdict: "ALLOW", metric_results: [] } });

    const fw = new BiasFirewall({
      apiKey: "bf_test",
      maxRetries: 2,
      retryBaseDelayMs: 5,
      fallbackVerdict: null,
    });
    await fw.evaluate({ pipelineId: "p", decision: "x", attributes: { a: 1 } });
    expect(sleepCalls[0]).toBe(60_000);
  });

  it("falls back to exponential backoff when header absent (503)", async () => {
    const err = fake429(undefined);
    err.response!.status = 503;
    postSpy.mockRejectedValueOnce(err);
    postSpy.mockResolvedValueOnce({ data: { verdict: "ALLOW", metric_results: [] } });

    const fw = new BiasFirewall({
      apiKey: "bf_test",
      maxRetries: 2,
      retryBaseDelayMs: 4,
      fallbackVerdict: null,
    });
    await fw.evaluate({ pipelineId: "p", decision: "x", attributes: { a: 1 } });

    // No Retry-After → exponential backoff path. With base 4ms and full
    // jitter [0.5, 1.0) the first sleep is in [2, 4)ms.
    expect(sleepCalls[0]).toBeGreaterThanOrEqual(2);
    expect(sleepCalls[0]).toBeLessThan(4);
  });

  it("ignores malformed Retry-After and falls back to backoff", async () => {
    postSpy.mockRejectedValueOnce(fake429("soon")); // garbage
    postSpy.mockResolvedValueOnce({ data: { verdict: "ALLOW", metric_results: [] } });

    const fw = new BiasFirewall({
      apiKey: "bf_test",
      maxRetries: 2,
      retryBaseDelayMs: 6,
      fallbackVerdict: null,
    });
    await fw.evaluate({ pipelineId: "p", decision: "x", attributes: { a: 1 } });

    // Garbage header → fallback backoff in [3, 6)ms.
    expect(sleepCalls[0]).toBeGreaterThanOrEqual(3);
    expect(sleepCalls[0]).toBeLessThan(6);
  });
});
