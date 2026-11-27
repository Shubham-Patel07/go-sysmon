// Command sysmon reports CPU, memory, disk, network and process statistics
// on Linux by reading /proc directly.
//
//	sysmon [all|cpu|mem|disk|net|procs] [flags]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/alert"
	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
	"github.com/Shubham-Patel07/go-sysmon/internal/render"
)

// version is overwritten at build time by GoReleaser:
//
//	go build -ldflags "-X main.version=v1.2.3"
var version = "dev"

// Exit codes, so shell scripts can react to the outcome.
const (
	exitOK          = 0   // success
	exitError       = 1   // bad usage or a failure while collecting
	exitAlert       = 2   // at least one --alert threshold was breached
	exitInterrupted = 130 // Ctrl+C before a one-shot report finished (128 + SIGINT)
)

// commands maps each subcommand (and its aliases) to the sections it shows.
var commands = map[string]metrics.Sections{
	"all":       metrics.AllSections(),
	"cpu":       {CPU: true},
	"mem":       {Memory: true},
	"memory":    {Memory: true},
	"disk":      {Disk: true},
	"net":       {Network: true},
	"network":   {Network: true},
	"procs":     {Processes: true},
	"ps":        {Processes: true},
	"processes": {Processes: true},
}

const usage = `sysmon - a Linux system monitor that reads /proc directly

Usage:
  sysmon [command] [flags]

Commands:
  all      everything (default)
  cpu      CPU usage per core and load average
  mem      memory and swap
  disk     disk usage per mounted filesystem
  net      network throughput per interface
  procs    top processes by CPU or memory

Flags:
  --json             print JSON instead of tables (one object per line with --watch)
  --watch, -w        refresh continuously until Ctrl+C
  --count N          stop after N refreshes (implies --watch)
  --interval DUR     sampling window and refresh period, e.g. 500ms, 2s (default 1s)
  --top N            number of processes to show, 0 = all (default 10)
  --sort cpu|mem     process sort order (default cpu)
  --alert RULE       exit with status 2 if RULE is breached; repeatable.
                     RULE: cpu|mem|swap|load1|load5|load15|disk[:MOUNT] OP NUMBER
                     with OP one of > >= < <=, e.g. cpu>90, mem>=80, disk:/>95
  --version          print the version and exit

Exit status:
  0 ok, 1 error, 2 alert breached, 130 interrupted

Examples:
  sysmon
  sysmon procs --sort mem --top 5
  sysmon --json | jq '.memory.used_percent'
  sysmon cpu --watch --interval 2s
  sysmon mem --json --count 60 > memory.ndjson
  sysmon --alert 'cpu>90' --alert 'disk:/>95' || echo "server needs attention"
`

// stringList is a flag that can be given several times
// (--alert a --alert b). It satisfies the flag.Value interface.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// config is the parsed command line.
type config struct {
	command  string
	jsonOut  bool
	watch    bool
	count    int
	interval time.Duration
	top      int
	sortBy   string
	alerts   []alert.Rule
	procRoot string
	version  bool
}

