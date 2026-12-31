# Reproducible demo recording for MOBA TUI using Charmbracelet VHS
# https://github.com/charmbracelet/vhs
#
# Run from the repository root (with `mobatui` built or on PATH):
#   go build -o mobatui . && vhs docs/demo.tape

Output docs/screenshots/demo.gif

Set Shell "bash"
Set FontFamily "JetBrains Mono"
Set FontSize 14
Set Width 1240
Set Height 760
Set Framerate 15
Set Padding 14
Set TypingSpeed 45ms
Set Theme { "name": "MOBATUI", "black": "#010A13", "red": "#E84057", "green": "#3FB68B", "yellow": "#C8AA6E", "blue": "#5B8DEF", "magenta": "#B689F0", "cyan": "#0AC8B9", "white": "#F0E6D2", "brightBlack": "#8A8982", "brightRed": "#F87171", "brightGreen": "#34D399", "brightYellow": "#F0E6D2", "brightBlue": "#5B8DEF", "brightMagenta": "#B689F0", "brightCyan": "#0AC8B9", "brightWhite": "#FFFFFF", "background": "#010A13", "foreground": "#F0E6D2", "selectionBackground": "#785A28", "cursor": "#C8AA6E" }

# 1. Quick CLI lookup (instant output, skips art rendering)
Type "mobatui lol ahri --lang en"
Enter
Sleep 2.5s

# 2. Direct TUI launch into LoL (>=100-col live preview + role/SR-ARAM/Elo pills)
Type "mobatui lol --lang en"
Enter
Sleep 700ms
Hide
Sleep 10s
Show
Sleep 1.8s

# Browse a few champions so the live right-side preview updates
Down
Sleep 700ms
Down
Sleep 700ms
Down
Sleep 900ms

# 3. Open ctrl+k Command Palette and search for ARAM
Ctrl+K
Sleep 900ms
Type "aram"
Sleep 1.2s
Escape
Sleep 600ms

# 4. Filter Ahri -> open truecolor build cards view
Type "ahri"
Sleep 800ms
Enter
Sleep 2.4s

# Switch across detail tabs (Route, Runes)
Type "2"
Sleep 1.5s
Type "5"
Sleep 1.8s

# Clean exit
Ctrl+C
Sleep 500ms
