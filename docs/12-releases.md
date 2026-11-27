# 12 · Releases with GoReleaser

**Goal:** pushing a git tag like `v1.0.0` automatically builds Linux binaries for amd64 and
arm64, packages them, writes a changelog and publishes a **GitHub Release** that anyone can
download, with no Go installation needed.

**Files:** `.goreleaser.yaml`, `.github/workflows/release.yml`

**Commit message:** `build: add goreleaser release workflow`

---

## How a release happens

```bash
git tag -a v1.0.0 -m "First release"
git push origin v1.0.0
```

1. The tag push triggers `release.yml` (`on: push: tags: ["v*"]`).
2. GoReleaser runs `go test`, then cross-compiles `linux/amd64` and `linux/arm64`.
3. It creates `sysmon_1.0.0_linux_amd64.tar.gz` and friends, plus `checksums.txt`.
4. It builds a changelog from your commit messages, grouped into Features and Bug fixes. This is
   where the **Conventional Commit** prefixes (`feat:`, `fix:`) pay off.
5. It publishes everything as a GitHub Release.

Users then install with:

```bash
curl -sL https://github.com/Shubham-Patel07/go-sysmon/releases/latest/download/sysmon_1.0.0_linux_amd64.tar.gz | tar xz
sudo mv sysmon /usr/local/bin/
sysmon --version     # sysmon 1.0.0
```

Or, with Go installed: `go install github.com/Shubham-Patel07/go-sysmon/cmd/sysmon@latest`.

## Semantic versioning

Versions look like `vMAJOR.MINOR.PATCH`:

| bump | when | example |
|------|------|---------|
| PATCH | bug fix, nothing new | `v1.0.0` → `v1.0.1` |
| MINOR | new feature, old usage still works | `v1.0.1` → `v1.1.0` (added `--csv`) |
| MAJOR | breaking change | `v1.1.0` → `v2.0.0` (renamed JSON keys) |

**Your JSON keys are a public API.** Scripts and dashboards depend on them. Renaming
`used_percent` is a breaking change and needs a major version.

## Go concepts: `-ldflags -X`

```go
var version = "dev"     // in main.go
```

```yaml
ldflags:
  - -s -w -X main.version={{ .Version }}
```

`-X importpath.name=value` makes the **linker** overwrite a package-level `string` variable
when the binary is built. That's how one source file prints `dev` during development and
`1.0.0` in a release. The Makefile and Dockerfile use the same trick with `git describe`.

## The config, line by line

- `before.hooks` runs the tests before building, so a release never ships failing code.
- `builds`: `CGO_ENABLED=0` gives static binaries. `goos: [linux]`, because there's no point
  shipping a macOS binary of a `/proc` tool.
- `archives` sets the archive format and naming, and bundles the README and LICENSE.
- `checksum` creates `checksums.txt` so users can verify downloads
  (`sha256sum -c checksums.txt`).
- `changelog.groups` sorts commits into sections using regular expressions (chapter 09!).

### Workflow permissions

`permissions: contents: write` is required to create a release. `GITHUB_TOKEN` is created
automatically for each run, so you don't need to add any secrets. `fetch-depth: 0` clones the full
history so GoReleaser can compare against the previous tag.

## Docker images

The same tag push also publishes two Docker images, built by the `docker` job in
`release.yml`:

| Image | Docker Hub | GitHub (ghcr.io) |
|---|---|---|
| The CLI | `patelshubham/sysmon` | `ghcr.io/shubham-patel07/go-sysmon` |
| SSH demo | `patelshubham/sysmon-ssh` | `ghcr.io/shubham-patel07/go-sysmon-ssh` |

Each gets the tags `1.2.3`, `1.2` and `latest`, made from the git tag by
`docker/metadata-action`.

**Multi-arch images.** One image name can hold builds for several CPU types. Docker pulls the
one matching the machine: amd64 on most servers, arm64 on Apple Silicon or a Raspberry Pi.
`platforms: linux/amd64,linux/arm64` builds both.

**Cross-compiling instead of emulating.** In the Dockerfiles, the build stage starts with
`FROM --platform=$BUILDPLATFORM golang...`. The compiler runs natively on the build machine,
and `GOOS=$TARGETOS GOARCH=$TARGETARCH` tells Go which platform to build for. Go can build for
any OS/CPU from any other, so no emulation is needed. QEMU (a CPU emulator) is only used for the
`apk add` step of the SSH image, which runs inside the arm64 image.

**Secrets.** Docker Hub needs a login. In the GitHub repo, go to Settings → Secrets and
variables → Actions and add:
- a **variable** `DOCKERHUB_USERNAME` (not secret, it's in the image name);
- a **secret** `DOCKERHUB_TOKEN`, an access token from Docker Hub (Account settings →
  Personal access tokens, Read & Write). Never use your password here: a token can be
  revoked on its own.

ghcr.io uses the automatic `GITHUB_TOKEN`; `permissions: packages: write` lets it push.
New ghcr.io packages from a private repo start out **private**: make them public once under
the package's settings on GitHub.

**Why the SSH image creates its keys at start-up.** If `ssh-keygen -A` ran in the
Dockerfile, the host's *private* key would be inside the published image, the same for
everyone who pulls it. Anyone could then impersonate anyone else's server. `entrypoint.sh`
runs it when the container starts, so each container gets its own key. The password comes
from `SSH_PASSWORD` for the same reason.

Try a multi-arch build locally without pushing:

```bash
docker buildx build --platform linux/amd64 -t sysmon:amd64 --load .
docker run --rm --platform linux/amd64 sysmon:amd64 --version   # runs under emulation on a Mac
```

## Run it locally (dry run)

You don't need to install GoReleaser. Use its Docker image:

```bash
docker run --rm -v "$PWD":/src -w /src goreleaser/goreleaser:v2.12.7 build --snapshot --clean
ls dist/
rm -rf dist
```

`--snapshot` builds without needing a tag or publishing anything. `goreleaser check` complains
"no remote configured" until the repo has a GitHub remote. That's expected.

## Try it yourself

1. Add `goarm: ["7"]` and `goarch: arm` for 32-bit Raspberry Pis.
2. Add an `nfpms:` section to also produce `.deb` and `.rpm` packages.
3. After your first real release, read the generated changelog. Does every commit message
   read well there? (This is why commit messages matter.)
