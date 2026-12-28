package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/fabianoflorentino/stracectl/internal/reference"

	p "github.com/fabianoflorentino/stracectl/internal/privacy"
	predact "github.com/fabianoflorentino/stracectl/internal/privacy/redactor"
)

var explainCmd = &cobra.Command{
	Use:   "explain",
	Short: "Explain privacy settings, a syscall, or an errno value",
	Long: `Explain what will be captured by the current privacy settings (no
arguments), or describe a syscall or errno value in plain language.

Examples:
  stracectl explain                     # current privacy settings
  stracectl explain syscall openat      # what openat does and why it fails
  stracectl explain errno ENOENT        # what ENOENT means`,
	Run: func(cmd *cobra.Command, args []string) {
		printPrivacyExplain()
	},
}

var explainSyscallCmd = &cobra.Command{
	Use:   "syscall <name>",
	Short: "Explain a syscall (description, causes, impact and remediation)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		printSyscallExplain(args[0])
	},
}

var explainErrnoCmd = &cobra.Command{
	Use:   "errno <code>",
	Short: "Explain an errno value (description, causes and remediation)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		printErrnoExplain(args[0])
	},
}

func printSyscallExplain(name string) {
	s, ok := reference.LookupSyscall(name)
	if !ok {
		fmt.Printf("Unknown syscall %q.\n", name)
		fmt.Printf("Tip: try 'man 2 %s' or check the kernel syscall table.\n", name)
		return
	}

	fmt.Printf("%s — %s\n\n", bold+s.Name+reset, s.Description)
	if s.Signature != "" {
		fmt.Printf("Signature: %s\n", s.Signature)
	}
	fmt.Printf("Common causes of failure:\n")
	for _, c := range s.Causes {
		fmt.Printf("  • %s\n", c)
	}
	if s.Impact != "" {
		fmt.Printf("\nImpact: %s\n", s.Impact)
	}
	if s.Remediation != "" {
		fmt.Printf("Remediation: %s\n", s.Remediation)
	}
}

func printErrnoExplain(code string) {
	e, ok := reference.LookupErrno(code)
	if !ok {
		fmt.Printf("Unknown errno %q.\n", code)
		fmt.Printf("Tip: try 'man 3 errno' for the full list.\n")
		return
	}

	fmt.Printf("%s — %s\n\n", bold+e.Code+reset, e.Description)
	fmt.Printf("Common causes:\n")
	for _, c := range e.Causes {
		fmt.Printf("  • %s\n", c)
	}
	if e.Remediation != "" {
		fmt.Printf("\nRemediation: %s\n", e.Remediation)
	}
}

func printPrivacyExplain() {
	fmt.Printf("Privacy settings:\n")
	fmt.Printf("  privacy-log: %s\n", privacyLogPath)
	fmt.Printf("  privacy-level: %s\n", privacyPrivacyLevel)
	fmt.Printf("  no-args: %v\n", privacyNoArgs)
	fmt.Printf("  max-arg-size: %d\n", privacyMaxArgSize)
	fmt.Printf("  syscalls: %s\n", privacySyscalls)
	fmt.Printf("  exclude: %s\n", privacyExclude)
	fmt.Printf("  privacy-ttl: %s\n", privacyTTL)
	fmt.Printf("  redact-patterns: %s\n", privacyRedactPatterns)

	patterns := []string{}
	if privacyRedactPatterns != "" {
		for _, s := range strings.Split(privacyRedactPatterns, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				patterns = append(patterns, s)
			}
		}
	}
	fmt.Printf("\nCompiled redact patterns:\n")
	if len(patterns) == 0 {
		fmt.Printf("  (default patterns apply)\n")
	} else {
		for _, ptn := range patterns {
			fmt.Printf("  %s\n", ptn)
		}
	}

	rcfg := predact.Config{NoArgs: privacyNoArgs, MaxArgSize: privacyMaxArgSize, Patterns: patterns}
	r, err := predact.New(rcfg)
	fmt.Printf("\nExample event (redacted):\n")
	if err != nil {
		fmt.Printf("  (failed to initialize redactor: %v)\n", err)
		fmt.Printf("  {\"ts\": ..., \"pid\": 123, \"syscall\": \"open\", \"args\": [{\"name\": \"path\", \"value\": \"/path/****\"}]}\n")
		return
	}
	ev := &p.TraceEvent{
		Ts:      time.Now().UTC(),
		PID:     123,
		Syscall: "open",
		Args:    []p.Arg{{Name: "path", Value: []byte("/home/user/.ssh/id_rsa token=sekret@example.com email=foo@example.com")}},
	}
	_ = r.Redact(ev)
	if len(ev.Args) > 0 {
		fmt.Printf("  {\"ts\": ..., \"pid\": %d, \"syscall\": \"%s\", \"args\": [{\"name\": \"%s\", \"value\": %q}]}\n", ev.PID, ev.Syscall, ev.Args[0].Name, string(ev.Args[0].Value))
	} else {
		fmt.Printf("  (args suppressed by current settings)\n")
	}
}

func init() {
	explainCmd.AddCommand(explainSyscallCmd, explainErrnoCmd)
	rootCmd.AddCommand(explainCmd)
}
