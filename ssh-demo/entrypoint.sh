#!/bin/sh
# Container start-up for the SSH demo.
#
# Nothing secret is baked into the published image:
#   - the login password comes from the SSH_PASSWORD environment variable;
#   - the SSH host keys are generated here, at start-up, so every container
#     gets its own keys (keys made at build time would be shared by everyone
#     who pulls the image).
set -eu

if [ -z "${SSH_PASSWORD:-}" ]; then
    echo "sysmon-ssh: set a login password, e.g. docker run -e SSH_PASSWORD=choose-one ..." >&2
    exit 1
fi

echo "demo:${SSH_PASSWORD}" | chpasswd >/dev/null
ssh-keygen -A >/dev/null   # creates only the host keys that don't exist yet

# exec replaces this script with sshd, so sshd receives `docker stop` signals.
# -D: stay in the foreground (keeps the container alive), -e: log to stderr
exec /usr/sbin/sshd -D -e
