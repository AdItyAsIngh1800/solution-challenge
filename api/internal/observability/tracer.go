// Package observability owns process-wide telemetry setup. The MVP exports
// OpenTelemetry traces over OTLP gRPC; the collector address is read from
// OTEL_EXPORTER_OTLP_ENDPOINT (defaulting to localhost:4317). Datadog can
// subscribe to the same OTLP stream via its agent so we don't lock into a
// single vendor.
package observability

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const TracerName = "github.com/AdItyAsIngh1800/solution-challenge/api"

// Setup installs the global tracer + meter providers. The returned shutdown
// func MUST be called on graceful exit so in-flight spans and metric reads
// are flushed.
//
// When OTEL_DISABLED=true is set, the providers are left at the SDK's
// no-op default — useful in unit tests so we don't need a collector
// running. Callers can still use otel.Tracer(...) and otel.Meter(...) and
// the operations are harmless.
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

	traceExp, err := otlptracegrpc.New(ctx, otlptracegrpc.WithInsecure())
	if err != nil {
		return nil, fmt.Errorf("otel trace exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp),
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

	metricExp, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithInsecure())
	if err != nil {
		return nil, fmt.Errorf("otel metric exporter: %w", err)
	}
	// 30s export window matches the Prometheus/Datadog default scrape
	// cadence; counters incremented in-between are coalesced server-side.
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp,
			sdkmetric.WithInterval(30*time.Second),
		)),
	)
	otel.SetMeterProvider(mp)

	return func(shutdownCtx context.Context) error {
		// Flush both providers; surface either error.
		return errors.Join(tp.Shutdown(shutdownCtx), mp.Shutdown(shutdownCtx))
	}, nil
}

// Tracer returns the package-scoped tracer. Cheap to call; always returns
// the live global so it stays correct after Setup.
func Tracer() trace.Tracer {
	return otel.Tracer(TracerName)
}
