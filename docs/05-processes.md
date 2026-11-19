# 05 · Per-process information

**Goal:** list every running process with its name, command line, owner, state, thread count,
memory (RSS) and raw CPU time. This is the data behind `ps` and `top`.

**Files:** `internal/procfs/process.go`, `process_test.go`, `testdata/proc/{1,2,42}/...`

**Commit message:** `feat(procfs): add per-process information`

---

## Linux background

Every process has a folder `/proc/<pid>/`. We read three files from it.

### `/proc/<pid>/stat`: one line of numbers

```
42 (my (weird) app) R 1 42 42 0 -1 4194304 500 0 0 0 1000 500 0 0 20 0 4 0 5000 ...
│        │          │ │                              │    │             │   │
1 pid    2 comm     3 4 ppid                      14 utime 15 stime   20  22 starttime
                    state                                             threads
```

- **Field 2 (the name) is in parentheses and can contain spaces and even `)`.** A program can
  name itself anything. Splitting the whole line on spaces would shift every column for
  `my (weird) app`, so we find the **last** `)` and split only what comes after it. The fixture
  for pid 42 is there to test exactly this.
- `utime` and `stime` are CPU time spent in user mode and kernel mode, in clock ticks. Like
  `/proc/stat`, they're cumulative, so CPU % needs two readings (chapter 06 does that).
- `starttime` is when the process started. PIDs get **reused** after a process exits, so
  (pid, starttime) is what identifies "the same process" across two readings.
- State letters: `R` running, `S` sleeping, `D` uninterruptible disk sleep, `Z` zombie,
  `T` stopped, `I` idle kernel thread.

The full list of fields is in `man 5 proc` (search for `/proc/pid/stat`).

### `/proc/<pid>/status`: readable "Key: value" lines

```
Name:   systemd
Uid:    0   0   0   0       ← real, effective, saved, filesystem UID
VmRSS:  12000 kB            ← Resident Set Size: RAM actually in use
```

Kernel threads (like `kthreadd`) have **no** `VmRSS` line. They use no user-space memory.

### `/proc/<pid>/cmdline`: arguments separated by NUL bytes

`/sbin/init\0splash\0` becomes `/sbin/init splash`. Kernel threads have an empty cmdline, and
`ps` shows them as `[kthreadd]`. We do the same.

### Processes vanish while you read them

A busy server starts and stops processes constantly. Between listing `/proc` and opening
`/proc/1234/stat`, process 1234 may have exited. That's **normal**, so `isGone(err)` checks for
"not exist", "permission denied" and `ESRCH` ("no such process"), and those processes are
skipped. Any other error (a parse failure) is still returned, because it means a real bug.

## Go concepts

### Listing a directory: `os.ReadDir`

```go
entries, _ := os.ReadDir("/proc")
for _, e := range entries {
    if pid, err := strconv.Atoi(e.Name()); err == nil && e.IsDir() { ... }
}
```

`strconv.Atoi` ("ASCII to int") fails for `meminfo`, `net` and so on. That's how we keep only
the numeric folders.

### Sorting

```go
sort.Ints(pids)                                   // sort a []int in place
sort.Slice(procs, func(i, j int) bool {           // custom order (used in chapter 06)
    return procs[i].RSSBytes > procs[j].RSSBytes
})
```

### Closures

```go
field := func(n int) string { return rest[n-3] }
```

`field` is a function value that *captures* `rest`. It lets the code use the field numbers from
`man proc` directly (`field(14)` = utime) instead of confusing offsets.

### `errors.Join`

`errors.Join(err1, err2, err3, err4)` returns `nil` if all of them are nil, and otherwise a
single error combining the non-nil ones. It's a tidy way to check several parses at once.

### Passing a pointer to modify a struct

```go
func parsePIDStatus(data []byte, p *Process) error { p.UID = uid }
parsePIDStatus(statusData, &p)
```

### A named map type with a method: a simple cache

```go
type userCache map[int]string
func (c userCache) name(uid int) string { ... }
```

Turning a UID into a user name means reading `/etc/passwd`. Doing that for every one of 300
processes on each refresh would be wasteful, so we remember results. Maps are reference types,
so the method can add entries even though it has a value receiver.

### `json:"-"`

The `json:"-"` tag on `CPUTicks` and `StartTicks` hides them from JSON output. They're raw
counters used internally to compute CPU %, and they mean nothing to users.

## Run it

```bash
go test ./internal/procfs -v -run 'PID|Process|User'
```

On Linux, compare with `ps -eo pid,ppid,user,stat,nlwp,rss,comm`.

## Try it yourself

1. Add `Nice` (field 19) to `Process`.
2. Add `VmSwap` from `status` as `SwapBytes`.
3. Add a `Children(pid)` helper that returns processes whose PPID equals pid. Could you print
   a tree like `pstree`?
