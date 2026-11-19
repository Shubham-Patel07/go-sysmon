# 02 · CPU usage from `/proc/stat`

**Goal:** read CPU time counters and turn **two readings** into a usage percentage, overall
and per core. Also read the load average.

**Files:** `internal/procfs/cpu.go`, `internal/procfs/cpu_test.go`,
`testdata/proc/stat`, `testdata/proc/loadavg`

**Commit message:** `feat(procfs): add CPU usage from /proc/stat`

---

## Linux background

### `/proc/stat`

```
cpu  4705 356 584 3699176 23060 0 277 0 0 0
cpu0 1393 280 290 1846514 11483 0 186 0 0 0
cpu1 3312  76 294 1852662 11577 0  91 0 0 0
intr 123456 ...
ctxt 987654
```

- The `cpu` line is **all cores added together**. Each `cpuN` line is one core.
- The columns are *cumulative time since boot*, in clock ticks ("jiffies", normally
  1/100 s): `user nice system idle iowait irq softirq steal guest guest_nice`.

### Why you need two readings

These numbers only ever **grow**. A single reading tells you "this CPU has been busy for 3
hours since boot", which isn't what you want. To get "how busy is it **right now**", you read
twice, a short time apart, and compare the *differences*:

```
reading A (t=0s):  busy = 5000   idle = 95000
reading B (t=1s):  busy = 5060   idle = 95100
                   Δbusy = 60    Δidle = 40     Δtotal = 100
usage = Δbusy / Δtotal = 60 %
```

In code: `usage = (Δtotal − Δidle) / Δtotal × 100`, where idle = `idle + iowait`.

This "sample, wait, sample again, look at the difference" pattern comes back for network
rates (chapter 04) and per-process CPU (chapter 05). The waiting part lives in the `metrics`
package (chapter 06). `procfs` only provides the readings and the math.

> **Guest time:** `guest` and `guest_nice` are *already counted inside* `user` and `nice`, so
> `Total()` leaves them out on purpose. Adding them would count them twice.

### `/proc/loadavg`

```
0.52 0.48 0.40 2/123 4567
```

These are the 1-, 5- and 15-minute **load averages**: the average number of processes that
were running or waiting for a CPU. On a 4-core machine, a load of 4.0 means "fully loaded".

## Go concepts

### Slices

A slice is Go's growable list:

```go
var perCPU []CPUTimes                 // nil slice, length 0
perCPU = append(perCPU, times)        // append returns the (possibly new) slice
make([]float64, n)                    // a slice of n zeros
len(perCPU)
for i := range perCPU { }             // iterate over the indexes only
```

### Methods on value types

```go
func (t CPUTimes) Total() uint64 { ... }
```

The receiver is a *copy* of the struct, which is fine because we only read from it. You'd use a
pointer receiver (`func (t *CPUTimes)`) when the method needs to modify the struct.

### Pointers

`parseCPUTimes` uses a slice of **pointers** to fill eight struct fields with one loop:

```go
targets := []*uint64{&t.User, &t.Nice, ...}  // &x = "address of x"
*target = v                                   // *p = "write into what p points to"
```

### `fmt.Sscan`

`fmt.Sscan(str, &a, &b, &c)` reads space-separated values into variables. It's handy for
simple formats like `/proc/loadavg`.

### Table-driven tests and subtests

This is the standard Go testing pattern: a slice of anonymous structs, with one row per case:

```go
tests := []struct {
    name string
    cur  CPUTimes
    want float64
}{
    {"fully busy", CPUTimes{User: 200, ...}, 100},
    {"fully idle", ...},
}
for _, tc := range tests {
    t.Run(tc.name, func(t *testing.T) { ... })   // each row becomes a named subtest
}
```

Run a single row with `go test -run 'TestUsagePercent/half_busy' ./internal/procfs`. Spaces
in subtest names become underscores.

### Comparing structs

Structs whose fields are all comparable can be compared with `==`:
`if l != (LoadAvg{Load1: 0.52, ...})`.

## Code walkthrough

- `parseCPUStat` skips every line that doesn't start with `cpu`, and returns an error if the
  aggregate line is missing.
- `UsagePercent` guards against counters going *backwards* (CPU hot-plug, or a counter
  wrapping around) by returning 0 instead of a negative or huge number.
- `CPUUsageBetween` builds the JSON-ready `CPUUsage` result.

## Run it

```bash
go test ./internal/procfs -v -run CPU
```

On Linux, you can watch the raw counters move:

```bash
head -1 /proc/stat; sleep 1; head -1 /proc/stat
```

## Try it yourself

1. Work out the expected usage for `prev = {User:0, Idle:0}`, `cur = {User:30, System:10,
   Idle:60}` by hand, then add it as a new row in `TestUsagePercent`.
2. Add `IOWaitPercent` to `CPUUsage` (Δiowait / Δtotal). High iowait means the disk is the
   bottleneck.
3. Read the `procs_running` line from `/proc/stat` and expose it.
