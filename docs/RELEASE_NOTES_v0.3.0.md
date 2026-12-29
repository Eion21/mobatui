# MOBA TUI v0.3.0 — Release notes

## Summary

`v0.3.0` is the biggest feature release yet for MOBA TUI, adding League of Legends ARAM, Elo brackets, counter matchups, and a local Live Match HUD alongside Deadlock community builds, regional/hero leaderboards, and player profiles — plus a cleaner TUI chrome anchored by a `ctrl+k` Command Palette, faster targeted CLI lookups, Item Set/Markdown exports, side-by-side comparisons, reverse item search, shell completions, and offline Deadlock fixture fixes.

Base: `v0.2.3` (`200871f`). Branch: `feature/v0.3.0-quick-wins`.

## Changes since `v0.2.3`

### Quick wins & workflow polish (`486199b`, `b50003a`, `03464f6`, `e48c8b5`, `35335a0`)

- **LoL lane role filter & persistent favorites (`486199b`):** filter Ranked lists by lane (`0`-`5` / `[` `]` or clickable pills) and star/filter favorite champions/heroes (`*` / `f` / `ctrl+f`), saved in config.
- **Targeted single-champion loading (`b50003a`):** CLI lookups load only the requested champion/hero instead of the full roster.
- **LoL Item Set JSON, Markdown & clipboard (`03464f6`):** export official LoL Item Set JSON (`--itemset`, map 11/12), clean Markdown summaries (`--md`), clipboard copy (`y`), and atomic file output (`--out`).
- **Compare, interactive matchup jump, reverse item search & completions (`e48c8b5`, `35335a0`):**
  - Side-by-side comparison in TUI (`=` / `c`) and CLI (`mobatui compare <game> <A> vs <B>`).
  - Reverse item lookup in TUI (`:` / `w`) and CLI (`mobatui item <game> <item>`).
  - Shell completions via `mobatui completion <bash|zsh|fish|powershell>` (updated with new subcommands and flags).

### UI declutter & Command Palette (`806a5ff`)

- Added a searchable `ctrl+k` **Command Palette** surfacing actions for the active screen.
- Streamlined headers, help hints (`shortHelp()` <= 5 bindings per screen), and list controls to reduce visual clutter while keeping all new features discoverable.

### LoL ARAM, Elo tiers & Counter Matchups (`38c6076`, `270bba0`, `1e6306a`)

- **ARAM mode (`--aram`):** dedicated Howling Abyss builds (never falls back to Summoner's Rift fixtures) and map 12 Item Set export.
- **Elo brackets (`--tier`):** `all`, `gold+`, `plat+`, `emerald+`, `diamond+`, `master+`, `challenger`.
- **Counter matchups (`vs` / `--vs`):** dedicated Ranked lane matchup builds with diff vs standard build in both TUI (`b`) and CLI (`mobatui lol ahri mid vs yasuo`).

### LoL Live Match HUD (`aa4f8ff`, `eb5d28e`, `73e6396`)

- Polls Riot's official local Live Client Data API (`https://127.0.0.1:2999/liveclientdata/allgamedata`, public match data only) for active champion, game mode (`CLASSIC`/`ARAM`), clock, level, KDA/CS, gold, current items, and the 5 enemy champions.
- Computes route progress (owned vs next item) and remaining gold after subtracting owned recipe components.
- Displays a compact live strip inside the matching champion's detail view, a full Live HUD screen (`L` / `ctrl+k`), and CLI output via `mobatui lol live` (`--json`, `--no-color`, `--out`, `--tui`).

### Deadlock Community Builds, Leaderboards & Player Profiles (`1cc7fea`, `eb5d28e`, `73e6396`, `0a5518f`)

- On-demand `api.deadlock-api.com` client with local disk cache, bounded concurrency, stale-if-error fallback, single retry on `429`/`502`/`503`/`504`, and graceful partial degradation for player profiles.
- **Community builds:** 5th `Community`/`Comunidad` detail tab (`b` / `5`) and `mobatui deadlock builds <hero> [--search <text>] [--limit N]`.
- **Leaderboards:** regional and per-hero leaderboards (`na`, `eu`, `asia`, `sa`, `oce`) in TUI (`L`) and CLI (`mobatui deadlock leaderboard [region] [hero] [--limit N]`, alias `lb`).
- **Player profiles:** lookup by SteamID3, `[U:1:...]`, SteamID64, or name search in TUI (`P`) and CLI (`mobatui deadlock player <steam_id|name>`), with optional saved SteamID/region in config.
- Sanitizes embedded carriage returns (`\r`) and humanizes Valve `#Citadel_HeroBuilds_*` category tokens (`Early Game`, `Mid Game`, `Late Game`, etc.) in community builds (`0a5518f`).

### Offline & release reliability (`4afc4e2`)

- **Local Deadlock `heroes.json` decoder (`4afc4e2`):** mirrors `decodeItemsResponse` so offline mode decodes `testdata/deadlock/heroes.json` cleanly, fixing `__complete deadlock`, `Grey Talon`/`Lady Geist` display names, and offline portrait PNG fallback.
- Guarded real-catalog diagnostic tests (`TestAuditAllHeroSlots`, `TestCoverageAudit`) to use `realCatalogClient(t)` and skip cleanly when only local fixtures are cached.
- **Deterministic GoReleaser archives:** set `builds_info` and explicit `files` metadata (`owner`, `group`, `mode`, `mtime: "{{ .CommitDate }}"`) on both `.goreleaser.yaml` and `.goreleaser-publish.yaml` (and added `-trimpath` / `mod_timestamp` to `render` in `.goreleaser-publish.yaml`) so `publish-packages.yml` reproduces identical archive SHA-256 checksums across runs.

## Verification

- `gofmt -l .` clean, `go vet ./...`, `go test ./...`, `go test -race`, `go test -tags packages ./cmd/pkgcheck/...`, `cmd/render lol`, and `cmd/render deadlock` all passing.
- Live smoke tests against `api.deadlock-api.com` verified community builds (0 `#Citadel_` tokens, 0 `\r` bytes), regional/hero leaderboards, and player profiles.
- Offline smoke tests verified `deadlock builds abrams --offline`, `__complete deadlock --offline` (14 heroes), `deadlock "grey talon" --offline --lang en`, and `lol live --offline`.

## Installation & upgrade

- **Homebrew (macOS):** `brew upgrade --cask eion21/tap/mobatui` (or `brew install --cask eion21/tap/mobatui`)
- **Scoop (Windows):** `scoop update mobatui` (after `scoop bucket add eion21 https://github.com/Eion21/scoop-bucket`)
- **Go:** `go install github.com/Eion21/mobatui@v0.3.0`
- **Binaries / `.deb` / `.rpm`:** see the GitHub Release assets and `checksums.txt`.
