import axios, { AxiosError, AxiosInstance } from "axios";
import { randomUUID } from "node:crypto";

import { CircuitBreaker, CircuitBreakerOptions } from "./circuitBreaker";
import {
  ApiError,
  BiasFirewallError,
  CircuitOpenError,
  EvaluationTimeout,
  TransportError,
} from "./errors";
import {
  EvaluateRequest,
  EvaluateRequestSchema,
  EvaluateResponse,
  EvaluateResponseSchema,
  Verdict,
} from "./models";

const USER_AGENT = "bias-firewall-node/0.1.0";

// 429 is retryable but special: the server tells us how long to wait via
// `Retry-After`. 502/503/504 use our own exponential backoff.
const RETRYABLE_STATUS = new Set([429, 502, 503, 504]);

/**
 * Parse a Retry-After header per RFC 7231 §7.1.3 — either an integer number
 * of seconds, or an HTTP-date. Returns the delay in milliseconds, or `null`
 * if absent or malformed. Clamped to [0, 60_000] so a misbehaving server
 * can't park the SDK for longer than our own circuit-breaker window.
 */
function parseRetryAfter(headerValue: string | undefined): number | null {
  if (!headerValue) return null;
  const raw = headerValue.trim();
  // Integer-seconds form.
  const seconds = Number(raw);
  if (!Number.isNaN(seconds)) {
    return Math.max(0, Math.min(60_000, seconds * 1000));
  }
  // HTTP-date form. Date.parse handles RFC 1123 / RFC 850 / asctime.
  const ts = Date.parse(raw);
  if (Number.isNaN(ts)) return null;
  return Math.max(0, Math.min(60_000, ts - Date.now()));
}

export interface BiasFirewallOptions extends CircuitBreakerOptions {
  apiKey: string;
  baseUrl?: string;
  timeoutMs?: number;
  maxRetries?: number;
  retryBaseDelayMs?: number;
  /** Returned on transport failure / open circuit. Set to `null` to throw instead. */
  fallbackVerdict?: Verdict | null;
}

export interface EvaluateInput {
  pipelineId: string;
  decision: string;
  attributes: Record<string, unknown>;
  modelOutput?: Record<string, unknown>;
  cohortStats?: EvaluateRequest["cohort_stats"];
  context?: Record<string, unknown>;
  idempotencyKey?: string;
}

export class BiasFirewall {
  private readonly http: AxiosInstance;
  private readonly breaker: CircuitBreaker;
  private readonly maxRetries: number;
  private readonly retryBaseDelayMs: number;
  private readonly fallbackVerdict: Verdict | null;

  constructor(opts: BiasFirewallOptions) {
    if (!opts.apiKey) {
      throw new Error("apiKey is required");
    }
    this.maxRetries = opts.maxRetries ?? 2;
    this.retryBaseDelayMs = opts.retryBaseDelayMs ?? 50;
    this.fallbackVerdict = opts.fallbackVerdict === undefined ? "BLOCK" : opts.fallbackVerdict;
    this.breaker = new CircuitBreaker({
      failThreshold: opts.failThreshold,
      resetTimeoutMs: opts.resetTimeoutMs,
    });
    this.http = axios.create({
      baseURL: (opts.baseUrl ?? "https://api.bias-firewall.com").replace(/\/$/, ""),
      timeout: opts.timeoutMs ?? 250,
      headers: {
        Authorization: `Bearer ${opts.apiKey}`,
        "Content-Type": "application/json",
        "User-Agent": USER_AGENT,
      },
    });
  }

  async evaluate(input: EvaluateInput): Promise<EvaluateResponse> {
    if (!this.breaker.allow()) {
      const fb = this.fallback();
      if (fb) return fb;
      throw new CircuitOpenError("bias-firewall circuit breaker is open");
    }

    const body = EvaluateRequestSchema.parse({
      pipeline_id: input.pipelineId,
      decision: input.decision,
      attributes: input.attributes,
      model_output: input.modelOutput,
      cohort_stats: input.cohortStats,
      context: input.context,
    });

    const headers = { "Idempotency-Key": input.idempotencyKey ?? randomUUID() };

    let lastErr: BiasFirewallError | null = null;
    for (let attempt = 0; attempt <= this.maxRetries; attempt++) {
      let serverRetryAfterMs: number | null = null;
      try {
        const resp = await this.http.post("/v1/evaluate", body, { headers });
        this.breaker.recordSuccess();
        return EvaluateResponseSchema.parse(resp.data);
      } catch (err) {
        const mapped = this.mapError(err);
        const retryable =
          mapped instanceof TransportError ||
          mapped instanceof EvaluationTimeout ||
          (mapped instanceof ApiError && RETRYABLE_STATUS.has(mapped.statusCode));

        if (mapped instanceof ApiError && !retryable) {
          // Definitive 4xx — circuit stays closed, surface to caller.
          this.breaker.recordSuccess();
          throw mapped;
        }
        // The server tells us the wait on 429 / Retry-After; honour it.
        if (axios.isAxiosError(err) && err.response) {
          const ra = err.response.headers["retry-after"]
            ?? err.response.headers["Retry-After"];
          serverRetryAfterMs = parseRetryAfter(
            Array.isArray(ra) ? ra[0] : (ra as string | undefined),
          );
        }
        lastErr = mapped;
        if (attempt < this.maxRetries) {
          await sleep(serverRetryAfterMs ?? this.backoff(attempt));
        }
      }
    }

    this.breaker.recordFailure();
    const fb = this.fallback();
    if (fb) return fb;
    throw lastErr ?? new TransportError("unknown error");
  }

  private mapError(err: unknown): BiasFirewallError {
    if (axios.isAxiosError(err)) {
      const ax = err as AxiosError;
      if (ax.code === "ECONNABORTED" || ax.code === "ETIMEDOUT") {
        return new EvaluationTimeout(ax.message);
      }
      if (ax.response) {
        const text =
          typeof ax.response.data === "string"
            ? ax.response.data
            : JSON.stringify(ax.response.data);
        return new ApiError(ax.response.status, text);
      }
      return new TransportError(ax.message);
    }
    return new TransportError(String(err));
  }

  private backoff(attempt: number): number {
    const base = Math.min(1000, this.retryBaseDelayMs * 2 ** attempt);
    return base * (0.5 + Math.random() / 2);
  }

  private fallback(): EvaluateResponse | null {
    if (!this.fallbackVerdict) return null;
    return {
      verdict: this.fallbackVerdict,
      reason: "bias_firewall fallback (transport unavailable)",
      metric_results: [],
    };
  }
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
