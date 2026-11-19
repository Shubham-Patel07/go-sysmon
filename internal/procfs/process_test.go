package procfs

import (
	"reflect"
	"testing"
)

func TestPIDs(t *testing.T) {
	pids, err := testFS(t).PIDs()
	if err != nil {
		t.Fatal(err)
	}
	// "net" and the plain files (meminfo, stat, ...) must be ignored.
	if want := []int{1, 2, 42}; !reflect.DeepEqual(pids, want) {
		t.Errorf("PIDs = %v, want %v", pids, want)
	}
}

func TestProcesses(t *testing.T) {
	procs, err := testFS(t).Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if len(procs) != 3 {
		t.Fatalf("got %d processes, want 3", len(procs))
	}

	pid1 := procs[0]
	if pid1.Name != "systemd" || pid1.Cmdline != "/sbin/init splash" || pid1.User != "root" {
		t.Errorf("pid 1 = %+v", pid1)
	}
	if pid1.CPUTicks != 500 || pid1.RSSBytes != 12000*1024 || pid1.StartTicks != 15 {
		t.Errorf("pid 1 numbers = ticks %d rss %d start %d", pid1.CPUTicks, pid1.RSSBytes, pid1.StartTicks)
	}

	kthread := procs[1]
	if kthread.Cmdline != "[kthreadd]" || kthread.RSSBytes != 0 {
		t.Errorf("kernel thread = %+v", kthread)
	}

	app := procs[2]
	want := Process{
		PID: 42, PPID: 1, Name: "my (weird) app", Cmdline: "/usr/bin/my app --flag",
		State: "R", UID: 1000, Threads: 4, RSSBytes: 51200 * 1024,
		CPUTicks: 1500, StartTicks: 5000,
	}
	app.User = "" // depends on the machine's /etc/passwd; checked separately
	if app != want {
		t.Errorf("pid 42 =\n %+v\nwant\n %+v", app, want)
	}
	if app.StateName() != "running" {
		t.Errorf("StateName = %q", app.StateName())
	}
}

func TestProcessMissing(t *testing.T) {
	_, err := testFS(t).Process(99999)
	if !isGone(err) {
		t.Errorf("missing process should be 'gone', got %v", err)
	}
}

func TestParsePIDStatErrors(t *testing.T) {
	cases := []string{
		"",
		"1 systemd S 0",              // no parentheses
		"1 (systemd) S 0 1 1",        // too few fields
		"x (systemd) S 0 1 1 0 -1 4", // bad pid
	}
	for _, c := range cases {
		if _, err := parsePIDStat([]byte(c)); err == nil {
			t.Errorf("parsePIDStat(%q): expected error", c)
		}
	}
}

func TestUserCache(t *testing.T) {
	c := userCache{}
	if got := c.name(0); got != "root" {
		t.Errorf("uid 0 = %q, want root", got)
	}
	if got := c.name(987654); got != "987654" {
		t.Errorf("unknown uid should fall back to the number, got %q", got)
	}
	if len(c) != 2 {
		t.Errorf("cache should hold 2 entries, has %d", len(c))
	}
}
