# syntax=docker/dockerfile:1

# ---- Stage 1: build ---------------------------------------------------------
# A full Go toolchain, used only to compile. It is thrown away afterwards.
FROM golang:1.25-alpine AS build
WORKDIR /src

# Copy go.mod first so the dependency layer is cached between builds.
COPY go.mod ./
RUN go mod download

COPY . .
ARG VERSION=docker
# CGO_ENABLED=0 produces a fully static binary with no C library dependency,
# so it runs on any Linux (alpine, debian, scratch, ...).
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/sysmon ./cmd/sysmon

# ---- Stage 2: run -----------------------------------------------------------
# A tiny image that contains just the binary (plus /etc/passwd for user names).
FROM alpine:3.22
COPY --from=build /out/sysmon /usr/local/bin/sysmon
ENTRYPOINT ["sysmon"]
CMD ["all"]
