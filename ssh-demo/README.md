# sysmon over SSH

A tiny Alpine Linux "server" with `sysmon` installed. When you log in over SSH, the
sysmon banner greets you, the way a real server shows a welcome message.

```bash
# from the project root
docker build -f ssh-demo/Dockerfile -t sysmon-ssh .

docker run -d --name sysmon-server --hostname sysmon-server --pid=host \
  -e SSH_PASSWORD=choose-one -p 127.0.0.1:2222:22 sysmon-ssh

ssh -p 2222 demo@localhost      # password: whatever you chose above
```

Or skip the build and use the published image: replace `sysmon-ssh` in the `docker run` line
with `patelshubham/sysmon-ssh` (or `ghcr.io/shubham-patel07/go-sysmon-ssh`).

Then try `sysmon`, `sysmon procs --top 5`, `sysmon -w` (Ctrl+C to stop) and `exit` to log out.

| Command | What it does |
|---|---|
| `docker stop sysmon-server` / `docker start sysmon-server` | turn the server off / on |
| `docker rm -f sysmon-server` | delete it |
| `ssh-keygen -R "[localhost]:2222"` | forget the old key after you recreate the container |

## How it works

- **`entrypoint.sh`** runs when the container starts. It sets the `demo` user's password from
  `SSH_PASSWORD` (it refuses to start without one), creates fresh SSH host keys, then starts `sshd`.
- **`welcome.sh`** is copied to `/etc/profile.d/`. Linux runs everything there at login, and it
  calls `sysmon --version`, which prints the banner because SSH gives you a real terminal.

## Safety

- **Keep `-p 127.0.0.1:2222:22`.** It makes the server reachable only from your own machine.
  `-p 2222:22` would open it to your whole network.
- **Nothing secret is in the image.** The password is chosen at run time, and each container
  generates its own host keys, so two people running the image never share keys.
- This is a demo, not a hardened server. Don't expose it to the internet.
