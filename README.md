# MOBA TUI

```text
 __  __  ___  ____    _    _____ _   _ ___
|  \/  |/ _ \| __ )  / \  |_   _| | | |_ _|
| |\/| | | | |  _ \ / _ \   | | | | | || |
| |  | | |_| | |_) / ___ \  | | | |_| || |
|_|  |_|\___/|____/_/   \_\ |_|  \___/|___|
```

**Builds, runes, and stats for League of Legends and Deadlock — right in your terminal.**
No Overwolf, no Electron, no ads: instant startup, offline-first cache, and conservative statistics that don't lie with inflated win rates.

[![Latest Release](https://img.shields.io/github/v/release/Eion21/mobatui)](https://github.com/Eion21/mobatui/releases/latest)
[![CI](https://github.com/Eion21/mobatui/actions/workflows/ci.yml/badge.svg)](https://github.com/Eion21/mobatui/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**English** · [Español](README.es.md)

Built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

---

## Screenshots

### Demo (`v0.3.0`)
> Quick CLI lookup (`mobatui lol ahri`), live side-by-side preview panel, `ctrl+k` Command Palette, Ahri build cards, and adaptive 2-panel Runes.

![MOBA TUI v0.3.0 terminal demo](docs/screenshots/demo.gif)

### Build, runes, and phase cards

| Deadlock (hybrid phase cards + `Community` tab) | League of Legends (7 tabs + adaptive 2-panel Runes) |
| --- | --- |
| ![Deadlock build and items view](docs/screenshots/deadlock-build.png) | ![League of Legends build and adaptive Runes view](docs/screenshots/lol-build.png) |

### Game selector and live-preview list

| Main menu (`ctrl+k` actions & monitor) | Filterable list with role/mode/Elo pills & live preview |
| --- | --- |
| ![Main menu and active monitor](docs/screenshots/game-select.png) | ![Filterable hero list with live preview panel](docs/screenshots/hero-list.png) |

---

## Why MOBA TUI?

- **Zero bloat:** Single static Go binary in your terminal — no background overlay suite, no Electron memory footprint, no ads or pop-ups.
- **Statistical honesty:** Rankings use a Wilson lower bound and Beta-Binomial posterior evaluation. Every recommendation shows its source, patch, sample size, and confidence (*high / moderate / low*) — never presented as a "win probability".
- **Adaptive truecolor visuals + `ctrl+k` Command Palette:** Item icons, rune trees, and portraits automatically adapt to your terminal width, with a live side-by-side build preview (`>= 100` cols) and a fuzzy `ctrl+k` palette so every feature stays one keystroke away.
- **Live Match HUD + offline-first cache:** Disk cache with TTL, stale-if-error degradation, and bundled fixtures when offline. In League of Legends, polls Riot's local *Live Client Data API* (`127.0.0.1:2999/liveclientdata/allgamedata`) to track owned vs next items, remaining gold, and enemy matchups.
- **Bilingual (`en` / `es`):** Auto-detects your system locale, defaults to English, and pairs Data Dragon item/champion locales automatically.
- **Update-aware without auto-updating:** `mobatui --version` prints version, commit, Go version, and platform. Startup checks GitHub Releases asynchronously and notifies if a newer version exists (disable with `-no-update-check` or `-offline`).

---

## Quick install

**Requirements:**
- A **Truecolor-capable terminal** (Kitty, Alacritty, WezTerm, Ghostty, Windows Terminal, iTerm2, etc.) for icons and portraits.
- **Platforms:** Linux is the primary platform; macOS and Windows are supported in code and CI.

### Homebrew (macOS / Linux)

```bash
brew install --cask eion21/tap/mobatui
```

Upgrade later with `brew upgrade --cask mobatui`.

> **macOS first run:** Release binaries are not signed or notarized by Apple, so macOS will show a Gatekeeper warning the first time you run `mobatui`. Allow it once from *System Settings → Privacy & Security → "Open Anyway"*. Disabling Gatekeeper is not required.

### Scoop (Windows)

```powershell
scoop bucket add eion21 https://github.com/Eion21/scoop-bucket
scoop install eion21/mobatui
```

Upgrade later with `scoop update mobatui`.

### Prebuilt binaries

Download the archive for your platform from [GitHub Releases](https://github.com/Eion21/mobatui/releases/latest):

| Platform | File |
| --- | --- |
| Linux x86-64 | `mobatui_<version>_linux_amd64.tar.gz` |
| Linux ARM64 | `mobatui_<version>_linux_arm64.tar.gz` |
| macOS Apple Silicon | `mobatui_<version>_darwin_arm64.tar.gz` |
| macOS Intel | `mobatui_<version>_darwin_amd64.tar.gz` |
| Windows x86-64 | `mobatui_<version>_windows_amd64.zip` |

```bash
tar -xzf mobatui_*_linux_amd64.tar.gz
./mobatui
```

`.deb` packages are also available for Debian/Ubuntu and `.rpm` packages for Fedora/RHEL.

### Via Go

Requires **Go 1.27** or newer:

```bash
go install github.com/Eion21/mobatui@latest
mobatui
```

### Build from source

```bash
git clone https://github.com/Eion21/mobatui
cd mobatui
go build -o mobatui .
./mobatui
```

Cache is stored in your user cache directory (`~/.cache/mobatui` on Linux) and configuration in `~/.config/mobatui/config.json` (overridable via `MOBATUI_CONFIG`). No files are written inside the repository.

> **WinGet status:** Manifests for **`Eion21.MOBATUI`** are prepared and validated locally, but have **not been submitted** to `microsoft/winget-pkgs` yet. On Windows, install via **Scoop** above or from the `.zip` in GitHub Releases.

---

## Features by game

### Deadlock (via [deadlock-api.com](https://deadlock-api.com))
- **Hybrid build generator:** Combines per-item statistics with a progression engine that respects upgrade chains, component consumption, and inventory limits.
- **Phases and context:** Routes split into **EARLY / MID / LATE**, long-game extensions, and **situational** items grouped by role (anti-heal, physical/spirit defense, CC resistance, survivability, and extra damage).
- **Community builds (`Community` tab / `mobatui deadlock builds`):** Browse top-favorited player builds with search, sanitized category labels, and skill priorities, cached on demand with 429/502/503/504 resilience.
- **Leaderboards & player profiles (`L` / `P`):** Regional and per-hero leaderboards (`na`, `eu`, `asia`, `sa`, `oce`) plus player lookup by SteamID3, `[U:1:...]`, SteamID64, or name search.
- **Real abilities & matchups:** Skill-up order mapped to the hero's actual keys (`signature1..4`), win-rate trends across patches, matchups, and synergies.

### League of Legends (via [lolalytics.com](https://lolalytics.com))
- **ARAM, Elo tiers & Counter Matchups:** Switch between Ranked and Howling Abyss (`--aram`), filter Elo brackets (`all` through `challenger` via `--tier`), and load dedicated lane counter builds (`b` in TUI or `vs`/`--vs` in CLI) with diff vs standard.
- **Live Match HUD (`L` / `mobatui lol live`):** Reads Riot's local *Live Client Data API* (`127.0.0.1:2999/liveclientdata/allgamedata`) to show owned vs next item, remaining gold after subtracting owned components, enemy team KDA/matchup WR, and a compact strip inside the matching champion view.
- **Everything in one place:** Item builds, adaptive rune pages (single-column below 90 cols, two panels from 90+), purchase route (`Route`), role-balanced alternatives (`Alt.`), skill orders, and summoner spells — all ranked by Wilson lower bound.
- **Workflow & exports:** Persistent favorites (`*`/`f`/`ctrl+f`), lane role filter (`0`-`5`/`[` `]`), side-by-side comparison (`=`/`c`/`compare`), reverse item lookup (`:`/`w`/`item`), official Item Set JSON export (`--itemset`, map 11/12), Markdown/clipboard copy (`--md`/`y`), and shell completions.

---

## Language & CLI flags

MOBA TUI chooses its interface language in this exact order:

1. `-lang en|es|auto` command-line flag
2. `"lang"` field in `config.json` (e.g. `{ "lang": "es" }`)
3. Environment variables: `MOBATUI_LANG`, `LC_ALL`, `LC_MESSAGES`, `LANGUAGE`, `LANG`
4. Default fallback: **English (`en`)**

When `-locale` is omitted, Riot Data Dragon automatically follows the active UI language (`en` → `en_US`, `es` → `es_ES`).

### Quick CLI & direct jump

Query a build right in your terminal (skips icon rendering and uses targeted on-demand loading for single-champion and compare queries), export LoL Item Sets or Markdown, compare matchups, search who builds an item, or jump straight into the interactive TUI:

```bash
mobatui lol ahri                          # Plain/colored summary (auto-disables ANSI when piped or with NO_COLOR)
mobatui lol "lee sin" jungle              # Multi-word name and explicit role
mobatui lol ahri --aram                   # ARAM build (Howling Abyss, map 12 on Item Set export)
mobatui lol ahri mid --tier diamond+      # Filter by Elo bracket (all, gold+, plat+, emerald+, diamond+, master+, challenger)
mobatui lol ahri mid vs yasuo             # Dedicated counter matchup build with diff vs standard (or --vs yasuo)
mobatui lol live                          # Live Match HUD from Riot's local 127.0.0.1:2999 API (--json / --tui)
mobatui lol ahri --itemset --out ahri.json # Export official LoL Item Set JSON
mobatui lol ahri --md                     # Clean Markdown summary for Discord/notes
mobatui compare lol ahri vs syndra        # Side-by-side comparison (also accepts --json / --out)
mobatui item lol zhonya                   # Reverse lookup: which champions build an item
mobatui completion zsh                    # Shell completion script (bash, zsh, fish, powershell)
mobatui deadlock abrams --json            # Structured JSON build report
mobatui deadlock builds abrams --limit 5  # Community builds from deadlock-api.com (optional --search)
mobatui deadlock leaderboard na abrams    # Regional/hero leaderboard (na, eu, asia, sa, oce; alias: lb)
mobatui deadlock player 399289886         # Player profile by SteamID3/SteamID64 or name
mobatui lol --json                        # Full roster JSON sorted by Wilson lower bound
mobatui lol                               # Launch TUI directly on the LoL list
mobatui --aram                            # Launch TUI directly in LoL ARAM mode
mobatui lol ahri --tui                    # Jump straight into Ahri's interactive detail view
```

Flags work before or after positional arguments.

| Flag | Default | Description |
| --- | --- | --- |
| `-version` / `--version` | — | Print version, commit, Go version, and platform, then exit without touching cache or network |
| `-lang` | `""` (`auto`) | UI language: `en`, `es`, or `auto` |
| `-locale` | matches `-lang` | Override Data Dragon locale for League of Legends (e.g. `en_US`, `es_ES`, `ko_KR`) |
| `-aram` | `false` | Use League of Legends ARAM mode (never falls back to Summoner's Rift fixtures) |
| `-tier` | `""` (`emerald+`) | LoL Elo bracket: `all`, `gold+`, `plat+`, `emerald+`, `diamond+`, `master+`, `challenger` |
| `-vs` | `""` | Enemy champion for a LoL Ranked counter matchup build (alternative to positional `vs`) |
| `-limit` | `10` | Max rows for `deadlock builds` / `deadlock leaderboard` |
| `-search` | `""` | Filter `deadlock builds` by name |
| `-json` | `false` | Print quick CLI / `compare` / `item` / `live` / community output as JSON |
| `-itemset` | `false` | Export a LoL champion build as official Item Set JSON |
| `-md` | `false` | Print a build summary as clean Markdown |
| `-out` | `""` | Write CLI output atomically to a file |
| `-tui` | `false` | Open directly in the interactive TUI for the requested game/champion/screen |
| `-no-color` | `false` | Disable ANSI colors in quick CLI mode (also honors `NO_COLOR` and non-TTY stdout) |
| `-data` | `~/.cache/mobatui` | Runtime cache directory |
| `-offline` | `false` | Offline mode: use only local cache and fixtures (also disables the update notice) |
| `-no-update-check` | `false` | Skip checking GitHub for a newer release |
| `-refresh` | `false` | Invalidate static cache before starting |
| `-ugg` | `testdata/ugg` | u.gg data/dumps directory |
| `-deadlock` | `testdata/deadlock/builds` | Deadlock fixtures/builds directory |

---

## Controls

| Key | Action |
| --- | --- |
| `ctrl+k` | **Command Palette** — search and run any action (including `SR`/`ARAM`, Elo tiers, counter builds, Live HUD, Leaderboards, Player Profiles) |
| `1` / `2`, `←` `→` | Select game (`1` League of Legends, `2` Deadlock) |
| `enter` | Open hero/champion, open selected item detail, or jump to an opponent/ally from Matchups / Leaderboard / Profile |
| `type` | Filter the hero/champion list in real time |
| `0`-`5` / `[` `]` | Filter the LoL Ranked list by role (`ALL`, `TOP`, `JG`, `MID`, `ADC`, `SUP`) — clickable pills alongside `SR`/`ARAM`, Elo tier, `● HUD`, `🏆 Top`, `👤 Profile` |
| `*` / `f` / `ctrl+f` | Toggle favorite (`*` in list, `f`/`*` in detail) / show favorites only (`ctrl+f` or click the `★` pill in list) |
| `b` | LoL Ranked counter matchup build / Deadlock jump to `Community` tab |
| `L` / `P` | LoL **Live Match HUD** (`L` in selector/detail) · Deadlock **Leaderboard** (`L`) & **Player Profile** (`P`) |
| `=` / `c` | Open side-by-side comparison (`=` in list, `c` in detail; inside compare: `r`/`R` left role, `[`/`]` right role, `x` swap, `y` copy) |
| `:` / `w` | Reverse item lookup — who builds an item (`:` in list, `w` inside item popup) |
| `y` / `e` | Copy build as Markdown to clipboard (`y`, includes counter diff) / export LoL Item Set (map 11 or 12 for ARAM) or Deadlock JSON (`e`) |
| `tab` | Change sort criterion in the list / switch tab in detail or profile view / cycle matched item in item search |
| `1`-`7` | Jump directly to a tab (LoL: `Items`, `Route`, `Alt.`, `Summary`, `Runes`, `Skills`, `Match.`; Deadlock: `Items`, `Summary`, `Matchups`, `Abilities`, `Community`) |
| `←↑↓→`, `hjkl` | Move selection across cards or rows (arrows in Matchups jumpable columns) |
| `r` / `R` | Force refresh (or rotate role forward/backward in detail view) |
| `u` | Collapse or expand upgrade cards (Deadlock) |
| `M` | Toggle the BOTTOM inventory between before and after the quest |
| `v` / `V` | Open the new release in the browser / dismiss the notice (outside text inputs) |
| `a` | Change portrait mode |
| `m` | Toggle the match monitor (on the game selector) |
| `?` | Show or hide shortcut help |
| `q` / `ctrl+c` | Quit (`q` on selector or loading screen; `ctrl+c` anywhere) |
| `esc` | Close popup, clear filter, return to previous champion from Matchups, or go back |
| `mouse wheel` | Scroll view |

---

## How builds are computed

The generator is deliberately conservative about what it claims:

```text
┌──────────────┐      ┌──────────────┐      ┌──────────────────┐
│  APIs / HTML │ ───▶ │  Local cache │ ───▶ │  Bubble Tea TUI  │
│ (net/fixt.)  │      │ TTL + stale  │      │ views + cards    │
└──────────────┘      └──────────────┘      └──────────────────┘
        │                     ▲                        │
        └──── fallback ───────┘                        ▼
                                   Selection → builds, skills, stats
```

1. **Observed path:** Purchase sequences extracted from real matches, ordered by consensus precedence.
2. **Statistical evaluation:** Each candidate item is scored by popularity, phase-adjusted frequency, adjusted performance, sample size, statistical uncertainty, and consistency (using a Beta-Binomial posterior and Wilson lower bound).
3. **Progression engine:** Validates that the sequence is mechanically purchasable in-game (upgrade-chain existence in the catalog, real component consumption, inventory slot limits, and no cycles).
4. **Hybrid build:** Combines statistical support with mechanical validity, recording the reason each item is included or excluded.

> **Note on Win Rate:** A high win rate is **not** interpreted as causation. Expensive items bought when a team is already ahead have inflated win rates; the system corrects for this bias instead of rewarding it.

### Suggested route and alternatives (League of Legends)

The **`Route`** tab shows purchase order and the final inventory; **`Alt.`** groups candidates by role.

> **Important — composed route, not an observed sequence.** Lolalytics publishes `item1..item5` as *independent purchase positions*: "what is bought first", "what is bought second", and so on. Each step is the most frequent item in that position, but **the resulting route is not the sequence of any real game**. It is therefore labelled *"based on observed purchases"*.

Three-item combinations (`builtBootSet3`) stay **out** of the planner: they publish the same set in several permutations and their semantics are unproven, so they are never used to infer order.

**Inventory and quest rules (2026 season):**

| Role | Quest slot | Effect |
| --- | --- | --- |
| BOTTOM | Boots | Before completion boots take a main slot; afterwards they move to the quest slot and 6 main slots remain |
| SUPPORT | Control wards | Support item and boots take main slots; it does **not** inherit BOTTOM's boots slot |
| MID | — | The quest upgrades Tier 2 boots to Tier 3 but frees no slot |
| TOP / JUNGLE | — | Normal 6-slot inventory |

`M` toggles the BOTTOM view between before and after the quest. It is a **view preference**: the app never infers the real game state. When evidence for the sixth item is missing, the plan is declared **incomplete** with the reason instead of inventing it.

### Sources and fallback

- **Lolalytics** is the primary source: purchase positions, boots, combinations, and summoner spells.
- **u.gg** is the fallback when Lolalytics is unavailable. It **publishes no per-position tables**, so no route is reconstructed: available stats are shown and the reason is stated.
- An incomplete catalog and a mismatched patch are reported separately: *"incompatible patch"* (no catalog ID matches) versus *"N items missing from catalog"* (isolated absent IDs).
- Support quest items are identified by ID and marked as such: **no purchase minute is invented for them**.

### Confidence levels

- **High:** Large sample, narrow uncertainty interval, and consistent data.
- **Moderate:** Usable data, but not enough volume for strong claims.
- **Low:** Shown for completeness; treat as reference only.

---

## Known limitations

- **Statistical consensus, not optimal play:** Builds reflect what works in aggregate, not a guaranteed win in any given match.
- **Deadlock hero coverage:** The catalog includes 65 heroes; 44 have enough cached matches to generate full routes (the rest show general stats without a purchase order, and 2 in-development heroes do not yet have a published kit).
- **Situational labels:** Derived from verifiable item properties (name and category), not causal analysis against specific heroes.
- **LoL markup dependency:** League of Legends data is parsed from Lolalytics' rendered HTML; changes to their site structure may require parser updates.
- **Composed LoL route:** Built from the most frequent purchase position for each slot; it does not represent a real game. With u.gg (fallback) there are no positions, so no route is built.
- **Manual quest state in BOTTOM:** The app cannot know whether you completed the quest; `M` is a view preference.
- **Deadlock routes and HTTP 504:** The sample API can fail temporarily. When it does, general stats are preserved and the route is retried when the hero is reopened.
- **Kai'Sa skill sequence:** Lolalytics publishes a sequence with six points in Q and six in E, impossible with a maximum of five. That sequence is rejected and the Q > E > W priority is kept, which the source serves separately.
- **Update notice, not self-update:** The check only reports that a newer release exists; it never downloads or replaces the binary.

---

## Development

```bash
go test ./...                          # Full suite (offline)
go vet ./...                           # Static analysis
gofmt -l .                             # Format check (must be empty)
go run ./cmd/render deadlock           # Plain-text layout render (Spanish default)
MOBATUI_LANG=en go run ./cmd/render lol # Plain-text layout render (English)
```

### Project structure

```text
.
├── main.go             # Entry point, CLI flags, i18n resolution
├── cmd/
│   └── render/         # Plain-text/fixture renderer for layout checks
├── docs/
│   └── screenshots/    # Screenshots used in the READMEs
├── internal/
│   ├── i18n/           # Bilingual (en/es) selection and lookup
│   ├── deadlock/       # API client, routes, evaluation, and hybrid generator
│   ├── progression/    # Catalog, upgrade chains, and inventory simulation
│   ├── lolalytics/     # LoL stats client
│   ├── lolbuild/       # LoL route planning and 2026 quest slot rules
│   ├── ddragon/        # Static data and Data Dragon images (validated)
│   ├── clean/          # Wilson scoring and build cleanup
│   ├── procmon/        # Game process monitor and LoL Live Client Data prober
│   ├── ui/             # Bubble Tea views, cards, and navigation
│   └── cache/          # On-disk cache (TTL, stale-if-error)
└── testdata/           # Fixtures for tests and offline mode
```

---

## Data sources and credits

- **Deadlock:** [deadlock-api.com](https://deadlock-api.com) (community API). Data and images belong to Valve.
- **League of Legends:** [lolalytics.com](https://lolalytics.com) for stats and [Data Dragon](https://developer.riotgames.com/docs/lol#data-dragon) for names and icons.
- **Live Client Data API** (`127.0.0.1:2999`) to detect the active champion in-game.

*Deadlock is a trademark of Valve Corporation. League of Legends and Riot Games are trademarks of Riot Games, Inc. This project is not affiliated with, endorsed, or sponsored by either company.*

## License

MIT — see [LICENSE](LICENSE). Game data and visual assets remain the property of their respective owners.
