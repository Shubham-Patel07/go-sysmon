# 09 · Threshold alerts

**Goal:** `sysmon --alert 'cpu>90' --alert 'disk:/>95'` prints which rules were breached and
**exits with status 2**, so shell scripts, cron jobs and CI pipelines can react.

**Files:** `internal/alert/alert.go`, `internal/alert/alert_test.go`,
`internal/metrics/snapshot.go` (`Alert`, `Union`, `Only`), `internal/render/text.go`
(ALERTS section), `cmd/sysmon/main.go`, `cmd/sysmon/main_test.go`

**Commit message:** `feat(alert): add threshold alerts with exit codes`

---

## What we're building

```bash
sysmon --alert 'cpu>90'                   # exit 2 if CPU is above 90 %
sysmon --alert 'mem >= 80%' --alert 'swap>50'
sysmon --alert 'disk:/>95'                # only the root filesystem
sysmon --alert 'disk>90'                  # any disk
sysmon --alert 'load1>4'                  # raw load average, not a percentage
sysmon --count 10 --alert 'cpu>90'        # watch for 10 s; exit 2 if it ever went above
```

Always **quote** the rule. Otherwise the shell treats `>` as "redirect output to a file named
90"!

### Why exit codes matter

Every Unix program returns a number when it exits. `0` means success, and anything else means
something went wrong. The shell exposes it as `$?` and acts on it with `&&`, `||` and `if`:

```bash
sysmon --alert 'disk:/>90' > /dev/null || echo "disk almost full" | mail -s alert me@example.com

if ! sysmon --alert 'mem>95' --json > snapshot.json; then
    echo "memory critical, snapshot saved"
fi
```

A cron job that runs `sysmon --alert ...` every 5 minutes is a complete, if tiny, monitoring
system. We use status **2** (not 1) so scripts can tell "threshold breached" apart from
"sysmon itself failed".

> `go run` always exits with 1 itself when the program fails, and prints `exit status 2`.
> To see the real code, build first: `go build -o sysmon ./cmd/sysmon && ./sysmon ...; echo $?`.

## Go concepts

### Regular expressions: `regexp`

```go
var ruleRe = regexp.MustCompile(`^(cpu|mem|swap|disk|load1|load5|load15)(?::(\S+?))?(>=|<=|>|<)(\d+(?:\.\d+)?)%?$`)
m := ruleRe.FindStringSubmatch("disk:/home>95")
// m = ["disk:/home>95", "disk", "/home", ">", "95"]
```

| piece | meaning |
|-------|---------|
| `^ ... $` | match the whole string, not just part of it |
| `( ... )` | capture group: ends up in `m[1]`, `m[2]`, ... |
| `(?: ... )` | group *without* capturing |
| `(?::(\S+?))?` | optional `:target` (non-space characters, as few as possible) |
| `(>=\|<=\|>\|<)` | the two-character operators listed **first**, so `>=` isn't read as `>` |
| `\d+(?:\.\d+)?` | an integer with an optional decimal part |

- Use **backtick strings** for regexps so `\d` doesn't need escaping as `\\d`.
- `MustCompile` panics on an invalid pattern. That's fine for a package-level constant,
  because the mistake shows up the moment the program starts. Use `Compile` for patterns that
  come from users.
- Before matching, we remove all spaces with `strings.Join(strings.Fields(s), "")`, so
  `mem >= 80%` works too.

### Implementing `flag.Value` for repeatable flags

The `flag` package has no built-in "list" flag, but it accepts **any type** that implements this
interface:

```go
type Value interface {
    String() string
    Set(string) error
}
```

```go
type stringList []string
func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

flags.Var(&alertSpecs, "alert", "...")   // Set is called once per --alert
```

This is interfaces from chapter 07 again: define the right methods and your type plugs into the
standard library.

### Avoiding import cycles

Go **forbids import cycles**. `alert` imports `metrics` (it reads the Snapshot), so `metrics`
can't import `alert`. That's why the result type `metrics.Alert` lives in `metrics`, and the
logic that *produces* it lives in `alert`.

### Small helpers instead of one giant `switch`

- `measure` turns a rule into the value(s) it's about. `disk` can return several (one per
  mount), and an uncollected section returns none, so it can never fire.
- `breached` applies the operator.
- `alert` formats the message.

Each one is easy to test on its own.

### Collect more, show less

`sysmon procs --alert 'mem>90'` needs memory data that `procs` doesn't display:

```go
Sections: display.Union(alert.Sections(cfg.alerts))   // collect what's needed
...
*snap = snap.Only(display)                            // show what was asked for
```

The `checkAlerts` closure runs as the watch `hook` from chapter 08. It records alerts into the
snapshot *before* stripping the hidden sections, and sets `breached = true` (closures can
modify variables from the enclosing function).

## Run it

```bash
go test ./internal/alert -v
go build -o sysmon ./cmd/sysmon
./sysmon mem --alert 'mem>20' --proc-root internal/procfs/testdata/proc; echo "exit: $?"   # 2
./sysmon mem --alert 'mem>30' --proc-root internal/procfs/testdata/proc; echo "exit: $?"   # 0
```

## Try it yourself

1. Add a `procs` metric: `procs>500` fires when there are more than 500 processes
   (`ProcessCount`). Remember to update `Sections`.
2. Add `net:<iface>` with a rate threshold, e.g. `net:eth0>10MB` (parse the unit!).
3. In watch mode, ring the terminal bell (`\a`) the first time an alert fires.
