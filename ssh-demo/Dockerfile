# A tiny Linux "server" you can SSH into, with sysmon installed.
# The sysmon banner greets you at login, like a server's welcome message.
#
# Build (from the project root):
#   docker build -f ssh-demo/Dockerfile -t sysmon-ssh .
# Run (choose your own password; keep the port on 127.0.0.1):
#   docker run -d --name sysmon-server --hostname sysmon-server --pid=host \
#     -e SSH_PASSWORD=choose-one -p 127.0.0.1:2222:22 sysmon-ssh
# Connect:
#   ssh -p 2222 demo@localhost

# ---- Stage 1: build sysmon -------------------------------------------------
# --platform=$BUILDPLATFORM runs the Go compiler natively on the build machine
# and cross-compiles for the target (TARGETOS/TARGETARCH, set by buildx),
# which is much faster than compiling under emulation.
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
ARG TARGETOS TARGETARCH
ARG VERSION=ssh-demo
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/sysmon ./cmd/sysmon

# ---- Stage 2: the SSH "server" ---------------------------------------------
FROM alpine:3.22
# The demo user starts with a locked password; entrypoint.sh sets it.
RUN apk add --no-cache openssh \
 && adduser -D -s /bin/sh demo \
 && printf '' > /etc/motd
COPY --from=build /out/sysmon /usr/local/bin/sysmon
COPY ssh-demo/welcome.sh /etc/profile.d/sysmon-welcome.sh
COPY --chmod=755 ssh-demo/entrypoint.sh /usr/local/bin/entrypoint.sh

EXPOSE 22
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
