# Runs at every interactive login (Alpine's /etc/profile sources this folder).
# `sysmon --version` prints the banner when output is a terminal.
if [ -t 1 ]; then
    sysmon --version
fi
