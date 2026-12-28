// Package otelx exports syscall events to an OpenTelemetry collector using
// the OTLP/HTTP protocol. Each syscall event becomes a span (duration = kernel
// latency) and updates three metrics: call count, error count and latency
// histogram, all labelled by syscall name.
package otelx

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/fabianoflorentino/stracectl/internal/models"
)

// DefaultServiceName is used when Config.ServiceName is empty.
const DefaultServiceName = "stracectl"

// Config configures the OTLP exporter.
type Config struct {
	// Endpoint is the OTLP/HTTP endpoint (host:port), e.g. "localhost:4318".
	Endpoint string
	// Insecure uses plain HTTP instead of TLS (typical for local collectors).
	Insecure bool
	// ServiceName is the resource service.name attribute.
	ServiceName string
	// Sampling is the fraction (0..1) of syscall events emitted as spans.
	// Metrics are always recorded. Values <= 0 default to 1.
	Sampling float64
}

// Exporter emits syscall events as spans and metrics.
type Exporter struct {
	tracer    trace.Tracer
	calls     metric.Int64Counter
	errors    metric.Int64Counter
	latency   metric.Int64Histogram
	traceProv *sdktrace.TracerProvider
	meterProv *sdkmetric.MeterProvider
}

// New builds an Exporter backed by OTLP/HTTP trace and metric exporters.
// It does not connect to the collector until the first export; failures are
// surfaced on Shutdown or reported by the SDK's error handler.
func New(ctx context.Context, cfg Config) (*Exporter, error) {
	if cfg.Endpoint == "" {
		return nil, fmt.Errorf("otel endpoint must not be empty")
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = DefaultServiceName
	}
	if cfg.Sampling <= 0 {
		cfg.Sampling = 1
	}
	if cfg.Sampling > 1 {
		cfg.Sampling = 1
	}

	traceOpts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(cfg.Endpoint)}
	if cfg.Insecure {
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
	}
	traceExp, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, fmt.Errorf("creating OTLP trace exporter: %w", err)
	}
	traceProv := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.Sampling))),
		sdktrace.WithResource(resourceFor(cfg.ServiceName)),
	)

	metricOpts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(cfg.Endpoint)}
	if cfg.Insecure {
		metricOpts = append(metricOpts, otlpmetrichttp.WithInsecure())
	}
	metricExp, err := otlpmetrichttp.New(ctx, metricOpts...)
	if err != nil {
		_ = traceProv.Shutdown(ctx)
		return nil, fmt.Errorf("creating OTLP metric exporter: %w", err)
	}
	meterProv := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp)),
		sdkmetric.WithResource(resourceFor(cfg.ServiceName)),
	)

	meter := meterProv.Meter("stracectl")

	ex := &Exporter{
		tracer:    traceProv.Tracer("stracectl"),
		traceProv: traceProv,
		meterProv: meterProv,
	}

	if ex.calls, err = meter.Int64Counter("stracectl.syscall.calls",
		metric.WithDescription("Total number of syscall invocations.")); err != nil {
		return nil, fmt.Errorf("creating calls counter: %w", err)
	}
	if ex.errors, err = meter.Int64Counter("stracectl.syscall.errors",
		metric.WithDescription("Total number of failed syscall invocations.")); err != nil {
		return nil, fmt.Errorf("creating errors counter: %w", err)
	}
	if ex.latency, err = meter.Int64Histogram("stracectl.syscall.duration",
		metric.WithDescription("Time spent in the kernel per syscall."),
		metric.WithUnit("ns")); err != nil {
		return nil, fmt.Errorf("creating latency histogram: %w", err)
	}

	return ex, nil
}

// Emit records one syscall event as a span and updates the metrics.
// The event is expected to already have privacy redaction applied.
func (e *Exporter) Emit(ctx context.Context, ev models.SyscallEvent) {
	start := ev.Time
	if start.IsZero() {
		start = time.Now().Add(-ev.Latency)
	}
	end := start.Add(ev.Latency)

	name := ev.Name
	attrs := []attribute.KeyValue{
		attribute.String("syscall.name", name),
		attribute.Int("process.pid", ev.PID),
	}
	if ev.Args != "" {
		attrs = append(attrs, attribute.String("syscall.args", ev.Args))
	}
	if ev.RetVal != "" {
		attrs = append(attrs, attribute.String("syscall.retval", ev.RetVal))
	}
	if ev.Error != "" {
		attrs = append(attrs, attribute.String("syscall.error", ev.Error))
	}

	_, span := e.tracer.Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithTimestamp(start),
		trace.WithAttributes(attrs...),
	)
	if ev.Error != "" {
		span.SetStatus(codes.Error, ev.Error)
	}
	span.End(trace.WithTimestamp(end))

	label := metric.WithAttributes(attribute.String("syscall.name", name))
	e.calls.Add(ctx, 1, label)
	if ev.Error != "" {
		e.errors.Add(ctx, 1, label)
	}
	e.latency.Record(ctx, int64(ev.Latency), label)
}

// Shutdown flushes pending spans/metrics and stops background exporters.
func (e *Exporter) Shutdown(ctx context.Context) error {
	var firstErr error
	if err := e.traceProv.Shutdown(ctx); err != nil {
		firstErr = err
	}
	if err := e.meterProv.Shutdown(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// resourceFor builds the resource describing the exporter process.
func resourceFor(serviceName string) *resource.Resource {
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(
		attribute.String("service.name", serviceName),
	))
	if err != nil {
		return resource.Default()
	}
	return res
}
