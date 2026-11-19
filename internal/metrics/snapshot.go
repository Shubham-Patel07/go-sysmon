// Package metrics turns raw procfs readings into a Snapshot: percentages,
// rates and sorted process lists that are ready to print or export as JSON.
//
// Anything expressed "per second" or as "% busy" needs two readings taken
// some time apart. The Collector keeps the previous reading between calls,
// so in watch mode each refresh only needs one new reading.
package metrics

import (
	"context"
	"os"
	"sort"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
)

// Sections selects which metrics to collect.
type Sections struct {
	CPU       bool
	Memory    bool
	Disk      bool
	Network   bool
	Processes bool
}

// AllSections enables everything.
func AllSections() Sections {
	return Sections{CPU: true, Memory: true, Disk: true, Network: true, Processes: true}
}

// Union returns the sections enabled in either s or other.
func (s Sections) Union(other Sections) Sections {
	return Sections{
		CPU:       s.CPU || other.CPU,
		Memory:    s.Memory || other.Memory,
		Disk:      s.Disk || other.Disk,
		Network:   s.Network || other.Network,
		Processes: s.Processes || other.Processes,
	}
}

// Only returns a copy of the snapshot with every section not in sec removed.
// Used when extra sections were collected just to evaluate alerts.
func (snap Snapshot) Only(sec Sections) Snapshot {
	if !sec.CPU {
		snap.CPU = nil
	}
	if !sec.Memory {
		snap.Memory = nil
	}
	if !sec.Disk {
		snap.Disks = nil
	}
	if !sec.Network {
		snap.Network = nil
	}
	if !sec.Processes {
		snap.Processes, snap.ProcessCount = nil, 0
	}
	return snap
}

// Alert describes a threshold rule that was breached (see package alert).
type Alert struct {
	Rule    string  `json:"rule"`    // the rule as the user wrote it, e.g. "cpu>90"
	Subject string  `json:"subject"` // what was measured, e.g. "cpu" or "disk /"
	Value   float64 `json:"value"`   // the measured value
	Message string  `json:"message"` // human-readable summary
}

// Options configures a Collector.
type Options struct {
	Interval time.Duration // time between the two readings on the first Collect
	Sections Sections
	TopN     int    // keep only the N busiest processes (0 = keep all)
	SortBy   string // "cpu" (default) or "mem"
}

// CPU combines usage percentages with the load average.
type CPU struct {
	procfs.CPUUsage
	LoadAverage procfs.LoadAvg `json:"load_average"`
}

// ProcessInfo is a process plus the percentages computed for it.
type ProcessInfo struct {
	procfs.Process
	CPUPercent float64 `json:"cpu_percent"` // like top: 100 = one full core
	MemPercent float64 `json:"mem_percent"` // RSS as a share of total RAM
}

// Snapshot is everything sysmon knows at one moment. Sections that were not
// requested are nil/empty and, thanks to `omitempty`, absent from the JSON.
type Snapshot struct {
	Timestamp       time.Time          `json:"timestamp"`
	Hostname        string             `json:"hostname"`
	IntervalSeconds float64            `json:"interval_seconds"`
	Alerts          []Alert            `json:"alerts,omitempty"`
	CPU             *CPU               `json:"cpu,omitempty"`
	Memory          *procfs.MemInfo    `json:"memory,omitempty"`
	Disks           []procfs.DiskUsage `json:"disks,omitempty"`
	Network         []procfs.NetRate   `json:"network,omitempty"`
	ProcessCount    int                `json:"process_count,omitempty"`
	Processes       []ProcessInfo      `json:"processes,omitempty"`
}

// sample is one raw reading of the counters that need a "before" and "after".
type sample struct {
	at    time.Time
	cpu   procfs.CPUStat
	net   []procfs.NetDev
	procs []procfs.Process
}

// Collector produces Snapshots. It is not safe for concurrent use.
type Collector struct {
	fs   procfs.FS
	opts Options
	prev *sample // nil until the first reading has been taken
}

// NewCollector returns a Collector reading from fs.
func NewCollector(fs procfs.FS, opts Options) *Collector {
	if opts.SortBy == "" {
		opts.SortBy = "cpu"
	}
	return &Collector{fs: fs, opts: opts}
}

// Collect returns a new Snapshot. The first call takes a reading, waits for
// Options.Interval and takes a second one. Later calls compare against the
// previous call's reading, so they return immediately.
func (c *Collector) Collect(ctx context.Context) (Snapshot, error) {
	if c.prev == nil {
		first, err := c.sample()
		if err != nil {
			return Snapshot{}, err
		}
		c.prev = &first
		if err := sleep(ctx, c.opts.Interval); err != nil {
			return Snapshot{}, err
		}
	}

	cur, err := c.sample()
	if err != nil {
		return Snapshot{}, err
	}
	snap, err := c.build(*c.prev, cur)
	if err != nil {
		return Snapshot{}, err
	}
	c.prev = &cur
	return snap, nil
}

