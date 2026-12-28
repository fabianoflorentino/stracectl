package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/fabianoflorentino/stracectl/internal/aggregator"
	"github.com/fabianoflorentino/stracectl/internal/discover"
	"github.com/fabianoflorentino/stracectl/internal/models"
	"github.com/fabianoflorentino/stracectl/internal/procinfo"
)

var (
	triageDuration  time.Duration
	triagePid       int
	triageContainer string
	triageReport    string
	triageJSON      bool
	triageBackend   string
	triagePerPID    bool
	triageTopFiles  int
)

var triageCmd = &cobra.Command{
	Use:   "triage [--pid <pid> | --container <name> | <command> [args...]]",
	Short: "Run a bounded capture and print a prioritized summary",
	Long: `Run a bounded capture (default 30s) of a process and print a
prioritized troubleshooting summary: top errors, slowest syscalls, network
failures and top files, with next-step suggestions.

Provide either --pid to attach to a running process, --container to discover a
container PID, or a command to trace from start.

Examples:
  sudo stracectl triage 1234
  sudo stracectl triage --pid 1234 --duration 10s
  sudo stracectl triage --container myapp
  sudo stracectl triage -- curl https://example.com
  sudo stracectl triage --report triage.html -- curl https://example.com`,
	Args: cobra.ArbitraryArgs,
	RunE: func(c *cobra.Command, args []string) error {
		target, pid, program, progArgs, err := resolveTriageTarget(args)
		if err != nil {
			return err
		}

		ctx, cancel := triageContext()
		defer cancel()

		agg := aggregator.New()
		if triagePerPID {
			agg.SetPerPID(true)
		}

		tr, err := selectTracer(triageBackend)
		if err != nil {
			return err
		}
		applyEBPFOptions(tr, false, false)

		var events <-chan models.SyscallEvent
		if pid > 0 {
			agg.SetProcInfo(procinfo.Read(pid))
			events, err = tr.Attach(ctx, pid)
		} else {
			events, err = tr.Run(ctx, program, progArgs)
		}
		if err != nil {
			return err
		}

		for event := range events {
			agg.Add(event)
		}
		agg.SetDone()

		sum := buildTriageSummary(target, agg)
		if err := writeTriage(os.Stdout, sum, triageJSON); err != nil {
			return err
		}

		if triageReport != "" {
			return writeHTMLReport(triageReport, agg, target, triageTopFiles)
		}
		return nil
	},
}

// resolveTriageTarget determines whether to attach (pid/container) or run a
// command, returning a human-readable target plus the resolved pid and command.
func resolveTriageTarget(args []string) (target string, pid int, program string, progArgs []string, err error) {
	switch {
	case triageContainer != "":
		pid, err = discover.LowestPIDInContainer(triageContainer)
		if err != nil {
			return "", 0, "", nil, err
		}
		return fmt.Sprintf("container %s (PID %d)", triageContainer, pid), pid, "", nil, nil
	case triagePid > 0:
		return fmt.Sprintf("PID %d", triagePid), triagePid, "", nil, nil
	case len(args) > 0:
		return strings.Join(args, " "), 0, args[0], args[1:], nil
	default:
		return "", 0, "", nil, fmt.Errorf("provide --pid, --container, or a command to trace")
	}
}

// triageContext returns a context bounded by --duration that also honours
// SIGINT/SIGTERM so Ctrl+C stops the capture early.
func triageContext() (context.Context, context.CancelFunc) {
	base, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	ctx, cancel := context.WithTimeout(base, triageDuration)
	return ctx, func() {
		cancel()
		stop()
	}
}

func init() {
	triageCmd.Flags().DurationVar(&triageDuration, "duration", 30*time.Second, "how long to capture (e.g. 30s, 1m)")
	triageCmd.Flags().IntVar(&triagePid, "pid", 0, "attach to a running process by PID")
	triageCmd.Flags().StringVar(&triageContainer, "container", "", "auto-discover and attach to a container by name")
	triageCmd.Flags().StringVar(&triageReport, "report", "", "write a self-contained HTML report to this file after triage")
	triageCmd.Flags().BoolVar(&triageJSON, "json", false, "print the summary as JSON instead of text")
	triageCmd.Flags().StringVar(&triageBackend, "backend", "auto", "tracing backend to use: auto, ebpf, or strace")
	triageCmd.Flags().BoolVar(&triagePerPID, "per-pid", false, "group syscall statistics by PID instead of aggregating across all processes")
	triageCmd.Flags().IntVar(&triageTopFiles, "report-top-files", 50, "number of top files to include in HTML report")
	rootCmd.AddCommand(triageCmd)
}
