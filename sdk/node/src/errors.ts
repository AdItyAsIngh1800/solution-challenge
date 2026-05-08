export class BiasFirewallError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "BiasFirewallError";
  }
}

export class TransportError extends BiasFirewallError {
  constructor(message: string) {
    super(message);
    this.name = "TransportError";
  }
}

export class EvaluationTimeout extends BiasFirewallError {
  constructor(message: string) {
    super(message);
    this.name = "EvaluationTimeout";
  }
}

export class CircuitOpenError extends BiasFirewallError {
  constructor(message: string) {
    super(message);
    this.name = "CircuitOpenError";
  }
}

export class ApiError extends BiasFirewallError {
  readonly statusCode: number;

  constructor(statusCode: number, message: string) {
    super(`${statusCode}: ${message}`);
    this.name = "ApiError";
    this.statusCode = statusCode;
  }
}
