package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/fabianoflorentino/stracectl/internal/models"
	"github.com/fabianoflorentino/stracectl/internal/otelx"
	p "github.com/fabianoflorentino/stracectl/internal/privacy"
	pfilters "github.com/fabianoflorentino/stracectl/internal/privacy/filters"
	predact "github.com/fabianoflorentino/stracectl/internal/privacy/redactor"
)

var (
	otelEndpoint    string
	otelInsecure    bool
	otelServiceName string
	otelSampling    float64
)

// otelSink applies the privacy filter/redaction pipeline and exports each
// event to an OpenTelemetry collector.
type otelSink struct {
	exp      *otelx.Exporter
	filter   *pfilters.FilterSet
	redactor *predact.Redactor
}

func newOtelSink(ctx context.Context) (*otelSink, error) {
	exp, err := otelx.New(ctx, otelx.Config{
		Endpoint:    otelEndpoint,
		Insecure:    otelInsecure,
		ServiceName: otelServiceName,
		Sampling:    otelSampling,
	})
	if err != nil {
		return nil, err
	}

	redactor, err := newPrivacyRedactor()
	if err != nil {
		_ = exp.Shutdown(ctx)
		return nil, fmt.Errorf("initializing otel redactor: %w", err)
	}

	return &otelSink{
		exp:      exp,
		filter:   pfilters.New(privacySyscalls, privacyExclude, nil, nil),
		redactor: redactor,
	}, nil
}

// Write applies the privacy filter/redaction pipeline and exports one event.
func (s *otelSink) Write(event models.SyscallEvent) error {
	te := p.NewTraceEventFromModel(event)
	te.Args = []p.Arg{{Name: "raw", Value: []byte(event.Args)}}

	if s.filter != nil && !s.filter.Allow(&te) {
		return nil
	}

	if s.redactor != nil {
		if err := s.redactor.Redact(&te); err != nil {
			return err
		}
	}

	if len(te.Args) == 0 {
		event.Args = ""
	} else {
		event.Args = string(te.Args[0].Value)
	}

	s.exp.Emit(context.Background(), event)
	return nil
}

// Shutdown flushes and stops the underlying exporter.
func (s *otelSink) Shutdown(ctx context.Context) error {
	return s.exp.Shutdown(ctx)
}

// openOtelSink returns nil when --otel-endpoint is not set.
func openOtelSink(ctx context.Context) (*otelSink, error) {
	if otelEndpoint == "" {
		return nil, nil
	}
	return newOtelSink(ctx)
}

// closeOtelSink shuts the sink down and reports failures without interrupting
// the trace shutdown path.
func closeOtelSink(s *otelSink) {
	if s == nil {
		return
	}
	if err := s.Shutdown(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "warning: shutting down otel exporter: %v\n", err)
	}
}

// writeOtelEvent writes one event and disables the sink after a write error to
// avoid flooding stderr for the rest of the trace.
func writeOtelEvent(s *otelSink, event models.SyscallEvent) *otelSink {
	if s == nil {
		return nil
	}
	if err := s.Write(event); err != nil {
		fmt.Fprintf(os.Stderr, "warning: otel export failed: %v\n", err)
		return nil
	}
	return s
}

func init() {
	rootCmd.PersistentFlags().StringVar(&otelEndpoint, "otel-endpoint", "", "export syscall events and metrics to an OTLP/HTTP collector (host:port)")
	rootCmd.PersistentFlags().BoolVar(&otelInsecure, "otel-insecure", false, "use plain HTTP for the OTLP collector instead of TLS")
	rootCmd.PersistentFlags().StringVar(&otelServiceName, "otel-service-name", otelx.DefaultServiceName, "service.name resource attribute for exported telemetry")
	rootCmd.PersistentFlags().Float64Var(&otelSampling, "otel-sampling", 1.0, "fraction (0..1) of syscall events to export as spans; metrics are always recorded")
}
