# 00 · Go basics and project setup

**Goal:** install Go, understand what a *module* and a *package* are, and create the empty
project skeleton.

**Commit message:** `chore: initialize Go module, gitignore, license`

---

## 1. Install Go

On macOS:

```bash
brew install go
go version          # should print go1.25 or newer
```

On Linux you can use the tarball from <https://go.dev/dl/> or your package manager.

The `go` command does almost everything you need, so there are no separate build tools to learn:

| Command | What it does |
|---------|--------------|
| `go run ./cmd/sysmon` | compile and run in one step |
| `go build ./...` | compile everything (`./...` means "this folder and all sub-folders") |
| `go test ./...` | run all tests |
| `go vet ./...` | find suspicious code (a built-in linter) |
| `gofmt -w .` | format all code the official way |
| `go mod tidy` | add or remove dependencies listed in `go.mod` |

## 2. Modules and packages

- A **package** is a folder of `.go` files that all start with the same `package xyz` line.
  Everything in the folder can see everything else in it.
- A **module** is a collection of packages that are versioned together. It's defined by a
  `go.mod` file at the root.
- The **module path** is the module's name. By convention it's where the code lives on GitHub,
  so other people can `go install` it:

```bash
git init -b master
go mod init github.com/Shubham-Patel07/go-sysmon
```

That creates `go.mod`:

```
module github.com/Shubham-Patel07/go-sysmon

go 1.25.1
```

A package is imported using *module path + folder*, for example
`github.com/Shubham-Patel07/go-sysmon/internal/procfs`.

### Exported vs unexported

Go has no `public` or `private` keywords. The **first letter** decides instead:

```go
func ReadMem() {}   // Capital R: exported, visible to other packages
func parseLine() {} // lower-case p: only visible inside its own package
```

### The `internal/` folder

Packages under `internal/` can only be imported by code in the **same module**. It's
the compiler's way of saying "these are implementation details, not a public library".

## 3. Project layout

This is the standard layout for a Go CLI:

```
sysmon/
├── cmd/sysmon/main.go     # package main: the program's entry point
├── internal/
│   ├── procfs/            # reads and parses /proc files
│   ├── metrics/           # turns raw readings into a Snapshot (percentages, rates)
│   ├── render/            # prints a Snapshot as tables or JSON
│   └── alert/             # threshold rules like "cpu>90"
├── docs/                  # this guide
├── go.mod
├── .gitignore
└── LICENSE
```

`cmd/<name>/` holds a `package main` with a `func main()`. That's what becomes the binary.
Keeping `main` small and putting the logic in packages makes everything testable.

## 4. A first program (warm-up)

Before building the real thing, make sure your setup works with a throwaway file:

```go
// hello.go
package main

import "fmt"

func main() {
    name := "sysmon"          // := declares AND assigns; the type (string) is inferred
    var cores int = 8         // the long form: var name type = value
    fmt.Printf("%s will monitor %d cores\n", name, cores)
}
```

```bash
go run hello.go
```

Delete it afterwards. Here are the Go syntax basics you'll see in every chapter:

```go
// if with an init statement: very common with errors
if err := doSomething(); err != nil {
    return err
}

// for is Go's only loop
for i := 0; i < 3; i++ { }
for _, item := range items { }   // _ throws away the index

// functions can return multiple values; errors are returned, not thrown
func divide(a, b float64) (float64, error) {
    if b == 0 {
        return 0, errors.New("divide by zero")
    }
    return a / b, nil
}
```

## 5. `.gitignore` and `LICENSE`

- `.gitignore` keeps build output (`/bin`, `/dist`, the `sysmon` binary) out of git.
- `LICENSE` uses MIT, a common permissive license for portfolio projects.

## Run it

```bash
go mod tidy   # nothing to do yet, but it shouldn't print any errors
git add . && git commit -m "chore: initialize Go module, gitignore, license"
```

## Try it yourself

1. Run `go help mod` and read about `go mod tidy`.
2. Change `hello.go` so it prints the number of CPUs using `runtime.NumCPU()` from the
   `runtime` package. Look it up at <https://pkg.go.dev/runtime#NumCPU>.
   Learning to read pkg.go.dev is the most useful Go skill you can have.