func main() {
	// All real work happens in run, which returns an exit code instead of
	// calling os.Exit itself. That makes the whole CLI testable.
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "sysmon: %v\nRun 'sysmon --help' for usage.\n", err)
		return exitError
	}
	if cfg.version {
		// The banner already shows the version; the plain line is for
		// scripts, which never get the banner.
		if !printBanner(stdout) {
			fmt.Fprintln(stdout, "sysmon", version)
		}
		return exitOK
	}

	fs, err := procfs.New(cfg.procRoot)
	if err != nil {
		fmt.Fprintln(stderr, "sysmon:", err)
		return exitError
	}

	// Alerts may need sections the chosen command does not display
	// (e.g. `sysmon procs --alert mem>90`): collect the union, show only
	// what was asked for.
	display := commands[cfg.command]
	collector := metrics.NewCollector(fs, metrics.Options{
		Interval: cfg.interval,
		Sections: display.Union(alert.Sections(cfg.alerts)),
		TopN:     cfg.top,
		SortBy:   cfg.sortBy,
	})

	breached := false
	checkAlerts := func(snap *metrics.Snapshot) {
		snap.Alerts = alert.Check(cfg.alerts, *snap)
		if len(snap.Alerts) > 0 {
			breached = true
		}
		*snap = snap.Only(display)
	}

	var renderer render.Renderer = render.Text{}
	if cfg.jsonOut {
		// In watch mode, print one compact JSON object per line (NDJSON).
		renderer = render.JSON{Compact: cfg.watch}
	}

	// ctx is cancelled when the user presses Ctrl+C (SIGINT) or the process
	// is asked to stop (SIGTERM, e.g. by `docker stop` or systemd).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// A one-shot report is simply a watch loop that runs once.
	opts := watchOptions{interval: cfg.interval, count: 1}
	if cfg.watch {
		opts.count = cfg.count
		opts.clear = !cfg.jsonOut
	}
	if err := watch(ctx, collector, renderer, stdout, opts, checkAlerts); err != nil {
		fmt.Fprintln(stderr, "sysmon:", err)
		return exitError
	}
	switch {
	case breached:
		// Any alert during the run, even in watch mode, is reported via
		// the exit status so scripts and cron jobs can react.
		return exitAlert
	case ctx.Err() != nil && !cfg.watch:
		return exitInterrupted
	}
	return exitOK
}

// parseArgs accepts the command either before or after the flags:
// "sysmon cpu --json" and "sysmon --json cpu" both work.
func parseArgs(args []string, stderr io.Writer) (config, error) {
	cfg := config{command: "all"}

	flags := flag.NewFlagSet("sysmon", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		printBanner(stderr)
		fmt.Fprint(stderr, usage)
	}

	flags.BoolVar(&cfg.jsonOut, "json", false, "print JSON")
	flags.BoolVar(&cfg.watch, "watch", false, "refresh continuously")
	flags.BoolVar(&cfg.watch, "w", false, "shorthand for --watch") // two names, one variable
	flags.IntVar(&cfg.count, "count", 0, "stop after N refreshes")
	flags.DurationVar(&cfg.interval, "interval", time.Second, "sampling window")
	flags.IntVar(&cfg.top, "top", 10, "processes to show (0 = all)")
	flags.StringVar(&cfg.sortBy, "sort", "cpu", "process sort order: cpu or mem")
	var alertSpecs stringList
	flags.Var(&alertSpecs, "alert", "threshold rule, repeatable")
	flags.StringVar(&cfg.procRoot, "proc-root", procfs.DefaultRoot, "procfs location (for testing)")
	flags.BoolVar(&cfg.version, "version", false, "print version")

	// Go's flag package stops at the first non-flag argument, so pull a
	// leading command off first.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cfg.command, args = args[0], args[1:]
	}
	if err := flags.Parse(args); err != nil {
		return cfg, err
	}
	switch rest := flags.Args(); {
	case len(rest) == 1 && cfg.command == "all":
		cfg.command = rest[0]
	case len(rest) > 0:
		return cfg, fmt.Errorf("unexpected argument %q", rest[0])
	}

	if _, ok := commands[cfg.command]; !ok {
		return cfg, fmt.Errorf("unknown command %q", cfg.command)
	}
	if cfg.interval <= 0 {
		return cfg, errors.New("--interval must be positive")
	}
	if cfg.count < 0 {
		return cfg, errors.New("--count must be 0 or more")
	}
	if cfg.count > 0 {
		cfg.watch = true
	}
	if cfg.top < 0 {
		return cfg, errors.New("--top must be 0 or more")
	}
	if cfg.sortBy != "cpu" && cfg.sortBy != "mem" {
		return cfg, fmt.Errorf("--sort must be cpu or mem, not %q", cfg.sortBy)
	}
	rules, err := alert.ParseAll(alertSpecs)
	if err != nil {
		return cfg, err
	}
	cfg.alerts = rules
	return cfg, nil
}
