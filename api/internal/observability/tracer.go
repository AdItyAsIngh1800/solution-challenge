// Package observability owns process-wide telemetry setup. The MVP exports
// OpenTelemetry traces over OTLP gRPC; the collector address is read from
// OTEL_EXPORTER_OTLP_ENDPOINT (defaulting to localhost:4317). Datadog can
// subscribe to the same OTLP stream via its agent so we don't lock into a
// single vendor.
package observability

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const TracerName = "github.com/AdItyAsIngh1800/solution-challenge/api"

// Setup installs a global tracer provider. The returned shutdown func MUST
// be called on graceful exit so in-flight spans are flushed.
//
// If OTEL_EXPORTER_OTLP_ENDPOINT is unset and OTEL_DISABLED=true is set the
// returned tracer is the no-op default — useful in unit tests so we don't
// need a collector.
func Setup(ctx context.Context, serviceName, env string) (func(context.Context) error, error) {
	if os.Getenv("OTEL_DISABLED") == "true" {
		return func(context.Context) error { return nil }, nil
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion("0.1.0"),
			semconv.DeploymentEnvironment(env),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("otel resource: %w", err)
	}

	exp, err := otlptracegrpc.New(ctx, otlptracegrpc.WithInsecure())
	if err != nil {
		return nil, fmt.Errorf("otel exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		// Default sample-all in MVP. Phase 7 tuning may tighten this once we
		// have a baseline trace volume; the firewall hot path is critical
		// enough that head-based sampling here is the wrong knob.
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown, nil
}

// Tracer returns the package-scoped tracer. Cheap to call; always returns
// the live global so it stays correct after Setup.
func Tracer() trace.Tracer {
	return otel.Tracer(TracerName)
}
