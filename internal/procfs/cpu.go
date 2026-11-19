package procfs

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// CPUTimes holds the cumulative time a CPU has spent in each state since boot,
// measured in "jiffies" (clock ticks, normally 1/100th of a second).
// The numbers only ever grow, so usage is computed from the difference
// between two readings (see UsagePercent).
type CPUTimes struct {
	User    uint64 // running normal user-space programs
	Nice    uint64 // running low-priority (niced) user-space programs
	System  uint64 // running kernel code
	Idle    uint64 // doing nothing
	IOWait  uint64 // idle while waiting for disk I/O
	IRQ     uint64 // servicing hardware interrupts
	SoftIRQ uint64 // servicing software interrupts
	Steal   uint64 // time stolen by the hypervisor (virtual machines)
}

// Total is the sum of all states. Guest time is already included in User,
// so it is deliberately not added again.
func (t CPUTimes) Total() uint64 {
	return t.User + t.Nice + t.System + t.Idle + t.IOWait + t.IRQ + t.SoftIRQ + t.Steal
}

// IdleTotal is time the CPU was not doing work (idle + waiting for I/O).
func (t CPUTimes) IdleTotal() uint64 {
	return t.Idle + t.IOWait
}

// CPUStat is one reading of /proc/stat.
type CPUStat struct {
	Total  CPUTimes   // the aggregate "cpu" line (all cores added together)
	PerCPU []CPUTimes // one entry per "cpuN" line
}

// CPUStat reads /proc/stat.
func (fs FS) CPUStat() (CPUStat, error) {
	data, err := fs.readFile("stat")
	if err != nil {
		return CPUStat{}, fmt.Errorf("read stat: %w", err)
	}
	return parseCPUStat(data)
}

// parseCPUStat parses lines such as
//
//	cpu  4705 356 584 3699176 23060 0 277 0 0 0
//	cpu0 1393 280 290 1846514 11483 0 186 0 0 0
//
// and ignores everything else in the file (intr, ctxt, btime, ...).
func parseCPUStat(data []byte) (CPUStat, error) {
	var stat CPUStat
	foundTotal := false

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		times, err := parseCPUTimes(fields[1:])
		if err != nil {
			return CPUStat{}, fmt.Errorf("stat %s: %w", fields[0], err)
		}
		if fields[0] == "cpu" {
			stat.Total = times
			foundTotal = true
		} else {
			stat.PerCPU = append(stat.PerCPU, times)
		}
	}
	if err := scanner.Err(); err != nil {
		return CPUStat{}, err
	}
	if !foundTotal {
		return CPUStat{}, fmt.Errorf("stat: aggregate cpu line missing")
	}
	return stat, nil
}

// parseCPUTimes converts the numeric columns of a cpu line. Older kernels
// print fewer columns; missing ones stay zero.
func parseCPUTimes(cols []string) (CPUTimes, error) {
	if len(cols) < 4 {
		return CPUTimes{}, fmt.Errorf("expected at least 4 columns, got %d", len(cols))
	}
	// Pointers let one loop fill eight different struct fields in order.
	var t CPUTimes
	targets := []*uint64{&t.User, &t.Nice, &t.System, &t.Idle, &t.IOWait, &t.IRQ, &t.SoftIRQ, &t.Steal}
	for i, target := range targets {
		if i >= len(cols) {
			break
		}
		v, err := parseUint(cols[i])
		if err != nil {
			return CPUTimes{}, err
		}
		*target = v
	}
	return t, nil
}

// UsagePercent returns how busy a CPU was between two readings, 0–100.
//
//	busy% = 1 - (idle delta / total delta)
func UsagePercent(prev, cur CPUTimes) float64 {
	// Counters can appear to go backwards (e.g. CPU hot-plug); treat as no data.
	if cur.Total() <= prev.Total() || cur.IdleTotal() < prev.IdleTotal() {
		return 0
	}
	totalDelta := float64(cur.Total() - prev.Total())
	idleDelta := float64(cur.IdleTotal() - prev.IdleTotal())
	return percent(totalDelta-idleDelta, totalDelta)
}

// CPUUsage is the computed result of comparing two CPUStat readings.
type CPUUsage struct {
	Cores          int       `json:"cores"`
	UsagePercent   float64   `json:"usage_percent"`
	PerCorePercent []float64 `json:"per_core_percent"`
}

// CPUUsageBetween compares two readings taken some time apart.
func CPUUsageBetween(prev, cur CPUStat) CPUUsage {
	u := CPUUsage{
		Cores:          len(cur.PerCPU),
		UsagePercent:   UsagePercent(prev.Total, cur.Total),
		PerCorePercent: make([]float64, len(cur.PerCPU)),
	}
	for i := range cur.PerCPU {
		if i < len(prev.PerCPU) {
			u.PerCorePercent[i] = UsagePercent(prev.PerCPU[i], cur.PerCPU[i])
		}
	}
	return u
}

// LoadAvg is the run-queue load average from /proc/loadavg: roughly how many
// processes were running or waiting to run, averaged over 1, 5 and 15 minutes.
type LoadAvg struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

// LoadAvg reads /proc/loadavg, e.g. "0.52 0.48 0.40 1/123 4567".
func (fs FS) LoadAvg() (LoadAvg, error) {
	data, err := fs.readFile("loadavg")
	if err != nil {
		return LoadAvg{}, fmt.Errorf("read loadavg: %w", err)
	}
	var l LoadAvg
	// Sscan reads space-separated values into the given pointers.
	if _, err := fmt.Sscan(string(data), &l.Load1, &l.Load5, &l.Load15); err != nil {
		return LoadAvg{}, fmt.Errorf("parse loadavg: %w", err)
	}
	return l, nil
}
