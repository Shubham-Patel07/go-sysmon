package procfs

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// MemInfo is a summary of /proc/meminfo. All sizes are in bytes.
//
// The `json:"..."` tags after each field control the key names used when the
// struct is converted to JSON (see docs/06-snapshot-and-json.md).
type MemInfo struct {
	TotalBytes      uint64  `json:"total_bytes"`
	FreeBytes       uint64  `json:"free_bytes"`
	AvailableBytes  uint64  `json:"available_bytes"`
	BuffersBytes    uint64  `json:"buffers_bytes"`
	CachedBytes     uint64  `json:"cached_bytes"`
	UsedBytes       uint64  `json:"used_bytes"`
	UsedPercent     float64 `json:"used_percent"`
	SwapTotalBytes  uint64  `json:"swap_total_bytes"`
	SwapFreeBytes   uint64  `json:"swap_free_bytes"`
	SwapUsedBytes   uint64  `json:"swap_used_bytes"`
	SwapUsedPercent float64 `json:"swap_used_percent"`
}

// MemInfo reads and summarises /proc/meminfo.
func (fs FS) MemInfo() (MemInfo, error) {
	data, err := fs.readFile("meminfo")
	if err != nil {
		return MemInfo{}, fmt.Errorf("read meminfo: %w", err)
	}
	fields, err := parseMemInfo(data)
	if err != nil {
		return MemInfo{}, err
	}
	return summarizeMemInfo(fields), nil
}

// parseMemInfo turns lines like
//
//	MemTotal:       16314960 kB
//	HugePages_Total:       0
//
// into a map from key ("MemTotal") to a value in bytes.
func parseMemInfo(data []byte) (map[string]uint64, error) {
	fields := make(map[string]uint64)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, rest, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue // not a "key: value" line; ignore it
		}
		parts := strings.Fields(rest) // ["16314960", "kB"] or ["0"]
		if len(parts) == 0 {
			continue
		}
		value, err := parseUint(parts[0])
		if err != nil {
			return nil, fmt.Errorf("meminfo %s: %w", key, err)
		}
		if len(parts) > 1 && parts[1] == "kB" {
			value *= 1024 // the kernel's "kB" really means KiB (1024 bytes)
		}
		fields[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if _, ok := fields["MemTotal"]; !ok {
		return nil, fmt.Errorf("meminfo: MemTotal missing")
	}
	return fields, nil
}

// summarizeMemInfo derives "used" values from the raw fields.
func summarizeMemInfo(f map[string]uint64) MemInfo {
	m := MemInfo{
		TotalBytes:     f["MemTotal"],
		FreeBytes:      f["MemFree"],
		BuffersBytes:   f["Buffers"],
		CachedBytes:    f["Cached"],
		SwapTotalBytes: f["SwapTotal"],
		SwapFreeBytes:  f["SwapFree"],
	}

	// MemAvailable (Linux 3.14+) is the kernel's own estimate of how much memory
	// can be given to new programs without swapping. Fall back to an
	// approximation on very old kernels that do not report it.
	if avail, ok := f["MemAvailable"]; ok {
		m.AvailableBytes = avail
	} else {
		m.AvailableBytes = m.FreeBytes + m.BuffersBytes + m.CachedBytes
	}
	if m.AvailableBytes > m.TotalBytes {
		m.AvailableBytes = m.TotalBytes
	}

	m.UsedBytes = m.TotalBytes - m.AvailableBytes
	m.UsedPercent = percent(float64(m.UsedBytes), float64(m.TotalBytes))

	if m.SwapFreeBytes <= m.SwapTotalBytes {
		m.SwapUsedBytes = m.SwapTotalBytes - m.SwapFreeBytes
	}
	m.SwapUsedPercent = percent(float64(m.SwapUsedBytes), float64(m.SwapTotalBytes))
	return m
}
