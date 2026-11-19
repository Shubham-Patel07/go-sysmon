package procfs

import "testing"

func TestCPUStat(t *testing.T) {
	stat, err := testFS(t).CPUStat()
	if err != nil {
		t.Fatalf("CPUStat: %v", err)
	}
	if got := len(stat.PerCPU); got != 2 {
		t.Fatalf("PerCPU has %d entries, want 2", got)
	}
	if stat.Total.User != 4000 || stat.Total.IOWait != 1000 {
		t.Errorf("Total = %+v", stat.Total)
	}
	if stat.Total.Total() != 10000 {
		t.Errorf("Total() = %d, want 10000", stat.Total.Total())
	}
}

// A table-driven test: each row is one scenario. Adding a case is one line.
func TestUsagePercent(t *testing.T) {
	base := CPUTimes{User: 100, System: 100, Idle: 800}

	tests := []struct {
		name string
		cur  CPUTimes
		want float64
	}{
		{"fully busy", CPUTimes{User: 200, System: 100, Idle: 800}, 100},
		{"fully idle", CPUTimes{User: 100, System: 100, Idle: 900}, 0},
		{"half busy", CPUTimes{User: 150, System: 100, Idle: 850}, 50},
		{"iowait counts as idle", CPUTimes{User: 125, System: 100, Idle: 850, IOWait: 25}, 25},
		{"no time passed", base, 0},
		{"counter went backwards", CPUTimes{User: 10}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := UsagePercent(base, tc.cur); !approx(got, tc.want) {
				t.Errorf("got %.2f, want %.2f", got, tc.want)
			}
		})
	}
}

func TestCPUUsageBetween(t *testing.T) {
	prev := CPUStat{
		Total:  CPUTimes{User: 0, Idle: 0},
		PerCPU: []CPUTimes{{}, {}},
	}
	cur := CPUStat{
		Total:  CPUTimes{User: 100, Idle: 100},       // 50% overall
		PerCPU: []CPUTimes{{User: 100}, {Idle: 100}}, // core0 busy, core1 idle
	}
	u := CPUUsageBetween(prev, cur)
	if u.Cores != 2 || !approx(u.UsagePercent, 50) {
		t.Errorf("usage = %+v", u)
	}
	if !approx(u.PerCorePercent[0], 100) || !approx(u.PerCorePercent[1], 0) {
		t.Errorf("per core = %v", u.PerCorePercent)
	}
}

func TestParseCPUStatErrors(t *testing.T) {
	cases := map[string]string{
		"no aggregate line": "cpu0 1 2 3 4\n",
		"too few columns":   "cpu 1 2\n",
		"not a number":      "cpu 1 2 x 4\n",
	}
	for name, input := range cases {
		if _, err := parseCPUStat([]byte(input)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLoadAvg(t *testing.T) {
	l, err := testFS(t).LoadAvg()
	if err != nil {
		t.Fatalf("LoadAvg: %v", err)
	}
	if l != (LoadAvg{Load1: 0.52, Load5: 0.48, Load15: 0.40}) {
		t.Errorf("LoadAvg = %+v", l)
	}
}
