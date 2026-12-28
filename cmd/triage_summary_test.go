package cmd

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fabianoflorentino/stracectl/internal/aggregator"
	"github.com/fabianoflorentino/stracectl/internal/models"
)

func buildTestAgg() *aggregator.Aggregator {
	agg := aggregator.New()
	events := []models.SyscallEvent{
		{Name: "openat", Error: "ENOENT", Latency: 20 * time.Microsecond},
		{Name: "openat", Error: "ENOENT", Latency: 30 * time.Microsecond},
		{Name: "openat", Error: "EACCES", Latency: 40 * time.Microsecond},
		{Name: "connect", Error: "ECONNREFUSED", Latency: 3 * time.Millisecond},
		{Name: "connect", Error: "ETIMEDOUT", Latency: 120 * time.Millisecond},
		{Name: "read", Latency: 250 * time.Microsecond},
		{Name: "read", Latency: 200 * time.Microsecond},
		{Name: "write", Latency: 100 * time.Microsecond},
		{Name: "fsync", Latency: 12 * time.Millisecond},
	}
	for _, e := range events {
		agg.Add(e)
	}
	agg.SetDone()
	return agg
}

func TestBuildTriageSummaryTopErrors(t *testing.T) {
	sum := buildTriageSummary("PID 1", buildTestAgg())

	if len(sum.TopErrors) == 0 {
		t.Fatal("expected top errors")
	}
	if sum.TopErrors[0].Errno != "ENOENT" || sum.TopErrors[0].Count != 2 {
		t.Fatalf("expected ENOENT x2 first, got %+v", sum.TopErrors[0])
	}
	if sum.Events != 9 || sum.Errors != 5 {
		t.Fatalf("unexpected totals: events=%d errors=%d", sum.Events, sum.Errors)
	}
}

func TestBuildTriageSummaryNetworkFailures(t *testing.T) {
	sum := buildTriageSummary("PID 1", buildTestAgg())

	if len(sum.NetworkFailures) == 0 {
		t.Fatal("expected network failures")
	}
	// connect has 2 errors, both network errnos.
	if sum.NetworkFailures[0].Name != "connect" || sum.NetworkFailures[0].Errors != 2 {
		t.Fatalf("unexpected network failures: %+v", sum.NetworkFailures)
	}
}

func TestBuildTriageSummarySlowest(t *testing.T) {
	sum := buildTriageSummary("PID 1", buildTestAgg())

	if len(sum.SlowestSyscalls) == 0 {
		t.Fatal("expected slowest syscalls")
	}
	if sum.SlowestSyscalls[0].Name != "connect" {
		t.Fatalf("expected connect as slowest (avg 61.5ms), got %q", sum.SlowestSyscalls[0].Name)
	}
}

func TestWriteTriageText(t *testing.T) {
	sum := buildTriageSummary("PID 1", buildTestAgg())
	var buf bytes.Buffer
	if err := writeTriage(&buf, sum, false); err != nil {
		t.Fatalf("writeTriage: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"stracectl triage", "Top errors:", "ENOENT", "Network failures:", "connect"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got:\n%s", want, out)
		}
	}
}

func TestWriteTriageJSON(t *testing.T) {
	sum := buildTriageSummary("PID 1", buildTestAgg())
	var buf bytes.Buffer
	if err := writeTriage(&buf, sum, true); err != nil {
		t.Fatalf("writeTriage: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `"target"`) || !strings.Contains(out, `"top_errors"`) {
		t.Fatalf("expected JSON keys in output, got:\n%s", out)
	}
}
