# Records demo.gif with vhs (https://github.com/charmbracelet/vhs).
# Run with:  make demo     (builds the Linux binary, then runs vhs in Docker)

Output demo.gif

Set Shell "bash"
Set FontSize 14
Set Width 1280
Set Height 760
Set Padding 16
Set Theme "Catppuccin Mocha"
Set TypingSpeed 35ms

# Setup that should not appear in the recording.
Hide
Type "alias sysmon=$PWD/bin/sysmon-linux && export PS1='$ ' && clear"
Enter
Show

Type "sysmon --top 5"
Sleep 300ms
Enter
Sleep 4s

Type "clear && sysmon procs --sort mem --top 5"
Enter
Sleep 3s

Type "clear && sysmon mem --json"
Enter
Sleep 3.5s

Type `clear && sysmon cpu --alert 'cpu>=0' --alert 'mem>95'; echo "exit status: $?"`
Enter
Sleep 4s

Type "sysmon --watch --top 5"
Enter
Sleep 6s
Ctrl+C
Sleep 1s
