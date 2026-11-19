# 01 · Memory stats from `/proc/meminfo`

**Goal:** write the `procfs` package's foundation (`fs.go`) and the first real metric,
memory usage, together with your first Go tests.

**Files:** `internal/procfs/fs.go`, `internal/procfs/mem.go`, `internal/procfs/mem_test.go`,
`internal/procfs/testdata/proc/meminfo`

**Commit message:** `feat(procfs): add filesystem helper and memory stats`

---

## Linux background: what is `/proc`?

`/proc` is a **pseudo-filesystem**. Its files don't exist on disk. When you read one, the
kernel generates the text right then. That's how tools like `top`, `free` and `ps` get their
numbers, and it's how `sysmon` will get them too, using nothing but file reads.

Try it on any Linux machine, or in Docker with `docker run --rm -it alpine sh`:

```bash
cat /proc/meminfo | head -5
```

```
MemTotal:        8000000 kB
MemFree:         1000000 kB
MemAvailable:    6000000 kB
Buffers:          200000 kB
Cached:          3000000 kB
```

Things to notice:
- The format is `Key:   value unit`, one entry per line.
- `kB` actually means **KiB (1024 bytes)**. This is a historical quirk.
- **"Used" memory isn't `Total - Free`.** Linux deliberately fills spare RAM with disk cache,
  so `MemFree` is always small. `MemAvailable` is the kernel's own estimate of memory that
  programs can still use, so we compute `used = MemTotal - MemAvailable`. That matches what
  `free -h` and `htop` show.

## Go concepts

### Structs and methods

A **struct** groups related fields together:

```go
type FS struct {
    Root string
}
```

A **method** is a function with a *receiver* (the `(fs FS)` part). You call it like
`myFS.MemInfo()`:

```go
func (fs FS) MemInfo() (MemInfo, error) { ... }
```

`FS` holds the root folder (`/proc` normally). Tests can create
`FS{Root: "testdata/proc"}` and feed it saved files. **This one design choice is what makes
the whole project testable on a Mac.**

### Errors are values

Go doesn't have exceptions. A function that can fail returns `error` as its last result, and
the caller checks it immediately:

```go
data, err := fs.readFile("meminfo")
if err != nil {
    return MemInfo{}, fmt.Errorf("read meminfo: %w", err)
}
```

- `fmt.Errorf("context: %w", err)` **wraps** the error. It adds context but keeps the
  original error inside it.
- `errors.Is(err, ErrNoProcfs)` checks whether a wrapped error *contains* a specific error. We
  use this in `fs.go` and in its test.
- `var ErrNoProcfs = errors.New("...")` is a **sentinel error**: a known value that callers
  can compare against.

### Reading files line by line

```go
scanner := bufio.NewScanner(bytes.NewReader(data))
for scanner.Scan() {        // moves to the next line; false at the end
    line := scanner.Text()
}
if err := scanner.Err(); err != nil { ... }
```

### Useful `strings` and `strconv` helpers

```go
key, rest, found := strings.Cut("MemTotal:   16 kB", ":") // "MemTotal", "   16 kB", true
parts := strings.Fields("   16 kB")                       // ["16", "kB"]: splits on any whitespace
n, err := strconv.ParseUint("16", 10, 64)                // string -> uint64, base 10
```

### Maps

```go
fields := make(map[string]uint64)
fields["MemTotal"] = 8192
v, ok := fields["MemAvailable"]   // ok is false if the key is missing ("comma ok" idiom)
```

A missing key returns the **zero value** (`0` for numbers), which is why `f["Buffers"]` is
safe even when that key doesn't exist.

### Small, pure functions

`mem.go` is split into three steps:

1. `MemInfo()` reads the file (I/O).
2. `parseMemInfo()` turns bytes into a map. It does no I/O, so it's easy to test.
3. `summarizeMemInfo()` does the arithmetic. It's also pure and easy to test.

Keeping the I/O separate from the logic is a habit that pays off in every later chapter.

## Code walkthrough

- `fs.go`
  - `New(root)` checks that the folder exists. On macOS `/proc` is missing, so the user gets a
    friendly `ErrNoProcfs` instead of a confusing "file not found" later.
  - `path`, `readFile`, `parseUint` and `percent` are small unexported helpers that every
    other file in the package reuses. `percent` returns 0 when the total is 0, because dividing
    by zero with floats gives `NaN`, and `NaN` can't be represented in JSON.
- `mem.go`
  - The `MemInfo` struct has `json:"..."` **tags**. Ignore them for now, because chapter 06
    explains them.
  - There's a fallback to `Free + Buffers + Cached` when `MemAvailable` is missing (kernels
    older than 3.14).

## Tests in Go

- Test files end in `_test.go` and live next to the code, in the same package.
- Test functions look like `func TestXxx(t *testing.T)`.
- `t.Errorf` reports a failure and keeps going. `t.Fatalf` reports a failure and stops that
  test.
- A folder named `testdata/` is ignored by the Go build tool, so it's the conventional place
  for fixture files.
- `t.Helper()` marks a helper function so failure messages point at the caller's line instead.

The fixture `testdata/proc/meminfo` uses round numbers so the expected results are easy to
work out by hand: used = 8,000,000 − 6,000,000 = 2,000,000 KiB, which is **25 %**.

## Run it

```bash
go test ./...                 # run every test
go test ./internal/procfs -v  # verbose: list each test
go test -run TestMemInfo ./internal/procfs   # run only matching tests
go test -cover ./...          # show the percentage of code the tests exercise
```

## Try it yourself

1. Add `ShmemBytes` (the `Shmem` key, shared memory) to `MemInfo`, and test it by adding a line
   to the fixture.
2. Break the fixture on purpose (change a number to `abc`) and read the error message you
   get. Is the context it gives useful?
3. On a Linux box, compare `free -b` with your numbers.
