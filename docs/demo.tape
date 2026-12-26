# Reproducible demo recording for MOBA TUI using Charmbracelet VHS
# https://github.com/charmbracelet/vhs
#
# Run from the repository root (with `mobatui` built or on PATH):
#   go build -o mobatui . && vhs docs/demo.tape
#
# Tip before announcing v0.2.3:
#   Refresh docs/screenshots/ with English captures (the current PNGs still
#   show the legacy "BUILDS" branding, Spanish UI, and single-pane hero list):
#     - docs/screenshots/game-select.png
#     - docs/screenshots/hero-list.png      (capture at >=100 cols to show live preview)
#     - docs/screenshots/deadlock-build.png
#     - docs/screenshots/lol-build.png      (new: LoL build/runes/route showcase)

Output docs/screenshots/demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 1280
Set Height 720
Set Padding 16
Set TypingSpeed 45ms
Set Theme { "name": "MOBATUI", "black": "#010A13", "red": "#E84057", "green": "#3FB68B", "yellow": "#C8AA6E", "blue": "#5B8DEF", "magenta": "#B689F0", "cyan": "#0AC8B9", "white": "#F0E6D2", "brightBlack": "#8A8982", "brightRed": "#F87171", "brightGreen": "#34D399", "brightYellow": "#F0E6D2", "brightBlue": "#5B8DEF", "brightMagenta": "#B689F0", "brightCyan": "#0AC8B9", "brightWhite": "#FFFFFF", "background": "#010A13", "foreground": "#F0E6D2", "selectionBackground": "#785A28", "cursor": "#C8AA6E" }

# 1. Quick CLI lookup (no TUI, instant output)
Type "mobatui lol ahri --lang en"
Enter
Sleep 2.5s

# 2. Direct TUI launch into Deadlock (shows >=100-col live preview panel)
Type "mobatui deadlock --lang en"
Enter
Sleep 2.5s

# Scroll down 3 heroes so viewers see the live right-side preview update
Down
Sleep 700ms
Down
Sleep 700ms
Down
Sleep 1.2s

# 3. Real-time typing filter -> open truecolor build cards view
Type "abrams"
Sleep 800ms
Enter
Sleep 2.2s

# Step across cards and inspect item popup
Right
Sleep 600ms
Right
Sleep 700ms
Enter
Sleep 1.8s
Escape
Sleep 600ms

# Switch across detail tabs (Summary, Matchups, Abilities)
Type "2"
Sleep 1.1s
Type "3"
Sleep 1.1s
Type "4"
Sleep 1.2s

# Clean exit
Ctrl+C
Sleep 500ms
