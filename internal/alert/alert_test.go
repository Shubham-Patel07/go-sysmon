package alert

import (
	"strings"
	"testing"

	"github.com/Shubham-Patel07/go-sysmon/internal/metrics"
	"github.com/Shubham-Patel07/go-sysmon/internal/procfs"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Rule
	}{
		{"cpu>90", Rule{Metric: "cpu", Op: ">", Threshold: 90}},
		{"mem >= 80%", Rule{Metric: "mem", Op: ">=", Threshold: 80}},
		{"disk:/home>95.5", Rule{Metric: "disk", Target: "/home", Op: ">", Threshold: 95.5}},
		{"disk:/>=1", Rule{Metric: "disk", Target: "/", Op: ">=", Threshold: 1}},
		{"load1<0.5", Rule{Metric: "load1", Op: "<", Threshold: 0.5}},
		{"swap<=10", Rule{Metric: "swap", Op: "<=", Threshold: 10}},
	}
	for _, tc := range tests {
		got, err := Parse(tc.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tc.in, err)
			continue
		}
		tc.want.Raw = tc.in
		if got != tc.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{"", "gpu>90", "cpu", "cpu>", "cpu=90", "cpu>abc", "mem:/x>5", "90<cpu"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q): expected error", in)
		}
	}
	if _, err := ParseAll([]string{"cpu>1", "nope"}); err == nil {
		t.Error("ParseAll should fail on the first invalid rule")
	}
}

func TestSections(t *testing.T) {
	rules, _ := ParseAll([]string{"load5>2", "swap>1", "disk>90"})
	want := metrics.Sections{CPU: true, Memory: true, Disk: true}
	if got := Sections(rules); got != want {
		t.Errorf("Sections = %+v, want %+v", got, want)
	}
}

func TestCheck(t *testing.T) {
	snap := metrics.Snapshot{
		CPU: &metrics.CPU{
			CPUUsage:    procfs.CPUUsage{UsagePercent: 95},
			LoadAverage: procfs.LoadAvg{Load1: 3.5},
		},
		Memory: &procfs.MemInfo{UsedPercent: 50},
		Disks: []procfs.DiskUsage{
			{Mount: procfs.Mount{MountPoint: "/"}, UsedPercent: 97},
			{Mount: procfs.Mount{MountPoint: "/data"}, UsedPercent: 20},
		},
	}
	tests := []struct {
		rule     string
		subjects []string // subjects expected to fire
	}{
		{"cpu>90", []string{"cpu"}},
		{"cpu>95", nil}, // strictly greater: 95 is not > 95
		{"cpu>=95", []string{"cpu"}},
		{"mem>80", nil},
		{"mem<60", []string{"memory"}},
		{"load1>2", []string{"load1"}},
		{"disk>90", []string{"disk /"}},
		{"disk>10", []string{"disk /", "disk /data"}},
		{"disk:/data>10", []string{"disk /data"}},
		{"disk:/missing>0", nil},
		{"swap>0", nil}, // swap is 0%
	}
	for _, tc := range tests {
		r, err := Parse(tc.rule)
		if err != nil {
			t.Fatal(err)
		}
		got := Check([]Rule{r}, snap)
		var subjects []string
		for _, a := range got {
			subjects = append(subjects, a.Subject)
		}
		if strings.Join(subjects, ",") != strings.Join(tc.subjects, ",") {
			t.Errorf("%s fired for %v, want %v", tc.rule, subjects, tc.subjects)
		}
	}
}

func TestCheckMissingSectionNeverFires(t *testing.T) {
	r, _ := Parse("cpu>0")
	if got := Check([]Rule{r}, metrics.Snapshot{}); len(got) != 0 {
		t.Errorf("rule on an uncollected section fired: %+v", got)
	}
}

func TestAlertMessage(t *testing.T) {
	r, _ := Parse("cpu>90")
	a := Check([]Rule{r}, metrics.Snapshot{CPU: &metrics.CPU{CPUUsage: procfs.CPUUsage{UsagePercent: 97.25}}})
	if len(a) != 1 || a[0].Message != "cpu is 97.2% (threshold > 90%)" {
		t.Errorf("alerts = %+v", a)
	}
}
