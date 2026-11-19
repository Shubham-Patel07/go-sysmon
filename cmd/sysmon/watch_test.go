package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
	"github.com/Shubham-Patel07/go-sysmon/internal/render"
)

func TestWatchCountJSONLines(t *testing.T) {
	code, out, errOut := runCLI("cpu", "--json", "--count", "3", "--interval", "5ms", "--proc-root", fixtureRoot)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3 (one JSON object per refresh):\n%s", len(lines), out)
	}
	for i, line := range lines {
		var snap metrics.Snapshot
		if err := json.Unmarshal([]byte(line), &snap); err != nil {
			t.Errorf("line %d is not valid JSON: %v", i+1, err)
		}
	}
	if strings.Contains(out, clearScreen) {
		t.Error("JSON output must never contain the clear-screen escape code")
	}
}

func TestWatchTextClearsScreen(t *testing.T) {
	code, out, _ := runCLI("mem", "--count", "2", "--interval", "5ms", "--proc-root", fixtureRoot)
	if code != exitOK || strings.Count(out, clearScreen) != 2 {
		t.Errorf("exit %d, %d clears, want 2", code, strings.Count(out, clearScreen))
	}
}

func TestWatchStopsOnCancel(t *testing.T) {
	fs, err := procfs.New(fixtureRoot)
	if err != nil {
		t.Fatal(err)
	}
	c := metrics.NewCollector(fs, metrics.Options{Sections: metrics.Sections{CPU: true}, Interval: 5 * time.Millisecond})

	// Cancel after ~50ms; with count 0 the loop would otherwise run forever.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	refreshes := 0
	var buf bytes.Buffer
	opts := watchOptions{interval: 5 * time.Millisecond}
	err = watch(ctx, c, render.JSON{Compact: true}, &buf, opts, func(*metrics.Snapshot) { refreshes++ })
	if err != nil {
		t.Fatalf("watch returned %v, want nil on cancellation", err)
	}
	if refreshes < 2 {
		t.Errorf("only %d refreshes in 50ms at a 5ms interval", refreshes)
	}
}
