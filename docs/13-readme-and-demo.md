# 13 · README and demo GIF: presenting the project

**Goal:** make the repository explain itself in 30 seconds, to a recruiter, an interviewer or
another developer, and record a demo GIF.

**Files:** `README.md`, `demo.tape`, `demo.gif`

**Commit message:** `docs: add README with usage, sample JSON, demo tape`

---

## What a good README answers, in order

1. **What is it?** One sentence, right under the title.
2. **Does it work?** CI badge, and a demo GIF *above the fold*.
3. **Why is it interesting?** A feature list with *specifics* ("reads `/proc` directly,
   standard library only"), not adjectives.
4. **How do I use it?** Install, usage and copy-pasteable examples.
5. **How does it work?** A short architecture section. This is where you show engineering
   judgement.
6. **How do I develop it?** `make` targets and how the tests work.

A reader skims top to bottom and stops when they're satisfied, so put the strongest things
first.

## Recording the GIF with vhs

[vhs](https://github.com/charmbracelet/vhs) records a terminal session from a **script** (a
"tape"), so the GIF is reproducible. If you change the output, just re-run it.

```
Output demo.gif
Set FontSize 14
Set Width 1280
Set Theme "Catppuccin Mocha"

Hide                                   # setup the viewer shouldn't see
Type "alias sysmon=$PWD/bin/sysmon-linux && clear"
Enter
Show

Type "sysmon --top 5"
Enter
Sleep 4s
...
Type "sysmon --watch --top 5"
Enter
Sleep 6s
Ctrl+C
```

On a Mac, sysmon can't run natively, so `make demo` does two things:

1. `make build-linux` cross-compiles a Linux binary into `bin/`.
2. It runs vhs's **official Docker image** (Linux, with Chromium and ffmpeg inside), with the
   repository mounted at `/vhs`.

```bash
open -a Docker
make demo          # writes demo.gif
```

Alternatively, `brew install vhs` and run `vhs demo.tape` on a Linux machine.

Tips for a good demo:
- Keep it **under 30 seconds** and show the 3–4 best features: the dashboard, JSON, alerts with
  their exit code, and watch mode.
- Use `--top 5` so everything fits on one screen.
- `Sleep` long enough after each command for a viewer to read the output.

## Putting it on GitHub

```bash
gh repo create go-sysmon --public --source=. --remote=origin --push
```

Or create an empty repo named `go-sysmon` on github.com, then:

```bash
git remote add origin https://github.com/Shubham-Patel07/go-sysmon.git
git push -u origin master
```

Then:

1. Check the **Actions** tab. CI should go green.
2. Add a description and topics on the repo page (`go`, `linux`, `cli`, `monitoring`,
   `procfs`).
3. Make the first release with `git tag -a v1.0.0 -m "v1.0.0" && git push origin v1.0.0`.

## Talking about it in an interview

Be ready to explain:

- **Why read `/proc` instead of using a library?** To understand where the numbers come from,
  with zero dependencies and a small static binary.
- **How is CPU % computed?** As the difference between two readings of cumulative jiffies.
  Explain why a single reading is useless.
- **One parsing edge case:** process names containing `)`, octal escapes in `/proc/mounts`, or
  `wlan0:123` with no space.
- **How do you test code that reads `/proc` on a Mac?** The `FS{Root}` abstraction plus
  fixture files, build tags for `statfs`, and CI on real Linux.
- **How does watch mode shut down cleanly?** `signal.NotifyContext`, plus `select` over
  `ctx.Done()` and `ticker.C`.
- **What would you add next?** A Prometheus `/metrics` endpoint, cgroup-aware memory limits for
  containers, or per-disk I/O rates from `/proc/diskstats`.

## Try it yourself

1. Add a "Comparison" section to the README: how does sysmon differ from `top`, `htop` and
   `df`? (Hint: JSON output and scriptable alerts.)
2. Record a second, shorter GIF focused only on `--json | jq` for the JSON section.
3. Implement one "what next" item and ship it as `v1.1.0`. Notice the minor version bump
   (chapter 12).
