# go-sysmon

```
███████╗██╗   ██╗███████╗███╗   ███╗ ██████╗ ███╗   ██╗
██╔════╝╚██╗ ██╔╝██╔════╝████╗ ████║██╔═══██╗████╗  ██║
███████╗ ╚████╔╝ ███████╗██╔████╔██║██║   ██║██╔██╗ ██║
╚════██║  ╚██╔╝  ╚════██║██║╚██╔╝██║██║   ██║██║╚██╗██║
███████║   ██║   ███████║██║ ╚═╝ ██║╚██████╔╝██║ ╚████║
╚══════╝   ╚═╝   ╚══════╝╚═╝     ╚═╝ ╚═════╝ ╚═╝  ╚═══╝
```

[![CI](https://github.com/Shubham-Patel07/go-sysmon/actions/workflows/ci.yml/badge.svg)](https://github.com/Shubham-Patel07/go-sysmon/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A Linux command-line system monitor written in Go. It reports **CPU, memory, disk,
network and per-process** statistics by reading the kernel's `/proc` filesystem directly,
using **only the Go standard library**. Output is either aligned tables for humans or **JSON**
for scripts, dashboards and data pipelines.

![sysmon demo](demo.gif)

## Features

- **CPU:** total and per-core usage, plus load averages (`/proc/stat`, `/proc/loadavg`)
- **Memory:** RAM and swap, with "used" computed the same way as `free` (`/proc/meminfo`)
- **Disks:** size, used, available and inodes per real filesystem, matching `df`
  (`/proc/mounts` + `statfs(2)`)
- **Network:** per-interface throughput, totals, errors and drops (`/proc/net/dev`)
- **Processes:** top N by CPU or memory, with user, threads, RSS, state and command line
  (`/proc/<pid>/*`)
- **JSON export:** pretty JSON, or one line per refresh (NDJSON) in watch mode
- **Watch mode:** live refresh like `top`, with clean shutdown on Ctrl+C or SIGTERM
- **Threshold alerts:** `--alert 'cpu>90'` exits with status 2, ready for cron and CI
- **No dependencies:** a single static binary for amd64 and arm64

## Install

**Download a release** (Linux amd64 or arm64) from the
[Releases page](https://github.com/Shubham-Patel07/go-sysmon/releases):

```bash
tar xzf sysmon_*_linux_amd64.tar.gz && sudo mv sysmon /usr/local/bin/
```

**With Go:**

```bash
go install github.com/Shubham-Patel07/go-sysmon/cmd/sysmon@latest
```

**With Docker** (any OS; images for amd64 and arm64):

```bash
docker run --rm -it --pid=host patelshubham/sysmon
docker run --rm -it --pid=host patelshubham/sysmon procs --top 5
# the same image is also on GitHub: ghcr.io/shubham-patel07/go-sysmon
```

`--pid=host` lets sysmon see every process instead of only its own. On macOS and Windows,
Docker runs a small Linux VM, so you see that VM's stats. To build the image yourself:
`make docker-run ARGS="--top 5"`.

**Try it over SSH:** log in to a tiny demo server and get greeted by the sysmon banner:

```bash
docker run -d --name sysmon-server --hostname sysmon-server --pid=host \
  -e SSH_PASSWORD=choose-one -p 127.0.0.1:2222:22 patelshubham/sysmon-ssh
ssh -p 2222 demo@localhost
```

See [`ssh-demo/README.md`](ssh-demo/README.md) for details.

## Usage

```
sysmon [all|cpu|mem|disk|net|procs] [flags]

  --json             print JSON instead of tables (one object per line with --watch)
  --watch, -w        refresh continuously until Ctrl+C
  --count N          stop after N refreshes (implies --watch)
  --interval DUR     sampling window and refresh period (default 1s)
  --top N            processes to show, 0 = all (default 10)
  --sort cpu|mem     process sort order (default cpu)
  --alert RULE       exit 2 if RULE is breached; repeatable
  --version          print the version
```

### Examples

```bash
sysmon                                   # full report
sysmon procs --sort mem --top 5          # biggest memory users
sysmon cpu --watch --interval 2s         # live CPU view
sysmon --json | jq '.memory.used_percent'
sysmon mem --json --count 60 > mem.ndjson    # one sample per second for a minute

# Monitoring from cron: alert if the root disk is above 90% or memory above 95%
sysmon --alert 'disk:/>90' --alert 'mem>95' > /dev/null || notify-admin
```

### Alert rules

`METRIC[:TARGET] OP NUMBER[%]`. The metrics are `cpu`, `mem` and `swap` (usage %), `disk`
(usage %, optionally `disk:/mount`), and `load1`, `load5` and `load15`. The operators are
`>`, `>=`, `<` and `<=`.

| Exit status | Meaning |
|---|---|
| 0 | OK |
| 1 | error (bad flags, `/proc` unreadable) |
| 2 | at least one alert was breached |
| 130 | interrupted before the report finished |

### JSON output

```bash
sysmon --json --top 1
```

```json
{
  "timestamp": "2026-11-19T10:00:15Z",
  "hostname": "web-01",
  "interval_seconds": 1.0,
  "cpu": {
    "cores": 8,
    "usage_percent": 11.4,
    "per_core_percent": [3.0, 2.0, 2.0, 1.0, 1.0, 78.2, 1.0, 1.0],
    "load_average": { "load1": 1.2, "load5": 0.54, "load15": 0.23 }
  },
  "memory": {
    "total_bytes": 8248668160, "available_bytes": 7178903552, "used_bytes": 1069764608,
    "used_percent": 12.97, "swap_total_bytes": 1073737728, "swap_used_percent": 0, "...": "..."
  },
  "disks": [
    { "device": "/dev/sda1", "mount_point": "/", "fs_type": "ext4",
      "total_bytes": 62706434048, "used_bytes": 44345110528, "available_bytes": 15140548608,
      "used_percent": 74.55, "inodes_total": 3907584, "inodes_used": 412001 }
  ],
  "network": [
    { "interface": "eth0", "rx_bytes": 125849, "tx_bytes": 57549, "rx_errors": 0, "...": "...",
      "rx_bytes_per_sec": 533.0, "tx_bytes_per_sec": 0 }
  ],
  "process_count": 167,
  "processes": [
    { "pid": 304, "ppid": 1, "name": "dockerd", "cmdline": "/usr/local/bin/dockerd ...",
      "state": "S", "uid": 0, "user": "root", "threads": 15, "rss_bytes": 101920768,
      "cpu_percent": 5.0, "mem_percent": 1.24 }
  ]
}
```

Units are in the key names (`_bytes`, `_percent`, `_per_sec`), and sections you didn't ask for
are left out. An `alerts` array appears when `--alert` rules are breached.

## How it works

```
cmd/sysmon        flags, subcommands, watch loop, exit codes
   │
   ├── internal/metrics   samples counters twice → CPU %, bytes/s, per-process CPU %
   │      └── internal/procfs   parses /proc text files + statfs(2) (no computation over time)
   ├── internal/alert     parses and evaluates "cpu>90"-style rules
   └── internal/render    text tables (text/tabwriter) and JSON (encoding/json)
```

- **Usage needs two readings.** `/proc` exposes counters that only ever grow (CPU time,
  bytes sent). sysmon reads them, waits `--interval`, reads them again, and reports the
  difference. In watch mode the previous reading is reused, so each refresh measures exactly
  the time since the last one.
- **Per-process CPU %** follows `top`: 100 % is one full core. Processes are matched across
  readings by (PID, start time), so a reused PID is never confused with the old process.
- **Robust parsing:** handles process names containing spaces and parentheses, network
  counters that touch the colon, octal-escaped mount points, processes that exit
  mid-read, bind-mounted files and idle tunnel interfaces.

## Development

```bash
make help          # list all targets
make test          # unit tests with the race detector (run on macOS too, using fixture /proc files)
make vet lint      # go vet (host + Linux) and gofmt check
make docker-test   # run the tests on Linux
make docker-run    # build the image and run sysmon on Linux
make demo          # re-record demo.gif with vhs
```

The tests use saved `/proc` files in `internal/procfs/testdata/proc`, so they run on any OS.
CI runs them on Linux along with a smoke test of the real binary. Pushing a `v*` tag publishes
a release through GoReleaser.

## Learning guide

This project was built step by step as a way to learn Go. [`docs/`](docs/README.md) has one
chapter per commit, explaining the Go concepts and Linux internals behind each step.

## License

[MIT](LICENSE)
