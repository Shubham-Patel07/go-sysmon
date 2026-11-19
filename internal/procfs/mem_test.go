package procfs

import (
	"errors"
	"math"
	"testing"
)

// testFS points at saved /proc files so tests behave the same on every machine.
func testFS(t *testing.T) FS {
	t.Helper()
	fs, err := New("testdata/proc")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return fs
}

// approx compares floats with a small tolerance (floats are rarely exactly equal).
func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestNewMissingRoot(t *testing.T) {
	_, err := New("testdata/does-not-exist")
	if !errors.Is(err, ErrNoProcfs) {
		t.Fatalf("want ErrNoProcfs, got %v", err)
	}
}

func TestMemInfo(t *testing.T) {
	m, err := testFS(t).MemInfo()
	if err != nil {
		t.Fatalf("MemInfo: %v", err)
	}

	const kib = 1024
	if m.TotalBytes != 8000000*kib {
		t.Errorf("TotalBytes = %d", m.TotalBytes)
	}
	if m.AvailableBytes != 6000000*kib {
		t.Errorf("AvailableBytes = %d", m.AvailableBytes)
	}
	if m.UsedBytes != 2000000*kib {
		t.Errorf("UsedBytes = %d, want total-available", m.UsedBytes)
	}
	if !approx(m.UsedPercent, 25) {
		t.Errorf("UsedPercent = %.2f, want 25", m.UsedPercent)
	}
	if m.SwapUsedBytes != 500000*kib || !approx(m.SwapUsedPercent, 25) {
		t.Errorf("swap used = %d (%.2f%%)", m.SwapUsedBytes, m.SwapUsedPercent)
	}
}

func TestMemInfoWithoutMemAvailable(t *testing.T) {
	fields, err := parseMemInfo([]byte("MemTotal: 1000 kB\nMemFree: 100 kB\nBuffers: 50 kB\nCached: 250 kB\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := summarizeMemInfo(fields)
	if m.AvailableBytes != 400*1024 {
		t.Errorf("fallback available = %d, want free+buffers+cached", m.AvailableBytes)
	}
}

func TestParseMemInfoErrors(t *testing.T) {
	if _, err := parseMemInfo([]byte("MemFree: 1 kB\n")); err == nil {
		t.Error("expected error when MemTotal is missing")
	}
	if _, err := parseMemInfo([]byte("MemTotal: abc kB\n")); err == nil {
		t.Error("expected error for non-numeric value")
	}
}
