# Learning guide: building `sysmon` from scratch

This folder is a step-by-step course. Each chapter matches **one git commit** in this
repository, so you can always compare your code with the reference:

```bash
git log --oneline               # list every step
git show <commit-hash>          # see exactly what that step changed
git checkout <commit-hash>      # jump to the code as it was after that step
git checkout main               # come back to the finished project
```

## How to use this guide

1. Make a new, empty folder (for example `~/code/sysmon-mine`).
2. Read a chapter from start to end **before** you type anything.
3. Type the code yourself. Don't copy and paste, because typing is how the syntax sticks.
4. Run the tests or commands from the chapter's "Run it" section.
5. Do the "Try it yourself" exercise.
6. Commit with the message from the chapter, then move on to the next one.

If you get stuck, compare your code with `git show <hash>` for that step, or ask Claude.

## Chapters

| # | Chapter | Go concepts | Linux concepts |
|---|---------|-------------|----------------|
| 00 | [Go basics and project setup](00-go-basics-and-setup.md) | modules, packages, `go` tool | – |
| 01 | [Memory stats](01-memory-stats.md) | structs, methods, errors, `bufio`, `strconv`, maps, tests | `/proc`, `/proc/meminfo` |
| 02 | [CPU usage](02-cpu-usage.md) | slices, pure functions, table-driven tests | `/proc/stat`, jiffies, load average |
| 03 | [Disk usage](03-disk-usage.md) | build tags, `syscall`, platform-specific files | `/proc/mounts`, `statfs(2)` |
| 04 | [Network statistics](04-network-stats.md) | `strings.Cut`, `time.Duration`, struct embedding | `/proc/net/dev` |
| 05 | [Processes](05-processes.md) | `os.ReadDir`, `sort.Slice`, caches with maps | `/proc/[pid]/stat`, `status`, `cmdline` |
| 06 | [Snapshot and JSON](06-snapshot-and-json.md) | `encoding/json`, struct tags, pointers, `context` | sampling over time |
| 07 | [CLI and table output](07-cli-and-tables.md) | `flag`, `flag.Value`, interfaces, `text/tabwriter` | exit codes |
| 08 | [Watch mode](08-watch-mode.md) | goroutines, channels, `select`, `time.Ticker`, signals | SIGINT / SIGTERM |
| 09 | [Threshold alerts](09-alerts.md) | `regexp`, custom types, `switch` | exit codes in shell scripts |
| 10 | [Docker and Makefile](10-docker-and-make.md) | cross-compiling, `CGO_ENABLED` | containers, PID namespaces |
| 11 | [GitHub Actions CI](11-ci.md) | `go vet`, `gofmt`, race detector | – |
| 12 | [Releases with GoReleaser](12-releases.md) | `-ldflags -X` | semantic versioning, tags |
| 13 | [README and demo GIF](13-readme-and-demo.md) | – | – |

## The big picture

```
            ┌──────────────────────── cmd/sysmon (main) ────────────────────────┐
 user ───▶  │ parse flags → build Collector → Collect() → check alerts → Render │ ───▶ terminal / JSON
            └───────────┬──────────────────────────────┬─────────────┬─────────┘
                        │                              │             │
              internal/metrics                  internal/alert  internal/render
           (sample twice, compute %)            (cpu>90 rules)  (tables / JSON)
                        │
               internal/procfs  ──reads──▶  /proc/meminfo, /proc/stat, /proc/mounts,
             (parse raw files)              /proc/net/dev, /proc/<pid>/{stat,status,cmdline}
```

Every arrow only points **downwards**. `procfs` knows nothing about the CLI, and `render` knows
nothing about `/proc`. This layering is what makes each piece easy to test on its own.
