# 06 · The Snapshot and JSON

**Goal:** build the `metrics` package. It takes two readings, computes every percentage and
rate, sorts processes, and packs it all into one `Snapshot` struct that turns into clean JSON.

**Files:** `internal/metrics/snapshot.go`, `internal/metrics/snapshot_test.go`

**Commit message:** `feat(metrics): aggregate snapshot with JSON tags`

---

## Why a separate package?

`procfs` answers "what does the kernel say *right now*?". `metrics` answers "what happened
*between two moments*?". Keeping them apart means:

- `procfs` stays a simple, reusable parser.
- All timing logic (waiting, remembering the previous reading) lives in one place.
- The CLI (chapter 07) only ever deals with a single `Snapshot`.

## How the Collector works

```
first Collect():   sample A ── wait Interval ── sample B ──▶ compare(A, B) ─▶ Snapshot
                   prev = B
next Collect():                                  sample C ──▶ compare(B, C) ─▶ Snapshot
                   prev = C
```

The `Collector` **remembers the previous sample**. In watch mode (chapter 08) that means each
refresh needs only one new reading, and the measurement window equals the refresh interval.

Only the counters that need a "before" are in `sample`: CPU times, network counters and
per-process CPU ticks. Memory, disks and load average are read once, at the end.

### Per-process CPU %

```
process used        Δticks_process
CPU% = ─────────────────────────────── × 100
         Δticks_total_all_cores / cores
```

We divide by the time **one core** had available, the same convention `top` uses. A process
keeping two cores busy shows **200 %**. Measuring against `/proc/stat`'s total also means we
never need to know the kernel's clock-tick rate.

Processes are matched between samples by **(PID, start time)**, not by PID alone. If PID 20
exited and a new process got PID 20, it has a different start time, so it isn't compared
against a process it has nothing to do with.

## Go concepts

### JSON with `encoding/json`

```go
data, err := json.Marshal(snapshot)              // struct -> []byte
data, err := json.MarshalIndent(snapshot, "", "  ")
err = json.Unmarshal(data, &snapshot)            // []byte -> struct
```

Only **exported** (capitalised) fields are encoded. **Struct tags** control how:

```go
type Snapshot struct {
    Timestamp time.Time       `json:"timestamp"`          // rename the key
    CPU       *CPU            `json:"cpu,omitempty"`      // leave out if nil
    Disks     []DiskUsage     `json:"disks,omitempty"`    // leave out if empty
    CPUTicks  uint64          `json:"-"`                  // never encode
}
```

- **snake_case keys** (`used_percent`) are the convention for JSON consumed by scripts and
  tools like `jq`, Python and Grafana. Go field names stay CamelCase.
- **Units in key names** (`_bytes`, `_percent`, `_per_sec`) make the output self-documenting.
- **Embedded structs are flattened.** `ProcessInfo{Process; CPUPercent}` becomes one object
  with `pid`, `name`, ... and `cpu_percent`.
- `time.Time` encodes as an RFC 3339 string: `"2026-11-19T10:15:00Z"`.

### Pointers to mean "maybe absent"

`CPU *CPU` and `Memory *procfs.MemInfo` are **pointers** so they can be `nil` ("not
collected"). With `omitempty`, a nil pointer disappears from the JSON. A plain struct value can
never be "empty" as far as `omitempty` is concerned, so it would always print.

`&mem` takes the address of a local variable. In Go that's perfectly safe, because the compiler
moves the variable to the heap if needed. (In C this would be a classic bug.)

### `context.Context` for cancellation

```go
func sleep(ctx context.Context, d time.Duration) error {
    timer := time.NewTimer(d)
    defer timer.Stop()        // defer: run this when the function returns
    select {
    case <-ctx.Done():        // someone cancelled (e.g. Ctrl+C)
        return ctx.Err()
    case <-timer.C:           // the time is up
        return nil
    }
}
```

A `context.Context` carries a *cancellation signal* through your program. Any function that
might block (waiting, network calls) should take a `ctx` as its first parameter. `select`
waits on several **channels** at once and runs whichever case is ready first. Chapter 08 covers
channels properly.

### Constructor functions

Go has no constructors. By convention, `NewCollector(...)` returns a ready-to-use
`*Collector` and fills in defaults (`SortBy = "cpu"`). It returns a **pointer** because
`Collect` modifies the collector (`c.prev = &cur`) and every caller must share that state.

### `sort.Slice` with tie-breakers

Without a final tie-breaker (`a.PID < b.PID`), processes with equal CPU % would jump around
on every refresh in watch mode.

### Testing tricks used here

- `context.WithCancel` plus an immediate `cancel()` proves that `Collect` doesn't wait an
  hour when it's been cancelled.
- `processUsage` is tested with **hand-built samples**: no files at all.
- The JSON test checks that unrequested sections really are absent.

## Run it

```bash
go test ./internal/metrics -v
```

## Try it yourself

1. Add `Uptime` (read `/proc/uptime`, whose first number is seconds since boot) to the
   Snapshot as `uptime_seconds`.
2. Write a tiny throwaway `main` that collects a Snapshot from `testdata` and prints
   `json.MarshalIndent` output. Look at the shape of the JSON.
3. What would happen to process CPU % if we matched by PID only and a PID got reused? Write
   the test first.
