package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"unicode/utf8"
)

// Each letter of the logo, drawn in the figlet "ANSI Shadow" style. Every
// row of one letter has the same width, so letters can be glued side by side.
var (
	glyphS = []string{
		"███████╗",
		"██╔════╝",
		"███████╗",
		"╚════██║",
		"███████║",
		"╚══════╝",
	}
	glyphY = []string{
		"██╗   ██╗",
		"╚██╗ ██╔╝",
		" ╚████╔╝ ",
		"  ╚██╔╝  ",
		"   ██║   ",
		"   ╚═╝   ",
	}
	glyphM = []string{
		"███╗   ███╗",
		"████╗ ████║",
		"██╔████╔██║",
		"██║╚██╔╝██║",
		"██║ ╚═╝ ██║",
		"╚═╝     ╚═╝",
	}
	glyphO = []string{
		" ██████╗ ",
		"██╔═══██╗",
		"██║   ██║",
		"██║   ██║",
		"╚██████╔╝",
		" ╚═════╝ ",
	}
	glyphN = []string{
		"███╗   ██╗",
		"████╗  ██║",
		"██╔██╗ ██║",
		"██║╚██╗██║",
		"██║ ╚████║",
		"╚═╝  ╚═══╝",
	}
)

// bannerLines is the full "SYSMON" logo, built once from the letters above.
var bannerLines = joinGlyphs(glyphS, glyphY, glyphS, glyphM, glyphO, glyphN)

// joinGlyphs places letters next to each other, row by row.
func joinGlyphs(letters ...[]string) []string {
	rows := make([]string, len(letters[0]))
	for i := range rows {
		for _, letter := range letters {
			rows[i] += letter[i]
		}
	}
	return rows
}

// gradient is a neon cyan → blue → purple → pink ramp from the 256-color
// palette. The logo is colored left to right along it.
var gradient = []int{51, 45, 39, 33, 63, 99, 135, 171, 207}

// ANSI escape codes. "\033[1;38;5;Nm" means bold + color N from the
// 256-color palette; "\033[2m" is dim; "\033[0m" resets everything.
const (
	colorBold  = "\033[1m"
	colorFaint = "\033[2m"
	colorReset = "\033[0m"
)

func color256(n int) string { return fmt.Sprintf("\033[1;38;5;%dm", n) }

// paintGradient colors s column by column along the gradient, spreading the
// colors evenly over width columns. The logo is made of multi-byte runes
// like █ and ╗, so we count runes (columns), not bytes.
func paintGradient(s string, width int) string {
	var b strings.Builder
	current := -1
	col := 0
	for _, r := range s {
		idx := col * len(gradient) / width
		if idx != current {
			b.WriteString(color256(gradient[idx]))
			current = idx
		}
		b.WriteRune(r)
		col++
	}
	b.WriteString(colorReset)
	return b.String()
}

// isTerminal reports whether w is an interactive terminal (not a pipe, a
// file or a test buffer). Character devices are terminals; pipes and files
// are not. This needs no third-party package.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// printBanner writes the logo, but only for humans: when w is a terminal.
// Scripts that parse `sysmon --version` or `--help` see plain text.
// Color is skipped when NO_COLOR is set (https://no-color.org).
// It reports whether the banner was shown.
func printBanner(w io.Writer) bool {
	if !isTerminal(w) {
		return false
	}
	writeBanner(w, os.Getenv("NO_COLOR") == "")
	return true
}

// writeBanner does the actual drawing. It is separate from printBanner so
// tests can check the output without a real terminal.
func writeBanner(w io.Writer, color bool) {
	width := utf8.RuneCountInString(bannerLines[0])
	rule := strings.Repeat("━", width)

	paint := func(s string) string {
		if !color {
			return s
		}
		return paintGradient(s, width)
	}
	key, faint, reset := color256(gradient[0]), colorFaint, colorReset
	if !color {
		key, faint, reset = "", "", ""
	}

	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	info := [][2]string{
		{"version", "sysmon " + version},
		{"about", "linux system monitor · reads /proc directly"},
		{"build", runtime.Version() + " · " + runtime.GOOS + "/" + runtime.GOARCH + " · zero dependencies"},
		{"host", host},
	}

	fmt.Fprintln(w)
	for _, line := range bannerLines {
		fmt.Fprintln(w, "  "+paint(line))
	}
	fmt.Fprintln(w, "  "+paint(rule))
	for _, kv := range info {
		fmt.Fprintf(w, "  %s▸ %-8s%s %s\n", key, kv[0], reset, kv[1])
	}
	fmt.Fprintf(w, "  %s━━ run 'sysmon' for a full report · 'sysmon -w' to watch live ━━%s\n\n", faint, reset)
}
