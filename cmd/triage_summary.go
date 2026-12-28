package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/fabianoflorentino/stracectl/internal/aggregator"
)

// triageNetSyscalls are syscalls whose errors are treated as network failures.
var triageNetSyscalls = map[string]bool{
	"connect": true, "sendto": true, "recvfrom": true, "accept4": true,
	"socket": true, "bind": true, "listen": true,
	"sendmsg": true, "recvmsg": true, "sendmmsg": true, "recvmmsg": true,
}

// triageNetErrnos are errno values that indicate a network problem.
var triageNetErrnos = map[string]bool{
	"ECONNREFUSED": true, "ETIMEDOUT": true, "ECONNRESET": true,
	"EPIPE": true, "ENETUNREACH": true, "EHOSTUNREACH": true,
	"EADDRINUSE": true, "EADDRNOTAVAIL": true, "ECONNABORTED": true,
	"ENOTCONN": true, "EISCONN": true, "ENETDOWN": true,
}

// triageSummary is the machine-readable result of a triage run.
type triageSummary struct {
	Target          string                `json:"target"`
	Duration        string                `json:"duration"`
	Events          int64                 `json:"events"`
	Errors          int64                 `json:"errors"`
	ErrorRate       float64               `json:"error_rate"`
	UniqueSyscalls  int                   `json:"unique_syscalls"`
	TopErrors       []triageErrno         `json:"top_errors"`
	SlowestSyscalls []triageSyscall       `json:"slowest_syscalls"`
	NetworkFailures []triageSyscall       `json:"network_failures"`
	TopFiles        []aggregator.FileStat `json:"top_files"`
}

type triageErrno struct {
	Errno string `json:"errno"`
	Count int64  `json:"count"`
}

type triageSyscall struct {
	Name   string        `json:"name"`
	Count  int64         `json:"count"`
	Errors int64         `json:"errors"`
	Avg    time.Duration `json:"avg"`
	Max    time.Duration `json:"max"`
}

const (
	triageTopErrnos    = 5
	triageTopSlow      = 5
	triageTopNetwork   = 5
	triageSummaryFiles = 10
)

// buildTriageSummary derives a prioritized summary from an aggregated trace.
// It is pure and deterministic, which keeps it straightforward to unit test.
func buildTriageSummary(target string, agg *aggregator.Aggregator) triageSummary {
	stats := agg.Sorted(aggregator.SortByCount)
	total := agg.Total()

	sum := triageSummary{
		Target:         target,
		Duration:       time.Since(agg.StartTime()).Round(time.Second).String(),
		Events:         total,
		Errors:         agg.Errors(),
		UniqueSyscalls: agg.UniqueCount(),
	}
	if total > 0 {
		sum.ErrorRate = float64(sum.Errors) / float64(total) * 100
	}

	// Aggregate errno counts across all syscalls.
	errnoTotals := map[string]int64{}
	for _, s := range stats {
		for errno, n := range s.ErrorBreakdown {
			errnoTotals[errno] += n
		}
	}
	sum.TopErrors = topErrnos(errnoTotals, triageTopErrnos)

	// Slowest syscalls by average latency (descending), ignoring zero-latency rows.
	byAvg := agg.Sorted(aggregator.SortByAvg)
	for _, s := range byAvg {
		if s.AvgTime() == 0 {
			continue
		}
		sum.SlowestSyscalls = append(sum.SlowestSyscalls, triageSyscall{
			Name: s.Name, Count: s.Count, Errors: s.Errors,
			Avg: s.AvgTime(), Max: s.MaxTime,
		})
		if len(sum.SlowestSyscalls) >= triageTopSlow {
			break
		}
	}

	// Network failures: network syscalls that produced network errnos.
	for _, s := range stats {
		if s.Errors == 0 || !triageNetSyscalls[s.Name] {
			continue
		}
		hasNetErr := false
		for errno := range s.ErrorBreakdown {
			if triageNetErrnos[errno] {
				hasNetErr = true
				break
			}
		}
		if !hasNetErr {
			continue
		}
		sum.NetworkFailures = append(sum.NetworkFailures, triageSyscall{
			Name: s.Name, Count: s.Count, Errors: s.Errors,
			Avg: s.AvgTime(), Max: s.MaxTime,
		})
	}
	sort.SliceStable(sum.NetworkFailures, func(i, j int) bool {
		return sum.NetworkFailures[i].Errors > sum.NetworkFailures[j].Errors
	})
	if len(sum.NetworkFailures) > triageTopNetwork {
		sum.NetworkFailures = sum.NetworkFailures[:triageTopNetwork]
	}

	sum.TopFiles = agg.TopFiles(triageSummaryFiles)

	return sum
}

func topErrnos(totals map[string]int64, n int) []triageErrno {
	out := make([]triageErrno, 0, len(totals))
	for errno, cnt := range totals {
		out = append(out, triageErrno{Errno: errno, Count: cnt})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Errno < out[j].Errno
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// writeTriage writes the summary as text or JSON to w.
func writeTriage(w io.Writer, sum triageSummary, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(sum)
	}

	var buf strings.Builder

	fmt.Fprintf(&buf, "stracectl triage — %s (%s)\n\n", sum.Target, sum.Duration)
	fmt.Fprintf(&buf, "Events: %d | Errors: %d (%.1f%%) | Unique syscalls: %d\n",
		sum.Events, sum.Errors, sum.ErrorRate, sum.UniqueSyscalls)

	if len(sum.TopErrors) > 0 {
		fmt.Fprintf(&buf, "\nTop errors:\n")
		for _, e := range sum.TopErrors {
			fmt.Fprintf(&buf, "  %-14s %d\n", e.Errno, e.Count)
		}
	}

	if len(sum.SlowestSyscalls) > 0 {
		fmt.Fprintf(&buf, "\nSlowest syscalls (avg):\n")
		for _, s := range sum.SlowestSyscalls {
			fmt.Fprintf(&buf, "  %-14s %s avg, %s max  (%d calls, %d errors)\n",
				s.Name, s.Avg, s.Max, s.Count, s.Errors)
		}
	}

	if len(sum.NetworkFailures) > 0 {
		fmt.Fprintf(&buf, "\nNetwork failures:\n")
		for _, s := range sum.NetworkFailures {
			fmt.Fprintf(&buf, "  %-14s %d errors  (%d calls)\n", s.Name, s.Errors, s.Count)
		}
	}

	if len(sum.TopFiles) > 0 {
		fmt.Fprintf(&buf, "\nTop files:\n")
		for _, f := range sum.TopFiles {
			fmt.Fprintf(&buf, "  %-40s %d\n", f.Path, f.Count)
		}
	}

	fmt.Fprintf(&buf, "\nTip: run 'stracectl explain errno <code>' or 'stracectl explain syscall <name>' for details.\n")
	_, err := io.WriteString(w, buf.String())
	return err
}
