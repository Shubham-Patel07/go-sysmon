package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

const fixtureRoot = "../../internal/procfs/testdata/proc"

// runCLI runs the program in-process and captures its output.
func runCLI(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestRunText(t *testing.T) {
	code, out, errOut := runCLI("--proc-root", fixtureRoot, "--interval", "1ms")
	if code != exitOK {
		t.Fatalf("exit %d, stderr: %s", code, errOut)
	}
	for _, want := range []string{"CPU", "MEMORY", "DISKS", "NETWORK", "PROCESSES"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing section %s", want)
		}
	}
}

func TestRunJSONSubcommand(t *testing.T) {
	// Command after the flags must work too.
	code, out, errOut := runCLI("--json", "--proc-root", fixtureRoot, "--interval", "1ms", "mem")
	if code != exitOK {
		t.Fatalf("exit %d, stderr: %s", code, errOut)
	}
	var snap map[string]any
	if err := json.Unmarshal([]byte(out), &snap); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if _, ok := snap["memory"]; !ok {
		t.Error("memory section missing")
	}
	if _, ok := snap["cpu"]; ok {
		t.Error("`mem` command should not include cpu")
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown command", []string{"gpu"}, `unknown command "gpu"`},
		{"bad sort", []string{"--sort", "name"}, "--sort must be cpu or mem"},
		{"negative top", []string{"--top", "-1"}, "--top must be 0 or more"},
		{"zero interval", []string{"--interval", "0s"}, "--interval must be positive"},
		{"extra args", []string{"cpu", "mem"}, `unexpected argument "mem"`},
		{"no procfs", []string{"--proc-root", "/definitely/missing"}, "procfs not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errOut := runCLI(tc.args...)
			if code != exitError {
				t.Errorf("exit = %d, want %d", code, exitError)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tc.want)
			}
		})
	}
}

func TestRunHelpAndVersion(t *testing.T) {
	if code, _, errOut := runCLI("--help"); code != exitOK || !strings.Contains(errOut, "Usage:") {
		t.Errorf("--help: exit %d, output %q", code, errOut)
	}
	if code, out, _ := runCLI("--version"); code != exitOK || !strings.HasPrefix(out, "sysmon ") {
		t.Errorf("--version: exit %d, output %q", code, out)
	}
}

func TestRunAlerts(t *testing.T) {
	base := []string{"--proc-root", fixtureRoot, "--interval", "1ms"}

	// The fixture's memory is 25% used.
	if code, out, _ := runCLI(append([]string{"mem", "--alert", "mem>20"}, base...)...); code != exitAlert {
		t.Errorf("mem>20: exit %d, want %d", code, exitAlert)
	} else if !strings.Contains(out, "ALERTS") || !strings.Contains(out, "memory is 25.0%") {
		t.Errorf("text output should list the alert:\n%s", out)
	}
	if code, _, _ := runCLI(append([]string{"mem", "--alert", "mem>30", "--alert", "swap>50"}, base...)...); code != exitOK {
		t.Errorf("mem>30: exit %d, want %d", code, exitOK)
	}

	// An alert on a section the command does not display: memory is
	// collected for the check but must not appear in the output.
	code, out, _ := runCLI(append([]string{"procs", "--json", "--alert", "mem >= 25"}, base...)...)
	if code != exitAlert {
		t.Fatalf("exit %d, want %d", code, exitAlert)
	}
	var snap map[string]any
	if err := json.Unmarshal([]byte(out), &snap); err != nil {
		t.Fatal(err)
	}
	if _, ok := snap["memory"]; ok {
		t.Error("memory section should be hidden for the procs command")
	}
	if alerts, _ := snap["alerts"].([]any); len(alerts) != 1 {
		t.Errorf("alerts = %v, want exactly one", snap["alerts"])
	}

	if code, _, errOut := runCLI("--alert", "gpu>1"); code != exitError || !strings.Contains(errOut, "invalid alert") {
		t.Errorf("bad rule: exit %d, stderr %q", code, errOut)
	}
}

func TestBannerOnlyOnTerminal(t *testing.T) {
	// Buffers (like pipes and files) are not terminals: no banner, so
	// scripts parsing `sysmon --version` keep working.
	var buf bytes.Buffer
	printBanner(&buf)
	if buf.Len() != 0 {
		t.Errorf("banner written to a non-terminal: %q", buf.String())
	}
	if len(bannerLines) != 6 {
		t.Errorf("banner should have 6 lines, has %d", len(bannerLines))
	}
	// Every row must be equally wide, or the letters would look skewed.
	width := utf8.RuneCountInString(bannerLines[0])
	for i, line := range bannerLines {
		if n := utf8.RuneCountInString(line); n != width {
			t.Errorf("banner row %d is %d columns wide, want %d", i, n, width)
		}
	}
}

func TestBannerColors(t *testing.T) {
	var plain, colored bytes.Buffer
	writeBanner(&plain, false)
	writeBanner(&colored, true)
	if strings.Contains(plain.String(), "\033[") {
		t.Error("NO_COLOR banner contains escape codes")
	}
	for _, n := range gradient {
		if !strings.Contains(colored.String(), color256(n)) {
			t.Errorf("colored banner is missing gradient color %d", n)
		}
	}
	if !strings.Contains(plain.String(), "sysmon "+version) {
		t.Error("banner does not show the version")
	}
}
