# 03 · Disk usage with `/proc/mounts` and `statfs`

**Goal:** list mounted filesystems, skip the fake ones, and ask the kernel how full each real
one is. Along the way, learn how Go handles **platform-specific code**.

**Files:** `internal/procfs/disk.go`, `disk_linux.go`, `disk_other.go`, `disk_test.go`,
`testdata/proc/mounts`

**Commit message:** `feat(procfs): add disk usage via statfs`

---

## Linux background

### Step 1: what is mounted? `/proc/mounts`

```
/dev/sda1 / ext4 rw,relatime 0 0
proc /proc proc rw,nosuid,nodev,noexec,relatime 0 0
tmpfs /run tmpfs rw,nosuid,nodev 0 0
/dev/sdb1 /mnt/my\040drive ext4 rw,relatime 0 0
```

The columns are: **device, mount point, filesystem type, options, dump, pass**. Two quirks:

- **Pseudo filesystems.** Many mounts are kernel interfaces (`proc`, `sysfs`, `cgroup2`),
  RAM-backed (`tmpfs`), or read-only images (`squashfs` snaps, which always show 100 % full).
  `df` hides most of them, and so do we, using the `pseudoFS` map.
- **Escaping.** Since columns are separated by spaces, a space *inside* a path is written as
  the octal escape `\040`. `unescapeOctal` decodes it (`\011` = tab, `\134` = backslash).

### Step 2: how full is it? The `statfs(2)` system call

There's no text file for disk space. Instead you make a **system call**, a direct request to
the kernel. `statfs(path)` returns block counts:

| field | meaning |
|-------|---------|
| `Blocks` | total blocks |
| `Bfree` | free blocks (including blocks reserved for root) |
| `Bavail` | free blocks that normal users can use |
| `Frsize`/`Bsize` | bytes per block |

ext4 reserves about 5 % for root by default. That's why `df` computes
`use% = used / (used + avail)` and **not** `used / total`. We do the same, so our numbers match
`df -h`.

### Bind mounts and Docker

Inside a Docker container, `/etc/hosts`, `/etc/hostname` and `/etc/resolv.conf` are each
bind-mounted from the host disk, so the same device appears three or four times. `DiskUsage()`
keeps one entry per device (the one with the shortest mount path).

## Go concepts

### Build constraints (build tags)

`syscall.Statfs_t` has **different fields on Linux and macOS**. Code that uses the Linux
fields won't compile on a Mac. Go solves this with *build constraints*, a special comment on
the very first line of the file:

```go
//go:build linux      ← disk_linux.go: only compiled on Linux
//go:build !linux     ← disk_other.go: compiled everywhere else
```

Both files define `func statfs(path string) (fsStats, error)` with the **same signature**, so
the rest of the package doesn't care which one it gets. On a Mac, the stub returns an error,
and `DiskUsage()` skips mounts that return errors. That's why `go test ./...` still passes on
your Mac.

Go also understands a filename convention: `_linux.go` and `_darwin.go` suffixes apply the
constraint automatically. We use the explicit `//go:build` line as well, to make it obvious.

Check that the Linux version compiles without a Linux machine:

```bash
GOOS=linux go vet ./...
```

### Struct embedding

```go
type DiskUsage struct {
    Mount                    // embedded: no field name
    TotalBytes uint64
}
```

Embedding "promotes" the inner struct's fields, so you can write `d.MountPoint` directly instead
of `d.Mount.MountPoint`. In JSON (chapter 06), the embedded fields are flattened into the same
object.

### `strings.Builder`

`strings.Builder` is an efficient way to build a string piece by piece (`WriteByte`,
`WriteString`, then `String()`).

### Keep the system call thin

All the arithmetic lives in the pure function `computeDiskUsage(mount, fsStats)`. Only the
tiny `statfs` wrapper touches the OS. This lets us test the math with made-up numbers on any
machine.

### Errors: skip or fail?

`Mounts()` failing means we can't do anything, so it returns the error. A *single* mount
failing (permission denied, or a dead network share) shouldn't break the whole report, so it's
skipped. Deciding which errors are fatal and which can be skipped is a big part of writing
real tools.

## Run it

```bash
go test ./internal/procfs -v -run 'Mount|Disk|Unescape'
GOOS=linux go build ./...      # cross-compile check
```

On Linux, compare with `df -h -x tmpfs -x squashfs -x devtmpfs`.

## Try it yourself

1. Add `InodesUsedPercent`. Running out of inodes ("No space left on device" while `df` shows
   free space) is a classic production incident.
2. Add a `--all-fs` idea: an `IncludePseudo bool` option that disables the pseudo filter.
3. `Blocks - BlocksFree` uses **unsigned** integers. What would `uint64(1) - uint64(2)` be?
   (Try it in a test.) Add a guard to `computeDiskUsage` for a filesystem that reports
   `BlocksFree > Blocks`, plus a test case for it.
