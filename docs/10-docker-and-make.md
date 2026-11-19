# 10 · Docker and the Makefile: running a Linux tool from a Mac

**Goal:** build, test and run `sysmon` on **real Linux** from macOS, and wrap the common
commands in a `Makefile`.

**Files:** `Dockerfile`, `.dockerignore`, `Makefile`, plus two fixes found by running on Linux
(`internal/procfs/disk.go`, `internal/render/text.go`)

**Commit message:** `build: add Dockerfile and Makefile`

---

## Why Docker?

`sysmon` reads `/proc`, which macOS doesn't have. Docker Desktop on a Mac runs a small Linux
virtual machine, and containers run inside it with a real Linux kernel and a real `/proc`.

```bash
make docker-run                         # build the image and run `sysmon all`
make docker-run ARGS="procs --top 5"
make docker-run ARGS="--watch"          # Ctrl+C to stop
make docker-test                        # run the tests on Linux (compiles disk_linux.go!)
```

### What you see inside a container

- **CPU, memory, network, load:** the Linux VM's numbers (all of Docker Desktop).
- **Processes:** by default only the processes *inside the container*, because containers get
  their own **PID namespace**. `make docker-run` passes `--pid=host`, which shares the VM's
  process list, so you see `dockerd`, `containerd` and so on.
- **Disks:** the container's `overlay` root filesystem.

## Two bugs that only showed up on real Linux

Running in Docker for the first time revealed problems the fixtures didn't have:

1. **`/etc/hosts` was listed as a disk.** Docker bind-mounts single *files* (`/etc/hosts`,
   `/etc/resolv.conf`) into containers. `DiskUsage()` now skips mount points that aren't
   directories (`isDir`).
2. **Ten idle tunnel interfaces** (`tunl0`, `sit0`, `gre0`, ...) cluttered the network table.
   The text renderer now hides interfaces that have never carried a byte and prints how many it
   hid. **JSON still includes them**: machines want complete data, humans want signal.

That's the point of testing on the real target. Write a fixture for each bug you find (see
"Try it yourself").

## The Dockerfile: a multi-stage build

```dockerfile
FROM golang:1.25-alpine AS build        # stage 1: has the Go compiler (~300 MB)
...
RUN CGO_ENABLED=0 go build ... -o /out/sysmon ./cmd/sysmon

FROM alpine:3.22                        # stage 2: tiny runtime image (~8 MB)
COPY --from=build /out/sysmon /usr/local/bin/sysmon
ENTRYPOINT ["sysmon"]
CMD ["all"]
```

- **Multi-stage:** only the compiled binary is copied into the final image, so the compiler
  never ships.
- **Layer caching:** `go.mod` is copied and dependencies downloaded *before* copying the source.
  Editing a `.go` file then doesn't redo the download step.
- `ENTRYPOINT` + `CMD`: `docker run sysmon` runs `sysmon all`, and `docker run sysmon cpu -w`
  replaces `CMD`, so it runs `sysmon cpu -w`.
- `.dockerignore` keeps `.git`, `bin/` and so on out of the build context, which makes builds
  faster.

## Go concepts: cross-compiling

Go can build for another OS and CPU from your laptop just by setting two environment variables:

```bash
GOOS=linux GOARCH=amd64 go build ./cmd/sysmon     # Intel/AMD Linux servers
GOOS=linux GOARCH=arm64 go build ./cmd/sysmon     # ARM: Raspberry Pi, AWS Graviton, Apple Silicon VMs
```

- `CGO_ENABLED=0` disables calling C code, which gives a **static** binary that depends on
  nothing (no libc). It runs on any Linux distribution, even in an empty `scratch` image.
- `-trimpath` removes your local folder paths from the binary.
- `-ldflags "-s -w"` strips debug symbols, which makes the binary smaller.
- `-ldflags "-X main.version=v1.0.0"` **sets a string variable at link time**. That's how
  `sysmon --version` knows its version (chapter 12).

Check what you built: `file bin/sysmon-linux` → `ELF 64-bit LSB executable, ... statically
linked`.

## The Makefile

`make` runs named *targets*. Each one is a shortcut for a few commands:

```make
test: ## Run unit tests (with the race detector)
	go test -race ./...
```

- **Recipe lines must start with a TAB**, not spaces. This is the classic Makefile gotcha.
- `.PHONY` declares targets that aren't files.
- `?=` sets a default that can be overridden: `make docker-run ARGS="cpu"`.
- `$(shell ...)` runs a command. `VERSION` comes from `git describe`.
- `make help` lists every target with a `## comment`.

| target | what it does |
|--------|--------------|
| `make test` | unit tests with `-race` (works on macOS thanks to fixtures) |
| `make vet` | `go vet` for macOS **and** for Linux |
| `make lint` | fails if any file isn't `gofmt`-formatted |
| `make build-linux` | static Linux binary in `bin/` |
| `make docker-run ARGS=...` | run on real Linux |
| `make docker-test` | run the test suite on Linux |

## Run it

```bash
open -a Docker            # start Docker Desktop (macOS)
make docker-test
make docker-run ARGS="--top 5"
docker run --rm sysmon --json | jq '.memory'
docker run --rm sysmon --alert 'cpu>=0' cpu > /dev/null; echo $?    # 2
```

## Try it yourself

1. Add a test for the file bind-mount fix: create a temporary *file* with `t.TempDir()` +
   `os.WriteFile`, and check that `isDir` returns false for it and true for the directory.
2. Change the final stage to `FROM scratch`. What breaks? (Hint: user names. Where does
   `os/user` read them from?)
3. Run `docker run --rm --memory=256m sysmon mem`. Is the memory total the container limit or
   the VM total? Why? (Look up "cgroups".)
