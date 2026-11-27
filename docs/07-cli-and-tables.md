# 07 · The CLI and table output

**Goal:** turn the packages into a real command (`sysmon cpu --json`), with aligned tables
for humans and JSON for machines.

**Files:** `cmd/sysmon/main.go`, `cmd/sysmon/main_test.go`, `internal/render/render.go`,
`internal/render/text.go`, `internal/render/render_test.go`

**Commit message:** `feat(cli): add subcommands, flags and table output`

---

## What we're building

```bash
sysmon                         # everything, as tables
sysmon cpu                     # just CPU
sysmon procs --sort mem --top 5
sysmon --json | jq '.memory.used_percent'
sysmon mem --json              # the command can go before or after the flags
```

## Go concepts

### Interfaces: one shape, many implementations

```go
type Renderer interface {
    Render(w io.Writer, s metrics.Snapshot) error
}
```

Any type with a matching `Render` method **automatically** satisfies `Renderer`. There's no
`implements` keyword. `render.Text{}` and `render.JSON{}` both do, so `main` picks one once:

```go
var renderer render.Renderer = render.Text{}
if cfg.jsonOut {
    renderer = render.JSON{}
}
renderer.Render(stdout, snap)    // main never cares which one it got
```

Adding a CSV or Prometheus format later means writing one new type, with no changes to `main`'s
logic.

### `io.Writer`: write anywhere

`Render` writes to an `io.Writer` (anything with a `Write([]byte)` method) instead of printing
straight to the screen. In production that's `os.Stdout`. In tests it's a `bytes.Buffer`, so we
can inspect the output. `run(args, stdout, stderr)` takes writers for the same reason.

### Making `main` testable

```go
func main() {
    os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
```

`main` does nothing but call `run`. `run` returns an **exit code** instead of calling `os.Exit`,
because `os.Exit` would kill the test process. `main_test.go` then runs the whole CLI
in-process, using the fixture `/proc` via the hidden `--proc-root` flag.

### The `flag` package

```go
flags := flag.NewFlagSet("sysmon", flag.ContinueOnError)  // return errors instead of exiting
flags.BoolVar(&cfg.jsonOut, "json", false, "print JSON")
flags.DurationVar(&cfg.interval, "interval", time.Second, "...")  // parses "500ms", "2s", "1m"
flags.Parse(args)
flags.Args()   // whatever was left over (not a flag)
```

- Go accepts both `-json` and `--json`.
- `flag.ErrHelp` is returned for `-h` or `--help`. We treat it as success (exit 0).
- **The command-position trick:** `flag` stops at the first non-flag word, so `sysmon cpu
  --json` would leave `--json` unparsed. We pull a leading command off before parsing, and
  also accept one left-over word after parsing.

### Exit codes

| code | meaning |
|------|---------|
| 0 | success |
| 1 | bad usage, or `/proc` couldn't be read |
| 2 | (chapter 09) an alert threshold was breached |

Errors go to **stderr** and data goes to **stdout**. That way
`sysmon --json > out.json` never mixes an error message into your JSON file.

### Validation up front

Check every flag *before* doing any work, and give a message that says what's allowed:
`--sort must be cpu or mem, not "name"`.

### `text/tabwriter`: aligned columns

```go
tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)   // minwidth, tabwidth, padding=2, pad with spaces
fmt.Fprintln(tw, "PID\tUSER\tCOMMAND")
fmt.Fprintf(tw, "%d\t%s\t%s\n", p.PID, p.User, p.Cmdline)
tw.Flush()   // nothing appears until Flush: it must see every row to know the widths
```

### Formatting verbs used

| verb | example | output |
|------|---------|--------|
| `%d` | `%d`, 42 | `42` |
| `%5.1f` | width 5, 1 decimal | `  37.5` |
| `%-3d` | left-aligned width 3 | `1  ` |
| `%s` | string | |
| `%q` | quoted string | `"gpu"` |
| `%%` | a literal percent sign | `%` |
| `%+v` | struct with field names (great for debugging) | `{PID:1 Name:init}` |

### Runes vs bytes

Go strings are UTF-8 bytes. `"█"` is 3 bytes but 1 character. `truncate` converts to `[]rune`
(Unicode characters) before cutting, so it never splits a character in half.

### Go time formatting

Go formats dates using a *reference time*, `Mon Jan 2 15:04:05 MST 2006` (1 2 3 4 5 6 7), not
`%Y-%m-%d`:

```go
t.Format("2006-01-02 15:04:05 MST")
```

The JSON keeps timestamps in UTC (the best choice for machines). The table shows local time.

### `HumanBytes`

`HumanBytes` divides by 1024 until the number is small and picks the unit from the string
`"KMGTPE"`. Indexing a string gives a byte, which `%c` prints as a character.


### Bonus: the ASCII banner (`cmd/sysmon/banner.go`)

`sysmon --help` and `sysmon --version` show a big gradient logo, like oh-my-zsh does, but
**only when a human is looking**:

```go
func isTerminal(w io.Writer) bool {
    f, ok := w.(*os.File)                 // type assertion: is this writer actually a file?
    if !ok {
        return false                      // a bytes.Buffer in tests, for example
    }
    info, err := f.Stat()
    return err == nil && info.Mode()&os.ModeCharDevice != 0   // terminals are character devices
}
```

- **Type assertion:** `w.(*os.File)` asks "is the value inside this interface an `*os.File`?".
  The `ok` form never panics.
- **Why check at all?** `sysmon --version | cut -d' ' -f2` or a CI log must get plain text.
  Decoration is for terminals only. Pipes and files aren't character devices, so they get no
  banner.
- **Building the logo:** each letter is a `[]string` of 6 rows (the figlet "ANSI Shadow"
  style). `joinGlyphs` glues the letters side by side, row by row, so changing the word only
  means changing the list of letters.
- **Runes, not bytes:** characters like `█` and `╗` take 3 bytes each in UTF-8. To count
  *columns* we range over the string (which yields runes) and use
  `utf8.RuneCountInString`, never `len(s)`, which counts bytes.
- **The gradient:** `gradient` lists 256-color numbers from neon cyan to pink.
  `paintGradient` maps each column to a color with `col * len(gradient) / width` and only
  writes a new escape code when the color changes.
- **The info panel** uses `runtime.Version()`, `runtime.GOOS/GOARCH` and `os.Hostname()`, so
  it needs no `/proc` and works on any OS.
- **Colors** are ANSI escape codes (`\033[1;38;5;51m` = bold, color 51 from the 256-color
  palette). We respect the [`NO_COLOR`](https://no-color.org) convention.
- **Testing:** the drawing lives in `writeBanner(w, color bool)`, separate from the terminal
  check, so tests can check the colored and plain versions with a `bytes.Buffer`.

## Run it

```bash
go test ./...
go run ./cmd/sysmon --proc-root internal/procfs/testdata/proc --interval 10ms
go run ./cmd/sysmon procs --json --top 1 --proc-root internal/procfs/testdata/proc
go run ./cmd/sysmon        # on macOS: a friendly "procfs not found" error, exit 1
```

## Try it yourself

1. Add a `--no-header` flag that skips the `sysmon · host · ...` line.
2. Add a `render.CSV` type for the process list (`encoding/csv`) and a `--csv` flag. Notice
   how little of `main.go` changes.
3. Make the CPU% column in the process table show `!` after values over 90.
