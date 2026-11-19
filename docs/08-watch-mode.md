# 08 · Live watch mode

**Goal:** `sysmon --watch` refreshes every interval like `top`, and stops cleanly on Ctrl+C.
`--count N` stops by itself after N refreshes, like `vmstat 1 5`, which is ideal for scripts.

**Files:** `cmd/sysmon/watch.go`, `cmd/sysmon/watch_test.go`, `cmd/sysmon/main.go` (updated)

**Commit message:** `feat(cli): add live watch mode`

---

## What we're building

```bash
sysmon --watch                              # full dashboard, refreshing every second
sysmon cpu -w --interval 500ms              # fast CPU view
sysmon mem --json --count 60 > mem.ndjson   # one JSON line per second for a minute
```

## Go concepts: concurrency

Go's headline feature is **cheap concurrency**. Here are the three building blocks.

### 1. Goroutines

```go
go doSomething()   // runs doSomething concurrently; the caller doesn't wait
```

A goroutine is a function running independently. It's much lighter than an OS thread, and you
can have hundreds of thousands of them. We don't start any directly, but the standard library
starts them for us: `time.Ticker` and `signal.NotifyContext` each run a goroutine in the
background and talk to us through **channels**.

### 2. Channels

A channel is a typed pipe between goroutines:

```go
ch := make(chan int)
go func() { ch <- 42 }()   // send (blocks until someone receives)
v := <-ch                  // receive (blocks until someone sends)
```

`time.Ticker` has a channel `ticker.C` that receives the current time once every interval.

### 3. `select`: wait for whichever happens first

```go
select {
case <-ctx.Done():   // Ctrl+C was pressed
    return nil
case <-ticker.C:     // the next tick arrived
}
```

`select` blocks until **one** of its cases is ready. This is the heart of the watch loop.
Without it, you'd have to choose between sleeping (and ignoring Ctrl+C) or busy-polling
(burning CPU, in a monitoring tool of all things).

### Signals and `signal.NotifyContext`

When you press Ctrl+C, the OS sends the process **SIGINT**. `docker stop` and `systemd` send
**SIGTERM**. By default Go would just die mid-output. Instead:

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

This returns a context that gets **cancelled** when either signal arrives. Every blocking
point in our code (the `select` above, and `metrics.sleep` from chapter 06) watches
`ctx.Done()`, so the program stops promptly and exits normally.

Under the hood, `NotifyContext` is roughly:

```go
ctx, cancel := context.WithCancel(parent)
sigCh := make(chan os.Signal, 1)
signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
go func() {          // ← there's our goroutine
    <-sigCh          // wait for a signal...
    cancel()         // ...then cancel the context
}()
```

### `defer`

`defer ticker.Stop()` and `defer stop()` run when the surrounding function returns, however it
returns. Use `defer` for cleanup so you can't forget it on an early `return`.

## Design decisions

- **One code path.** A normal one-shot report is just `watch` with `count: 1`. There's less
  code and fewer bugs.
- **The ticker starts after the first snapshot.** The first `Collect` already waits one
  interval (it needs two readings). If the ticker started earlier, a tick would be waiting in
  the channel and the second refresh would fire instantly with a near-zero window.
- **The measurement window equals the refresh interval.** The Collector reuses the previous
  reading (chapter 06), so each refresh shows usage *since the last refresh*.
- **Clearing the screen:** `"\033[H\033[2J"` is an ANSI escape code (cursor to top-left, clear
  screen). It's only used for text. JSON output must stay clean for scripts.
- **NDJSON in watch mode:** one compact JSON object per line. Tools like `jq`, Python and
  `tail -f` handle line-delimited JSON easily. A single pretty-printed array would only be
  valid once the program exited.
- **Exit codes:** Ctrl+C is the *normal* way to leave watch mode, so it exits 0. Interrupting a
  one-shot report before it prints exits **130** (128 + SIGINT's number, 2), which is the shell
  convention.
- **The `hook` parameter** lets the caller look at each snapshot before it's printed. It's
  `nil` for now. Chapter 09 uses it for alerts.

### Two flag names, one variable

```go
flags.BoolVar(&cfg.watch, "watch", false, "...")
flags.BoolVar(&cfg.watch, "w", false, "...")
```

Both flags write to the same variable, which gives you a short alias for free.

## Testing time-based code

- `--count 3` with a 5 ms interval keeps the CLI test fast and predictable.
- `context.WithTimeout(ctx, 50*time.Millisecond)` simulates Ctrl+C: the test checks that
  `watch` returns `nil` and actually refreshed several times.
- Run the tests with the **race detector**, which catches unsafe sharing between goroutines:

```bash
go test -race ./...
```

## Run it

```bash
go test -race ./cmd/sysmon -v -run Watch
go run ./cmd/sysmon mem --watch --proc-root internal/procfs/testdata/proc   # Ctrl+C to stop
```

## Try it yourself

1. In watch mode, hide the cursor while running (`\033[?25l`) and show it again on exit
   (`\033[?25h`). Where should the "show" go so it *always* runs? (Hint: `defer`.)
2. Speed up collection by reading processes in a separate goroutine while CPU/net are read,
   using `sync.WaitGroup`. Measure whether it's actually faster with `time.Since`.
3. Handle `SIGWINCH` (terminal resized) by re-rendering immediately.