// sleep waits for d, returning early with ctx.Err() if ctx is cancelled
// (for example when the user presses Ctrl+C).
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// sample reads only the counters needed by the enabled sections.
func (c *Collector) sample() (sample, error) {
	s := sample{at: time.Now()}
	var err error
	sec := c.opts.Sections

	// Process CPU% is measured against total CPU time, so it needs /proc/stat too.
	if sec.CPU || sec.Processes {
		if s.cpu, err = c.fs.CPUStat(); err != nil {
			return s, err
		}
	}
	if sec.Network {
		if s.net, err = c.fs.NetDevs(); err != nil {
			return s, err
		}
	}
	if sec.Processes {
		if s.procs, err = c.fs.Processes(); err != nil {
			return s, err
		}
	}
	return s, nil
}

// build compares two samples and reads the metrics that need no comparison
// (memory, disk, load average).
func (c *Collector) build(prev, cur sample) (Snapshot, error) {
	sec := c.opts.Sections
	elapsed := cur.at.Sub(prev.at)

	snap := Snapshot{
		Timestamp:       cur.at.UTC(),
		IntervalSeconds: elapsed.Seconds(),
	}
	snap.Hostname, _ = os.Hostname() // purely informational; ignore errors

	if sec.CPU {
		load, err := c.fs.LoadAvg()
		if err != nil {
			return Snapshot{}, err
		}
		snap.CPU = &CPU{
			CPUUsage:    procfs.CPUUsageBetween(prev.cpu, cur.cpu),
			LoadAverage: load,
		}
	}

	var mem procfs.MemInfo
	if sec.Memory || sec.Processes { // processes need total RAM for MemPercent
		var err error
		if mem, err = c.fs.MemInfo(); err != nil {
			return Snapshot{}, err
		}
		if sec.Memory {
			snap.Memory = &mem
		}
	}

	if sec.Disk {
		disks, err := c.fs.DiskUsage()
		if err != nil {
			return Snapshot{}, err
		}
		if disks == nil {
			// Non-nil but empty means "collected, found nothing", which the
			// text output shows as "(no disks found)" rather than hiding.
			disks = []procfs.DiskUsage{}
		}
		snap.Disks = disks
	}

	if sec.Network {
		snap.Network = procfs.NetRates(prev.net, cur.net, elapsed)
	}

	if sec.Processes {
		procs := processUsage(prev, cur, mem.TotalBytes)
		sortProcesses(procs, c.opts.SortBy)
		snap.ProcessCount = len(procs)
		if c.opts.TopN > 0 && len(procs) > c.opts.TopN {
			procs = procs[:c.opts.TopN]
		}
		snap.Processes = procs
	}
	return snap, nil
}

// procKey identifies a process across two samples. PID alone is not enough,
// because the kernel reuses PIDs after a process exits.
type procKey struct {
	pid   int
	start uint64
}

// processUsage computes CPU% and MEM% for every process in cur.
//
// CPU% follows top's convention: ticks the process used, divided by the ticks
// ONE core had available in the same window. A process keeping two cores
// busy shows 200%.
func processUsage(prev, cur sample, memTotal uint64) []ProcessInfo {
	before := make(map[procKey]uint64, len(prev.procs))
	for _, p := range prev.procs {
		before[procKey{p.PID, p.StartTicks}] = p.CPUTicks
	}

	cores := len(cur.cpu.PerCPU)
	if cores == 0 {
		cores = 1
	}
	var ticksPerCore float64
	if cur.cpu.Total.Total() > prev.cpu.Total.Total() {
		ticksPerCore = float64(cur.cpu.Total.Total()-prev.cpu.Total.Total()) / float64(cores)
	}

	out := make([]ProcessInfo, 0, len(cur.procs))
	for _, p := range cur.procs {
		info := ProcessInfo{Process: p}
		if old, ok := before[procKey{p.PID, p.StartTicks}]; ok && ticksPerCore > 0 && p.CPUTicks >= old {
			info.CPUPercent = float64(p.CPUTicks-old) / ticksPerCore * 100
		}
		if memTotal > 0 {
			info.MemPercent = float64(p.RSSBytes) / float64(memTotal) * 100
		}
		out = append(out, info)
	}
	return out
}

// sortProcesses orders by CPU% or memory, highest first; PID breaks ties so
// the order is stable between refreshes.
func sortProcesses(procs []ProcessInfo, by string) {
	sort.Slice(procs, func(i, j int) bool {
		a, b := procs[i], procs[j]
		if by == "mem" {
			if a.RSSBytes != b.RSSBytes {
				return a.RSSBytes > b.RSSBytes
			}
		} else {
			if a.CPUPercent != b.CPUPercent {
				return a.CPUPercent > b.CPUPercent
			}
			if a.RSSBytes != b.RSSBytes {
				return a.RSSBytes > b.RSSBytes
			}
		}
		return a.PID < b.PID
	})
}
