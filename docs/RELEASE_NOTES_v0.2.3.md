# MOBA TUI v0.2.3 — Release notes (draft)

**Status:** draft prepared on local branch `feature/v0.2.3` (not pushed, no tag, no release published yet).

## Summary

`v0.2.3` turns MOBA TUI from a Spanish-first TUI into a bilingual, discoverable terminal tool for both interactive browsing and quick CLI scripting: live LoL champion detection fixes, full English/Spanish i18n, an English-primary README, Homebrew and Scoop publication (for `v0.2.2`, ready to bump to `v0.2.3`), an adaptive live preview panel inside the champion/hero list, and a quick CLI mode with JSON output and direct TUI jumps.

Base: `v0.2.2` (`8ee0181`). Branch: `feature/v0.2.3`.

## Changes since `v0.2.2`

### Quality & reliability fixes (`1d7b182`)

- **Live League of Legends champion detection:** `internal/procmon` now queries `/liveclientdata/activeplayername` + `/liveclientdata/playerlist` on Riot's local Live Client Data API (`127.0.0.1:2999`), strips `game_character_displayname_` from `rawChampionName` (with `championName` fallback), caps response bodies to 1 MiB, matches macOS `LeagueofLegends` case-insensitively, and displays the detected champion in the footer.
- **Unblocked list filtering:** disabled `bubbles/list` quit keybindings, removed reserved single-letter shortcuts while searching, restricted `m` to the game selector and `v`/`V` outside `screenList`, supported Unicode letters plus `' '`, `'\''`, `'.'`, and `'-'` inside active filters, and kept `ctrl+c` as the universal exit (`tab` switches sort order).
- **Clean-tag version test fix:** `version_flag_test.go` now accepts `buildinfo` when HEAD is a clean stable release tag and explicitly verifies the `(devel)` fallback with `-buildvcs=false`.
- **Unified branding:** standardized `BUILDS` → `MOBA TUI` / `mobatui` across UI, CLI errors, config (`MOBATUI_CONFIG` with `BUILDS_CONFIG` fallback), and `cmd/render` (`MOBATUI_OFFLINE` with `BUILDS_OFFLINE` fallback).

### Bilingual internationalization `en` / `es` (`fe2050b`)

- Added `internal/i18n` with atomic runtime language selection (`ES` default inside package init so existing Spanish tests remain deterministic; `main` defaults to `EN`).
- Resolution precedence: `-lang en|es|auto` > `"lang"` in `config.json` > environment variables (`MOBATUI_LANG`, `LC_ALL`, `LC_MESSAGES`, `LANGUAGE`, `LANG`) > `en`.
- Automatically pairs Riot Data Dragon locales (`en` → `en_US`, `es` → `es_ES`) when `-locale` is omitted.
- Localized CLI flags, `--help`, `--version`, rune tree/shard names, `cmd/render` (`MOBATUI_LANG`), and all TUI screens, tabs, popups, provenance lines, uncertainty explanations, and hybrid build reasons without mutating canonical domain tags.
- Added English render and leak-prevention tests (`internal/ui/i18n_test.go`, `internal/i18n/i18n_test.go`, `version_flag_test.go`).

### Documentation overhaul (`3b5b46b`)

- Promoted **English** to the primary [README.md](../README.md) (with real badges, conversion-oriented positioning, quickstart, controls aligned with actual behavior, and full LoL `Route` / `Alt.` coverage).
- Added [README.es.md](../README.es.md) with full Spanish parity and removed `README.en.md`.
- Updated references in `docs/QUICK_INSTALL_PROPOSAL.md`.

### Packaging: Homebrew & Scoop live for `v0.2.2` (`8e6304e`, `1fde94a`)

