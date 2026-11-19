package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// bannerLines is the ASCII-art logo (figlet "standard" font). It is a slice
// of raw strings because one line contains a backtick, which cannot appear
// inside a Go raw string literal, so that line is concatenated with "`".
var bannerLines = []string{
	`  ___ _   _ ___ _ __ ___   ___  _ __  `,
	` / __| | | / __| '_ ` + "`" + ` _ \ / _ \| '_ \ `,
	` \__ \ |_| \__ \ | | | | | (_) | | | |`,
	` |___/\__, |___/_| |_| |_|\___/|_| |_|`,
	`      |___/                           `,
}

const tagline = "Linux system monitor · reads /proc directly · zero dependencies"

// ANSI escape codes for colors. 38;5;N picks color N from the 256-color
// palette; 38 is close to the Go gopher's cyan-blue.
const (
	colorLogo  = "\033[1;38;5;38m" // bold Go-blue
	colorFaint = "\033[2m"         // dim
	colorReset = "\033[0m"
)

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
func printBanner(w io.Writer) {
	if !isTerminal(w) {
		return
	}
	logo, faint, reset := colorLogo, colorFaint, colorReset
	if os.Getenv("NO_COLOR") != "" {
		logo, faint, reset = "", "", ""
	}
	fmt.Fprintf(w, "%s%s%s\n", logo, strings.Join(bannerLines, "\n"), reset)
	fmt.Fprintf(w, " %s%s · %s%s\n\n", faint, tagline, version, reset)
}
