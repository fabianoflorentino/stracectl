package otelx

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/fabianoflorentino/stracectl/internal/models"
)

func TestNewRejectsEmptyEndpoint(t *testing.T) {
	if _, err := New(context.Background(), Config{Endpoint: ""}); err == nil {
		t.Fatal("expected error for empty endpoint")
	}
}

func TestNewAndShutdown(t *testing.T) {
	// Suppress SDK error logging from background export attempts against a
	// collector that is not running.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {}))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	exp, err := New(ctx, Config{
		Endpoint:    "localhost:4318",
		Insecure:    true,
		ServiceName: "stracectl-test",
		Sampling:    0, // clamps to 1.0
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	exp.Emit(ctx, models.SyscallEvent{
		PID:     42,
		Name:    "read",
		Args:    "0x0",
		RetVal:  "128",
		Error:   "EAGAIN",
		Latency: time.Millisecond,
		Time:    time.Now(),
	})
	exp.Emit(ctx, models.SyscallEvent{
		PID:     42,
		Name:    "openat",
		Latency: 50 * time.Microsecond,
		Time:    time.Now(),
	})

	// Shutdown must not block indefinitely even with no collector present.
	if err := exp.Shutdown(ctx); err != nil {
		t.Logf("Shutdown returned error (expected without a collector): %v", err)
	}
}
