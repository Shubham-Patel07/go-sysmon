package procfs

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/user"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// Process is a point-in-time view of one process, built from three files:
// /proc/<pid>/stat, /proc/<pid>/status and /proc/<pid>/cmdline.
type Process struct {
	PID      int    `json:"pid"`
	PPID     int    `json:"ppid"`
	Name     string `json:"name"`
	Cmdline  string `json:"cmdline"`
	State    string `json:"state"`
	UID      int    `json:"uid"`
	User     string `json:"user"`
	Threads  int    `json:"threads"`
	RSSBytes uint64 `json:"rss_bytes"`

	// CPUTicks is user+system CPU time consumed so far, in clock ticks.
	// StartTicks is when the process started (ticks after boot); together
	// with PID it identifies a process even if the PID number gets reused.
	// The `json:"-"` tag keeps these raw counters out of the JSON output.
	CPUTicks   uint64 `json:"-"`
	StartTicks uint64 `json:"-"`
}

// stateNames translates the one-letter state code from /proc/<pid>/stat.
var stateNames = map[string]string{
	"R": "running", "S": "sleeping", "D": "disk-sleep", "Z": "zombie",
	"T": "stopped", "t": "tracing-stop", "X": "dead", "I": "idle",
}

// StateName returns a human-readable name for the process state.
func (p Process) StateName() string {
	if name, ok := stateNames[p.State]; ok {
		return name
	}
	return p.State
}

// PIDs lists the numeric directories in /proc — one per running process.
func (fs FS) PIDs() ([]int, error) {
	entries, err := os.ReadDir(fs.Root)
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
		}
	}
	sort.Ints(pids)
	return pids, nil
}

// Processes reads every process. Processes that exit while we are reading
// them, or that we are not allowed to inspect, are skipped silently: on a
// busy machine that is normal, not an error.
func (fs FS) Processes() ([]Process, error) {
	pids, err := fs.PIDs()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	users := userCache{}
	procs := make([]Process, 0, len(pids))
	for _, pid := range pids {
		p, err := fs.Process(pid)
		if err != nil {
			if isGone(err) {
				continue
			}
			return nil, err
		}
		p.User = users.name(p.UID)
		procs = append(procs, p)
	}
	return procs, nil
}

// isGone reports errors that mean "the process vanished or is off-limits".
func isGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, os.ErrPermission) ||
		errors.Is(err, syscall.ESRCH)
}

// Process reads a single process. The User field is left empty; Processes
// fills it in (looking up user names is comparatively slow, so it is cached).
func (fs FS) Process(pid int) (Process, error) {
	dir := strconv.Itoa(pid)

	statData, err := fs.readFile(dir, "stat")
	if err != nil {
		return Process{}, err
	}
	p, err := parsePIDStat(statData)
	if err != nil {
		return Process{}, fmt.Errorf("pid %d: %w", pid, err)
	}

	statusData, err := fs.readFile(dir, "status")
	if err != nil {
		return Process{}, err
	}
	if err := parsePIDStatus(statusData, &p); err != nil {
		return Process{}, fmt.Errorf("pid %d: %w", pid, err)
	}

	cmdline, err := fs.readFile(dir, "cmdline")
	if err != nil {
		return Process{}, err
	}
	p.Cmdline = formatCmdline(cmdline, p.Name)
	return p, nil
}

// parsePIDStat parses /proc/<pid>/stat, a single line such as
//
//	42 (my (weird) app) R 1 42 42 0 -1 4194304 500 0 0 0 1000 500 0 0 20 0 4 0 5000 ...
//
// The process name (field 2) is in parentheses and may itself contain spaces
// and parentheses, so we locate the LAST ')' and split the rest on spaces.
func parsePIDStat(data []byte) (Process, error) {
	s := string(data)
	open := strings.IndexByte(s, '(')
	closing := strings.LastIndexByte(s, ')')
	if open < 0 || closing < open {
		return Process{}, fmt.Errorf("stat: malformed line %q", s)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(s[:open]))
	if err != nil {
		return Process{}, fmt.Errorf("stat pid: %w", err)
	}

	// rest[0] is field 3 (state), so field N is rest[N-3].
	rest := strings.Fields(s[closing+1:])
	if len(rest) < 20 {
		return Process{}, fmt.Errorf("stat: expected at least 22 fields, got %d", len(rest)+2)
	}
	field := func(n int) string { return rest[n-3] }

	p := Process{PID: pid, Name: s[open+1 : closing], State: field(3)}
	if p.PPID, err = strconv.Atoi(field(4)); err != nil {
		return Process{}, fmt.Errorf("stat ppid: %w", err)
	}
	utime, err1 := parseUint(field(14))
	stime, err2 := parseUint(field(15))
	threads, err3 := strconv.Atoi(field(20))
	start, err4 := parseUint(field(22))
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		return Process{}, fmt.Errorf("stat: %w", err)
	}
	p.CPUTicks = utime + stime
	p.Threads = threads
	p.StartTicks = start
	return p, nil
}

// parsePIDStatus fills UID and RSS from /proc/<pid>/status ("Key:\tvalue" lines).
func parsePIDStatus(data []byte, p *Process) error {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, value, found := strings.Cut(scanner.Text(), ":")
		if !found {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		switch key {
		case "Uid":
			// Four columns: real, effective, saved, filesystem. "Who owns
			// this process" is the real UID.
			uid, err := strconv.Atoi(fields[0])
			if err != nil {
				return fmt.Errorf("status Uid: %w", err)
			}
			p.UID = uid
		case "VmRSS":
			// Resident Set Size: RAM actually in use. Kernel threads have no
			// VmRSS line, so RSSBytes stays 0 for them.
			kb, err := parseUint(fields[0])
			if err != nil {
				return fmt.Errorf("status VmRSS: %w", err)
			}
			p.RSSBytes = kb * 1024
		}
	}
	return scanner.Err()
}

// formatCmdline turns the NUL-separated argument list into a readable string.
// Kernel threads have an empty cmdline; like ps, show them as [name].
func formatCmdline(raw []byte, name string) string {
	raw = bytes.TrimRight(raw, "\x00")
	if len(raw) == 0 {
		return "[" + name + "]"
	}
	return string(bytes.ReplaceAll(raw, []byte{0}, []byte{' '}))
}

// userCache remembers UID -> user name lookups. Without it we would parse
// /etc/passwd once per process, hundreds of times per refresh.
type userCache map[int]string

func (c userCache) name(uid int) string {
	if name, ok := c[uid]; ok {
		return name
	}
	name := strconv.Itoa(uid) // fallback when the UID has no passwd entry
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	c[uid] = name
	return name
}
