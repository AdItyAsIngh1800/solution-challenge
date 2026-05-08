// Tiny in-process circuit breaker. State machine:
//   CLOSED ──fail_threshold consecutive failures──> OPEN
//   OPEN   ──reset_timeout elapsed────────────────> HALF_OPEN
//   HALF_OPEN ──success─> CLOSED;  ──failure─> OPEN

export type CircuitState = "closed" | "open" | "half_open";

export interface CircuitBreakerOptions {
  failThreshold?: number;
  resetTimeoutMs?: number;
}

export class CircuitBreaker {
  private state: CircuitState = "closed";
  private failures = 0;
  private openedAt = 0;
  private readonly failThreshold: number;
  private readonly resetTimeoutMs: number;

  constructor(opts: CircuitBreakerOptions = {}) {
    this.failThreshold = opts.failThreshold ?? 5;
    this.resetTimeoutMs = opts.resetTimeoutMs ?? 30_000;
  }

  allow(): boolean {
    this.maybeHalfOpen();
    return this.state !== "open";
  }

  recordSuccess(): void {
    this.failures = 0;
    this.state = "closed";
  }

  recordFailure(): void {
    this.failures += 1;
    if (this.state === "half_open" || this.failures >= this.failThreshold) {
      this.state = "open";
      this.openedAt = Date.now();
    }
  }

  currentState(): CircuitState {
    this.maybeHalfOpen();
    return this.state;
  }

  private maybeHalfOpen(): void {
    if (this.state === "open" && Date.now() - this.openedAt >= this.resetTimeoutMs) {
      this.state = "half_open";
    }
  }
}
