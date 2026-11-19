package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
)

func sampleSnapshot() metrics.Snapshot {
	return metrics.Snapshot{
		Timestamp:       time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC),
		Hostname:        "box",
		IntervalSeconds: 1,
		CPU: &metrics.CPU{
			CPUUsage: procfs.CPUUsage{Cores: 2, UsagePercent: 37.5, PerCorePercent: []float64{50, 25}},
		},
		Memory: &procfs.MemInfo{TotalBytes: 8 << 30, UsedBytes: 2 << 30, UsedPercent: 25},
		Disks: []procfs.DiskUsage{{
			Mount:      procfs.Mount{Device: "/dev/sda1", MountPoint: "/", FSType: "ext4"},
			TotalBytes: 100 << 30, UsedPercent: 42,
		}},
		Network: []procfs.NetRate{
			{NetDev: procfs.NetDev{Name: "eth0", RxBytes: 4096}, RxBytesPerSec: 2048},
			{NetDev: procfs.NetDev{Name: "tunl0"}}, // never used: hidden in text
		},
		ProcessCount: 10,
		Processes: []metrics.ProcessInfo{{
			Process:    procfs.Process{PID: 1, User: "root", Cmdline: "/sbin/init", State: "S"},
			CPUPercent: 1.5,
		}},
	}
}

func TestText(t *testing.T) {
	var buf bytes.Buffer
	if err := (Text{}).Render(&buf, sampleSnapshot()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"sysmon · box", "CPU", "37.5%", "2 cores", "MEMORY", "2.0 GiB / 8.0 GiB",
		"DISKS", "/dev/sda1", "42.0%", "NETWORK", "eth0", "2.0 KiB/s", "1 interfaces with no traffic hidden",
		"PROCESSES  (showing 1 of 10)", "/sbin/init", "sleeping",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
}

func TestTextOnlyRenderedSections(t *testing.T) {
	var buf bytes.Buffer
	(Text{}).Render(&buf, metrics.Snapshot{Memory: &procfs.MemInfo{}})
	if out := buf.String(); strings.Contains(out, "CPU") || strings.Contains(out, "DISKS") {
		t.Errorf("unexpected sections:\n%s", out)
	}
}

func TestJSON(t *testing.T) {
	for _, compact := range []bool{false, true} {
		var buf bytes.Buffer
		if err := (JSON{Compact: compact}).Render(&buf, sampleSnapshot()); err != nil {
			t.Fatal(err)
		}
		lines := strings.Count(strings.TrimSpace(buf.String()), "\n")
		if compact && lines != 0 {
			t.Errorf("compact JSON should be one line, got %d newlines", lines)
		}

		// Round trip: the output must be valid JSON with the expected keys.
		var decoded map[string]any
		if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
		}
		cpu := decoded["cpu"].(map[string]any)
		if cpu["usage_percent"] != 37.5 {
			t.Errorf("cpu.usage_percent = %v", cpu["usage_percent"])
		}
		proc := decoded["processes"].([]any)[0].(map[string]any)
		if _, leaked := proc["CPUTicks"]; leaked {
			t.Error("internal CPUTicks field must not appear in JSON")
		}
	}
}

func TestHumanBytes(t *testing.T) {
	tests := map[uint64]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		5 << 20: "5.0 MiB", 3 << 30: "3.0 GiB", 2 << 40: "2.0 TiB",
	}
	for in, want := range tests {
		if got := HumanBytes(in); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestBarAndTruncate(t *testing.T) {
	if got := bar(50, 4); got != "[██░░]" {
		t.Errorf("bar(50,4) = %q", got)
	}
	if got := bar(150, 4); got != "[████]" {
		t.Errorf("bar should clamp above 100%%: %q", got)
	}
	if got := truncate("héllo world", 5); got != "héll…" {
		t.Errorf("truncate = %q", got)
	}
}
