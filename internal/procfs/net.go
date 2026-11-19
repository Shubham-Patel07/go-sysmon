package procfs

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
	"time"
)

// NetDev holds the cumulative counters for one network interface since boot.
type NetDev struct {
	Name      string `json:"interface"`
	RxBytes   uint64 `json:"rx_bytes"`
	RxPackets uint64 `json:"rx_packets"`
	RxErrors  uint64 `json:"rx_errors"`
	RxDropped uint64 `json:"rx_dropped"`
	TxBytes   uint64 `json:"tx_bytes"`
	TxPackets uint64 `json:"tx_packets"`
	TxErrors  uint64 `json:"tx_errors"`
	TxDropped uint64 `json:"tx_dropped"`
}

// NetDevs parses /proc/net/dev:
//
//	Inter-|   Receive                            |  Transmit
//	 face |bytes    packets errs drop fifo frame compressed multicast|bytes ...
//	  eth0: 9876543   12345    0    3    0     0          0         0  1234567 ...
func (fs FS) NetDevs() ([]NetDev, error) {
	data, err := fs.readFile("net", "dev")
	if err != nil {
		return nil, fmt.Errorf("read net/dev: %w", err)
	}
	return parseNetDev(data)
}

func parseNetDev(data []byte) ([]NetDev, error) {
	var devs []NetDev
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		// Data lines contain "name:"; the two header lines do not.
		// Cut on ':' rather than splitting on spaces, because large counters
		// can touch the colon ("eth0:123456...").
		name, rest, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		cols := strings.Fields(rest)
		if len(cols) < 16 {
			return nil, fmt.Errorf("net/dev %s: expected 16 columns, got %d", strings.TrimSpace(name), len(cols))
		}
		// Receive columns 0-7, transmit columns 8-15.
		var v [16]uint64
		for i := range v {
			n, err := parseUint(cols[i])
			if err != nil {
				return nil, fmt.Errorf("net/dev %s column %d: %w", strings.TrimSpace(name), i, err)
			}
			v[i] = n
		}
		devs = append(devs, NetDev{
			Name:    strings.TrimSpace(name),
			RxBytes: v[0], RxPackets: v[1], RxErrors: v[2], RxDropped: v[3],
			TxBytes: v[8], TxPackets: v[9], TxErrors: v[10], TxDropped: v[11],
		})
	}
	return devs, scanner.Err()
}

// NetRate is an interface's counters plus its throughput over a sampling window.
type NetRate struct {
	NetDev
	RxBytesPerSec float64 `json:"rx_bytes_per_sec"`
	TxBytesPerSec float64 `json:"tx_bytes_per_sec"`
}

// NetRates computes per-second throughput for each interface in cur by
// comparing it with the same interface in prev. Interfaces that are new (no
// previous reading) or whose counters reset get a rate of 0.
func NetRates(prev, cur []NetDev, elapsed time.Duration) []NetRate {
	before := make(map[string]NetDev, len(prev))
	for _, d := range prev {
		before[d.Name] = d
	}

	secs := elapsed.Seconds()
	rates := make([]NetRate, 0, len(cur))
	for _, d := range cur {
		r := NetRate{NetDev: d}
		if p, ok := before[d.Name]; ok && secs > 0 {
			r.RxBytesPerSec = rate(p.RxBytes, d.RxBytes, secs)
			r.TxBytesPerSec = rate(p.TxBytes, d.TxBytes, secs)
		}
		rates = append(rates, r)
	}
	return rates
}

// rate returns (cur-prev)/secs, or 0 if the counter went backwards.
func rate(prev, cur uint64, secs float64) float64 {
	if cur < prev {
		return 0
	}
	return float64(cur-prev) / secs
}