- Published [`Eion21/homebrew-tap`](https://github.com/Eion21/homebrew-tap) (`Casks/mobatui.rb`, no quarantine removal hook) and [`Eion21/scoop-bucket`](https://github.com/Eion21/scoop-bucket) (`bucket/mobatui.json`) against `v0.2.2`, verified with `cmd/pkgcheck` (31/31 checks, 0 failures against live release assets and SHA-256 checksums).
- Added manual `.github/workflows/verify-install.yml` (`workflow_dispatch`, optional `expected_version`) to smoke-test Homebrew on `macos-latest` and Scoop on `windows-latest`.
- Updated `README.md`, `README.es.md`, `docs/PACKAGING.md` (including fine-grained PAT setup steps for `v0.2.3+`), and `docs/QUICK_INSTALL_PROPOSAL.md`.
- **WinGet (`Eion21.MOBATUI`)** remains prepared locally and **not yet submitted** to `microsoft/winget-pkgs` (planned after `v0.2.3`).

### Adaptive live list preview panel (`e8d82f9`)

- Added `internal/ui/preview.go`: on terminals `>= 100` columns wide, the champion/hero list displays a zero-network side-by-side build preview panel for the highlighted entry (mini portrait, WR/games/Wilson 95% interval, patch, roles, top 5 core items, LoL boots/runes/spells, skill max order, Deadlock trend and matchup extremes, and enter CTA).
- Narrow terminals (`< 100` cols) keep the single-pane list unchanged.
- Verified with `internal/ui/preview_test.go` (line widths `<= 120`, live filtering, empty state, and English leak check).

### Quick CLI lookup, JSON output & direct TUI jump (`778be2a`)

- Added `internal/ui/quick.go`, `Loader.SkipArt`, `App.WithStartTarget`, `reorderArgs` (flags work before or after positional arguments while respecting `--`), and new flags `-json`, `-tui`, and `-no-color` (also respects `NO_COLOR` and non-TTY stdout).
- Examples:
  - `mobatui lol ahri` — plain/colored build summary without launching the TUI or rendering PNG art.
  - `mobatui lol "lee sin" jungle` — multi-word names, accent/punctuation normalization, and explicit role selection.
  - `mobatui deadlock abrams --json` / `mobatui lol --json` — structured JSON build report or Wilson-sorted roster.
  - `mobatui lol` / `mobatui lol ahri --tui` — jump directly into a game list or champion/hero detail view (unknown or ambiguous targets land on the pre-filtered list with a toast).
- Verified with `internal/ui/quick_test.go` and end-to-end binary tests in `quick_cli_test.go`.

## Verifications run on `feature/v0.2.3`

- `gofmt -l .` — clean (empty output).
- `go vet ./...` — exit 0.
- `go test ./...` — all packages `ok` (including root `quick_cli_test.go` and `version_flag_test.go`, `internal/i18n`, and `internal/ui`).
- `go test -race ./internal/i18n/... ./internal/ui/... ./internal/version/... ./internal/config/... .` — exit 0, no data races detected.
- `go test -tags packages ./cmd/pkgcheck/...` — `ok`.
- `cmd/pkgcheck -tag v0.2.2 -targets homebrew,scoop` — 31/31 checks passed against published `v0.2.2` release assets before publishing `homebrew-tap` and `scoop-bucket`; published manifests confirmed byte-for-byte identical.
- Smoke renders (`cmd/render lol` / `deadlock` in default ES and `MOBATUI_LANG=en`) and quick CLI (`lol ahri --offline --lang en`, `deadlock abrams --offline --lang es`, `lol ahri --offline --json | jq ...`) — all exit 0.

## Known limitations

- **Legacy screenshots:** PNGs currently in `docs/screenshots/` still show the old `BUILDS` branding, Spanish UI, and single-pane hero list; refresh them and record `docs/screenshots/demo.gif` (`vhs docs/demo.tape`) before wide promotion.
- **WinGet not published yet:** `Eion21.MOBATUI` manifests are validated locally but have not been submitted to `microsoft/winget-pkgs`.
- **Unsigned macOS binaries:** Homebrew Cask respects Gatekeeper (no quarantine removal hook); first run requires *System Settings → Privacy & Security → "Open Anyway"*.
- **Composed LoL route & manual BOTTOM quest toggle (`M`):** Lolalytics publishes independent purchase positions (`item1..item5`), not full observed sequences.
- **Data source dependencies:** LoL stats rely on Lolalytics HTML parsing (u.gg fallback has no per-position tables); Deadlock sample API can occasionally return HTTP 504 (retried on reopen).
- **Update notice, not self-update:** startup checks GitHub Releases asynchronously without replacing the binary.

## Pre-release checklist

- [ ] Refresh English screenshots in `docs/screenshots/` (`game-select.png`, `hero-list.png` at `>= 100` cols, `deadlock-build.png`, plus `lol-build.png`) and record `demo.gif` with `vhs docs/demo.tape`.
- [ ] Push `feature/v0.2.3`, open PR to `master`, verify CI passes on Linux, macOS, and Windows.
- [ ] Merge PR and tag `v0.2.3` (GoReleaser publishes binaries, `.deb`/`.rpm`, and `checksums.txt`).
- [ ] Configure `HOMEBREW_TAP_TOKEN` and `SCOOP_BUCKET_TOKEN` fine-grained PAT secrets in repository Settings → Secrets and variables → Actions.
- [ ] Run *Actions → Publish packages* for `v0.2.3` (`targets: homebrew,scoop`), then run *Actions → Verify package install* (`expected_version: 0.2.3`).
- [ ] Update GitHub repository description, topics, and social preview banner.
- [ ] After `v0.2.3` is stable, fork `microsoft/winget-pkgs`, configure `WINGET_TOKEN`, and submit `Eion21.MOBATUI`.
