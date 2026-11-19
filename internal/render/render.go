// Package render prints a metrics.Snapshot for humans (tables) or for
// machines (JSON).
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
)

// Renderer writes a Snapshot somewhere. Text and JSON both satisfy it, so
// the CLI can pick one at startup and never care which it has.
type Renderer interface {
	Render(w io.Writer, s metrics.Snapshot) error
}

// JSON renders a Snapshot as JSON. Pretty output is indented for people;
// compact output puts each snapshot on one line (NDJSON), which is the
// friendliest format for streaming into other tools in watch mode.
type JSON struct {
	Compact bool
}

// Render implements Renderer.
func (r JSON) Render(w io.Writer, s metrics.Snapshot) error {
	enc := json.NewEncoder(w)
	if !r.Compact {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(s) // Encode always ends with a newline
}

// HumanBytes formats a byte count using binary units: 1536 -> "1.5 KiB".
func HumanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// bar draws a fixed-width usage bar such as [██████░░░░░░░░░░░░░░].
func bar(pct float64, width int) string {
	filled := int(pct/100*float64(width) + 0.5)
	filled = max(0, min(width, filled))
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

// truncate shortens s to at most n characters (runes, not bytes, so
// multi-byte UTF-8 characters are never cut in half).
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
