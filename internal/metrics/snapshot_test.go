package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
)

func fixtureFS(t *testing.T) procfs.FS {
	t.Helper()
	fs, err := procfs.New("../procfs/testdata/proc")
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestCollectFromFixtures(t *testing.T) {
	c := NewCollector(fixtureFS(t), Options{Sections: AllSections(), TopN: 2, SortBy: "mem"})
	snap, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if snap.CPU == nil || snap.CPU.Cores != 2 || snap.CPU.LoadAverage.Load1 != 0.52 {
		t.Errorf("CPU = %+v", snap.CPU)
	}
	if snap.Memory == nil || !approx(snap.Memory.UsedPercent, 25) {
		t.Errorf("Memory = %+v", snap.Memory)
	}
	if len(snap.Network) != 3 {
		t.Errorf("Network has %d interfaces, want 3", len(snap.Network))
	}
	if snap.ProcessCount != 3 || len(snap.Processes) != 2 {
		t.Fatalf("ProcessCount=%d len=%d, want 3 and 2 (TopN)", snap.ProcessCount, len(snap.Processes))
	}
	// Sorted by memory: pid 42 (50 MiB) before pid 1 (~11.7 MiB).
	if snap.Processes[0].PID != 42 || snap.Processes[1].PID != 1 {
		t.Errorf("order = %d, %d", snap.Processes[0].PID, snap.Processes[1].PID)
	}
	// 51200 KiB of 8000000 KiB total RAM.
	if !approx(snap.Processes[0].MemPercent, 0.64) {
		t.Errorf("MemPercent = %.3f", snap.Processes[0].MemPercent)
	}
}

func TestCollectOnlyRequestedSections(t *testing.T) {
	c := NewCollector(fixtureFS(t), Options{Sections: Sections{Memory: true}})
	snap, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.CPU != nil || snap.Disks != nil || snap.Network != nil || snap.Processes != nil {
		t.Errorf("unrequested sections should be empty: %+v", snap)
	}

	data, _ := json.Marshal(snap)
	for _, key := range []string{`"cpu"`, `"disks"`, `"network"`, `"processes"`} {
		if strings.Contains(string(data), key) {
			t.Errorf("JSON should omit %s: %s", key, data)
		}
	}
	if !strings.Contains(string(data), `"used_percent":25`) {
		t.Errorf("JSON missing memory: %s", data)
	}
}

func TestCollectCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled: Collect must not wait for the interval
	c := NewCollector(fixtureFS(t), Options{Sections: Sections{CPU: true}, Interval: time.Hour})

	start := time.Now()
	_, err := c.Collect(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Error("Collect ignored cancellation")
	}
}

func TestProcessUsage(t *testing.T) {
	prev := sample{
		cpu: procfs.CPUStat{Total: procfs.CPUTimes{Idle: 0}, PerCPU: make([]procfs.CPUTimes, 2)},
		procs: []procfs.Process{
			{PID: 10, StartTicks: 1, CPUTicks: 100},
			{PID: 20, StartTicks: 1, CPUTicks: 100},
		},
	}
	// 200 ticks passed across 2 cores = 100 ticks per core.
	cur := sample{
		cpu: procfs.CPUStat{Total: procfs.CPUTimes{Idle: 200}, PerCPU: make([]procfs.CPUTimes, 2)},
		procs: []procfs.Process{
			{PID: 10, StartTicks: 1, CPUTicks: 150, RSSBytes: 250}, // +50 ticks -> 50%
			{PID: 20, StartTicks: 9, CPUTicks: 500},                // PID reused -> no history
			{PID: 30, StartTicks: 1, CPUTicks: 10},                 // new process
		},
	}
	got := processUsage(prev, cur, 1000)

	if !approx(got[0].CPUPercent, 50) || !approx(got[0].MemPercent, 25) {
		t.Errorf("pid 10 = %+v", got[0])
	}
	if got[1].CPUPercent != 0 || got[2].CPUPercent != 0 {
		t.Errorf("reused/new pids should have 0%% CPU: %v, %v", got[1].CPUPercent, got[2].CPUPercent)
	}
}

func TestSortProcesses(t *testing.T) {
	procs := []ProcessInfo{
		{Process: procfs.Process{PID: 3, RSSBytes: 10}, CPUPercent: 5},
		{Process: procfs.Process{PID: 1, RSSBytes: 30}, CPUPercent: 5},
		{Process: procfs.Process{PID: 2, RSSBytes: 20}, CPUPercent: 90},
	}
	sortProcesses(procs, "cpu")
	if procs[0].PID != 2 || procs[1].PID != 1 || procs[2].PID != 3 {
		t.Errorf("cpu order = %d %d %d", procs[0].PID, procs[1].PID, procs[2].PID)
	}
	sortProcesses(procs, "mem")
	if procs[0].PID != 1 || procs[1].PID != 2 || procs[2].PID != 3 {
		t.Errorf("mem order = %d %d %d", procs[0].PID, procs[1].PID, procs[2].PID)
	}
}
