package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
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
