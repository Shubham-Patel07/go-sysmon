package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
)

// Text renders a Snapshot as aligned tables for a terminal.
type Text struct{}

// Render implements Renderer.
func (Text) Render(w io.Writer, s metrics.Snapshot) error {
	// tabwriter aligns columns: cells are separated by '\t' and each
	// column is padded to the width of its widest cell.
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	fmt.Fprintf(tw, "sysmon · %s · %s · sampled over %.1fs\n",
		s.Hostname, s.Timestamp.Local().Format("2006-01-02 15:04:05 MST"), s.IntervalSeconds)

	if len(s.Alerts) > 0 {
		fmt.Fprintln(tw, "\nALERTS")
		for _, a := range s.Alerts {
			fmt.Fprintf(tw, "  ✖ %s  [%s]\n", a.Message, a.Rule)
		}
	}
	if s.CPU != nil {
		writeCPU(tw, s.CPU)
	}
	if s.Memory != nil {
		writeMemory(tw, s)
	}
	if s.Disks != nil {
		writeDisks(tw, s)
	}
	if s.Network != nil {
		writeNetwork(tw, s)
	}
	if s.Processes != nil {
		writeProcesses(tw, s)
	}
	return tw.Flush() // nothing is written to w until Flush
}

func writeCPU(w io.Writer, c *metrics.CPU) {
	fmt.Fprintf(w, "\nCPU   %s %5.1f%%   %d cores · load %.2f %.2f %.2f\n",
		bar(c.UsagePercent, 20), c.UsagePercent, c.Cores,
		c.LoadAverage.Load1, c.LoadAverage.Load5, c.LoadAverage.Load15)

	const perLine = 4
	for i, pct := range c.PerCorePercent {
		fmt.Fprintf(w, "  cpu%-3d %s %5.1f%%", i, bar(pct, 10), pct)
		if (i+1)%perLine == 0 || i == len(c.PerCorePercent)-1 {
			fmt.Fprintln(w)
		}
	}
}

func writeMemory(w io.Writer, s metrics.Snapshot) {
	m := s.Memory
	fmt.Fprintln(w, "\nMEMORY")
	fmt.Fprintf(w, "  RAM   %s %5.1f%%   %s / %s  (%s available)\n",
		bar(m.UsedPercent, 20), m.UsedPercent,
		HumanBytes(m.UsedBytes), HumanBytes(m.TotalBytes), HumanBytes(m.AvailableBytes))
	if m.SwapTotalBytes > 0 {
		fmt.Fprintf(w, "  Swap  %s %5.1f%%   %s / %s\n",
			bar(m.SwapUsedPercent, 20), m.SwapUsedPercent,
			HumanBytes(m.SwapUsedBytes), HumanBytes(m.SwapTotalBytes))
	} else {
		fmt.Fprintln(w, "  Swap  none")
	}
}

func writeDisks(w io.Writer, s metrics.Snapshot) {
	fmt.Fprintln(w, "\nDISKS")
	if len(s.Disks) == 0 {
		fmt.Fprintln(w, "  (no disks found)")
		return
	}
	fmt.Fprintln(w, "  MOUNT\tDEVICE\tTYPE\tSIZE\tUSED\tAVAIL\tUSE%\t")
	for _, d := range s.Disks {
		fmt.Fprintf(w, "  %s\t%s\t%s\t%s\t%s\t%s\t%.1f%%\t\n",
			truncate(d.MountPoint, 30), truncate(d.Device, 24), d.FSType,
			HumanBytes(d.TotalBytes), HumanBytes(d.UsedBytes), HumanBytes(d.AvailableBytes),
			d.UsedPercent)
	}
}

func writeNetwork(w io.Writer, s metrics.Snapshot) {
	fmt.Fprintln(w, "\nNETWORK")
	fmt.Fprintln(w, "  IFACE\tRX/s\tTX/s\tRX TOTAL\tTX TOTAL\tERR\tDROP\t")
	idle := 0
	for _, n := range s.Network {
		// Linux creates many tunnel devices (tunl0, sit0, gre0, ...) that
		// never carry traffic. Hide them here; the JSON still has them.
		if n.RxBytes == 0 && n.TxBytes == 0 {
			idle++
			continue
		}
		fmt.Fprintf(w, "  %s\t%s/s\t%s/s\t%s\t%s\t%d\t%d\t\n",
			n.Name,
			HumanBytes(uint64(n.RxBytesPerSec)), HumanBytes(uint64(n.TxBytesPerSec)),
			HumanBytes(n.RxBytes), HumanBytes(n.TxBytes),
			n.RxErrors+n.TxErrors, n.RxDropped+n.TxDropped)
	}
	if idle > 0 {
		fmt.Fprintf(w, "  (%d interfaces with no traffic hidden)\n", idle)
	}
}

func writeProcesses(w io.Writer, s metrics.Snapshot) {
	fmt.Fprintf(w, "\nPROCESSES  (showing %d of %d)\n", len(s.Processes), s.ProcessCount)
	fmt.Fprintln(w, "  PID\tUSER\tCPU%\tMEM%\tRSS\tTHR\tSTATE\tCOMMAND")
	for _, p := range s.Processes {
		fmt.Fprintf(w, "  %d\t%s\t%.1f\t%.1f\t%s\t%d\t%s\t%s\n",
			p.PID, truncate(p.User, 12), p.CPUPercent, p.MemPercent,
			HumanBytes(p.RSSBytes), p.Threads, p.StateName(),
			truncate(strings.TrimSpace(p.Cmdline), 60))
	}
}
