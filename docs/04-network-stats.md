# 04 · Network statistics from `/proc/net/dev`

**Goal:** read per-interface traffic counters and compute **throughput** (bytes/second) from
two readings.

**Files:** `internal/procfs/net.go`, `net_test.go`, `testdata/proc/net/dev`

**Commit message:** `feat(procfs): add network interface statistics`

---

## Linux background

```
Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo:   50000     500    0    0    0     0          0         0    50000     500    0    0 ...
  eth0: 9876543   12345    1    3    0     0          0         0  1234567    6789    2    4 ...
```

- The first two lines are headers. Every data line is `name: 16 numbers`.
- Columns 0–7 are **receive** (rx) and columns 8–15 are **transmit** (tx). We keep bytes,
  packets, errors and dropped for each direction.
- Like CPU times, these are **cumulative counters since boot**, so throughput needs two
  readings:
  `rx_bytes_per_sec = (rx_bytes_now − rx_bytes_before) / seconds_between`.
- **A gotcha that matters:** with big counters the kernel's padding disappears and you get
  `wlan0:123456789`, with no space after the colon. Splitting on spaces would break here, so we
  split on the colon first with `strings.Cut`. The fixture includes this case on purpose.
- `lo` is the loopback interface (traffic from the machine to itself).

## Go concepts

### `time.Duration`

`time.Duration` is an `int64` count of **nanoseconds** with handy methods:

```go
d := 2 * time.Second          // constants: time.Millisecond, time.Second, time.Minute
d.Seconds()                   // 2.0 (float64)
time.Since(start)             // a Duration
```

Passing a `Duration` instead of a bare `float64` makes the units impossible to mix up.

### Arrays vs slices

```go
var v [16]uint64   // an ARRAY: fixed length, part of the type, lives on the stack
```

The column count is always 16, so a fixed array fits better than a slice.

### Matching by key with a map

Interfaces can appear, disappear or change order between readings (think VPNs or Docker
`veth` interfaces). Matching by position would pair the wrong ones, so `NetRates` builds a
`map[string]NetDev` from the previous reading and **looks each interface up by name**.

```go
before := make(map[string]NetDev, len(prev))   // second arg = capacity hint
rates := make([]NetRate, 0, len(cur))          // length 0, capacity len(cur)
```

Giving a capacity up front avoids repeated reallocation as you append.

### Embedding again

`NetRate` embeds `NetDev` and adds two rate fields, so the JSON output for an interface is
a single flat object containing both the counters and the rates.

## Code walkthrough

- `parseNetDev` skips any line without a `:` (the headers) and returns an error if a data line
  has fewer than 16 columns, which would mean the format changed. It's better to fail loudly
  than to report wrong numbers.
- `rate()` returns 0 if a counter went backwards, which happens when an interface is
  re-created or a driver resets.

## Run it

```bash
go test ./internal/procfs -v -run Net
```

On Linux, watch it live with `watch -n1 cat /proc/net/dev`, then download something large in
another terminal (for example `apt-get download` a big package) and watch the `eth0` receive
bytes climb.

## Try it yourself

1. Add `RxPacketsPerSec` and `TxPacketsPerSec`.
2. Add a helper that hides `lo` and any interface with zero traffic. Should it live in
   `procfs` or in the code that displays the data? (Think about the layering from
   `docs/README.md`.)
3. Write a test where `elapsed` is 0. What should the rate be, and does the code handle it?
