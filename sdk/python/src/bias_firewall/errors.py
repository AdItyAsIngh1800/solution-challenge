"""Exception hierarchy for the Bias Firewall SDK."""


class BiasFirewallError(Exception):
    """Base class for all SDK errors."""


class TransportError(BiasFirewallError):
    """Network or protocol error talking to the Intercept API."""


class EvaluationTimeout(BiasFirewallError):
    """The Intercept API did not respond within the configured timeout."""


class CircuitOpenError(BiasFirewallError):
    """The local circuit breaker is open; the request was not attempted."""


class ApiError(BiasFirewallError):
    """The Intercept API returned a non-2xx response."""

    def __init__(self, status_code: int, message: str):
        super().__init__(f"{status_code}: {message}")
        self.status_code = status_code
        self.message = message
