package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/deadlock"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// ─── Messages & async commands ─────────────────────────────────────

type communityBuildsLoadedMsg struct {
	heroID int
	builds []deadlock.CommunityBuild
	err    error
}

type leaderboardLoadedMsg struct {
	region  deadlock.LeaderboardRegion
	heroID  int
	entries []deadlock.LeaderboardEntry
	err     error
}

type playerSearchLoadedMsg struct {
	query    string
	profiles []deadlock.SteamProfile
	err      error
}

type playerProfileLoadedMsg struct {
	accountID int64
	profile   *deadlock.PlayerProfile
	err       error
}

func loadCommunityBuildsCmd(loader func(context.Context, int, string, int) ([]deadlock.CommunityBuild, error), heroID int, search string, limit int) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return communityBuildsLoadedMsg{
				heroID: heroID,
				err:    fmt.Errorf("%s", i18n.Pick("cargador de builds comunitarias no disponible", "community builds loader unavailable")),
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		builds, err := loader(ctx, heroID, search, limit)
		return communityBuildsLoadedMsg{heroID: heroID, builds: builds, err: err}
	}
}

func loadLeaderboardCmd(loader func(context.Context, deadlock.LeaderboardRegion, int) ([]deadlock.LeaderboardEntry, error), region deadlock.LeaderboardRegion, heroID int) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return leaderboardLoadedMsg{
				region: region,
				heroID: heroID,
				err:    fmt.Errorf("%s", i18n.Pick("cargador de leaderboards no disponible", "leaderboard loader unavailable")),
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		entries, err := loader(ctx, region, heroID)
		return leaderboardLoadedMsg{region: region, heroID: heroID, entries: entries, err: err}
	}
}

func searchPlayersCmd(loader func(context.Context, string, int) ([]deadlock.SteamProfile, error), query string, limit int) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return playerSearchLoadedMsg{
				query: query,
				err:   fmt.Errorf("%s", i18n.Pick("búsqueda de jugadores no disponible", "player search unavailable")),
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		profiles, err := loader(ctx, query, limit)
		return playerSearchLoadedMsg{query: query, profiles: profiles, err: err}
	}
}

func loadPlayerProfileCmd(loader func(context.Context, int64) (*deadlock.PlayerProfile, error), accountID int64) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return playerProfileLoadedMsg{
				accountID: accountID,
				err:       fmt.Errorf("%s", i18n.Pick("cargador de perfiles no disponible", "player profile loader unavailable")),
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		prof, err := loader(ctx, accountID)
		return playerProfileLoadedMsg{accountID: accountID, profile: prof, err: err}
	}
}

func friendlyDeadlockErr(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, deadlock.ErrAPIBusy) {
		return i18n.Pick(
			"API de Deadlock ocupada (503/504). Intenta de nuevo en unos segundos (r).",
			"Deadlock API is busy (503/504). Retry in a moment (r).",
		)
	}
	if errors.Is(err, deadlock.ErrNotFound) {
		return i18n.Pick(
			"No se encontraron datos para esa consulta.",
			"No data found for that query.",
		)
	}
	return err.Error()
}

// ─── Detail tab: Community Builds ──────────────────────────────────

func (d detailView) isCommunityTab() bool {
	return d.session != nil && d.session.Game == model.GameDeadlock && d.tab == 4
}

func (d detailView) heroID() int {
	if b := d.CurrentBuild(); b != nil && b.ChampionID > 0 {
		return b.ChampionID
	}
	if d.session != nil && d.champ != nil {
		if info, ok := d.session.Names.Heroes[d.champ.Key]; ok {
			return info.ID
		}
	}
	return 0
}

func (d detailView) activeCommunityBuilds() []deadlock.CommunityBuild {
	hid := d.heroID()
	if hid > 0 && d.session != nil && d.session.CommunityBuilds != nil {
		if list, ok := d.session.CommunityBuilds[hid]; ok {
			return list
		}
	}
	return d.commBuilds
}

func (d detailView) communityBuildsView() string {
	if d.commLoading {
		return stDim.Render(i18n.Pick(
			"Cargando builds comunitarias desde deadlock-api.com…",
			"Loading community builds from deadlock-api.com…",
		))
	}
	if d.commErr != "" {
		return stWinrateBad.Render(d.commErr) + "\n\n" +
			stDim.Render(i18n.Pick("Pulsa r para reintentar.", "Press r to retry."))
	}
	builds := d.activeCommunityBuilds()
	if len(builds) == 0 {
		return stDim.Render(i18n.Pick(
			"Sin builds comunitarias cargadas. Pulsa r para consultar deadlock-api.com.",
			"No community builds loaded yet. Press r to query deadlock-api.com.",
		))
	}

	idx := max(0, min(len(builds)-1, d.commIdx))
	sel := builds[idx]

	renderList := func(lw int) string {
		lines := []string{stSection.Render(i18n.Pick("BUILDS DE LA COMUNIDAD", "COMMUNITY BUILDS"))}
		for i, b := range builds {
			prefix := "  "
			meta := fmt.Sprintf("★ %s", nThousand(b.Favorites))
			if b.AuthorName != "" {
				meta += " · " + b.AuthorName
			}
			title := truncate(b.Name, max(12, lw-4))
			if i == idx {
				prefix = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ ")
				title = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render(title)
			} else {
				title = stKeyName.Render(title)
			}
			lines = append(lines, prefix+title, "  "+stDim.Render(truncate(meta, max(10, lw-4))))
		}
		return lipgloss.NewStyle().Width(lw).Render(strings.Join(lines, "\n"))
	}

	renderDetail := func(rw int) string {
		lines := []string{
			stTitle.Render(truncate(sel.Name, rw)),
		}
		var meta []string
		meta = append(meta, fmt.Sprintf("★ %s %s", nThousand(sel.Favorites), i18n.Pick("favs", "favs")))
		if sel.Version > 0 {
			meta = append(meta, fmt.Sprintf("v%d", sel.Version))
		}
		if sel.AuthorName != "" {
			meta = append(meta, i18n.Pick("por ", "by ")+sel.AuthorName)
		}
		lines = append(lines, stDim.Render(truncate(strings.Join(meta, " · "), rw)))
		if len(sel.SkillPriority) > 0 {
			parts := make([]string, 0, len(sel.SkillPriority))
			for _, r := range sel.SkillPriority {
				parts = append(parts, string(r))
			}
			lines = append(lines, stValue.Render(i18n.Pick("Habilidades: ", "Skills: ")+strings.Join(parts, " > ")))
		}
		if sel.Description != "" {
			desc := strings.Join(strings.Fields(sel.Description), " ")
			lines = append(lines, "", stDim.Render(truncate(desc, rw*2)))
		}
		for _, cat := range sel.Categories {
			lines = append(lines, "", stSection.Render(truncate(strings.ToUpper(cat.Name), rw)))
			if len(cat.Mods) == 0 {
				continue
			}
			var row []string
			for _, m := range cat.Mods {
				label := m.Name
				if m.Cost > 0 {
					label += fmt.Sprintf(" (%d)", m.Cost)
				}
				row = append(row, label)
			}
			wrapped := lipgloss.NewStyle().Width(max(20, rw)).Render(strings.Join(row, " · "))
			lines = append(lines, stKeyName.Render(wrapped))
		}
		return lipgloss.NewStyle().Width(rw).Render(strings.Join(lines, "\n"))
	}

	availW := max(40, d.width-6)
	if availW >= 94 {
		leftW := availW * 38 / 100
		rightW := max(26, availW-leftW-4)
		return lipgloss.JoinHorizontal(lipgloss.Top, renderList(leftW), "  │  ", renderDetail(rightW))
	}
	return renderList(availW) + "\n\n" + renderDetail(availW)
}

// ─── Screen: Deadlock Leaderboards ─────────────────────────────────

type leaderboardView struct {
	region   deadlock.LeaderboardRegion
	heroID   int
	heroName string
	entries  []deadlock.LeaderboardEntry
	cursor   int
	loading  bool
	err      string
}

func (v *leaderboardView) clamp() {
	if len(v.entries) == 0 {
		v.cursor = 0
		return
	}
	if v.cursor >= len(v.entries) {
		v.cursor = len(v.entries) - 1
	}
	if v.cursor < 0 {
		v.cursor = 0
	}
}

func (v leaderboardView) View(a App) string {
	w := a.width
	if w <= 0 {
		w = 100
	}
	innerW := max(30, w-6)

	var pills []string
	for _, r := range deadlock.AllRegions {
		var p string
		if r == v.region {
			p = stPillActive.Render(r.ShortLabel())
		} else {
			p = stPillInactive.Render(r.ShortLabel())
		}
		pills = append(pills, zoneMgr.Mark("lb-region:"+string(r), p))
	}
	header := stTitle.Render(i18n.Pick("🏆 LEADERBOARD · Deadlock", "🏆 LEADERBOARD · Deadlock"))
	if v.heroName != "" {
		header += stValue.Render(" · " + v.heroName)
	}
	lines := []string{header, strings.Join(pills, " ") + "  " + stDim.Render(i18n.Pick("(1-5 / [] región · h global)", "(1-5 / [] region · h global)"))}

	if v.loading {
		lines = append(lines, "", stDim.Render(i18n.Pick("Cargando ranking…", "Loading leaderboard…")))
	} else if v.err != "" {
		lines = append(lines, "", stWinrateBad.Render(truncate(v.err, innerW)), "", stDim.Render(i18n.Pick("Pulsa r para reintentar.", "Press r to retry.")))
	} else if len(v.entries) == 0 {
		lines = append(lines, "", stDim.Render(i18n.Pick("Sin entradas en este ranking.", "No entries in this leaderboard.")))
	} else {
		maxRows := min(18, max(6, a.height-10))
		start := 0
		if v.cursor >= maxRows {
			start = v.cursor - maxRows + 1
		}
		end := min(len(v.entries), start+maxRows)
		lines = append(lines, "")
		for i := start; i < end; i++ {
			e := v.entries[i]
			heroes := ""
			if len(e.TopHeroNames) > 0 {
				heroes = " · " + strings.Join(e.TopHeroNames[:min(3, len(e.TopHeroNames))], ", ")
			}
			jump := ""
			if e.AccountID > 0 {
				jump = " →"
			}
			row := truncate(fmt.Sprintf("#%-4d %-22s%s%s", e.Rank, e.AccountName, heroes, jump), max(20, innerW-4))
			if i == v.cursor {
				lines = append(lines, lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ "+row))
			} else {
				lines = append(lines, "  "+stKeyName.Render(row))
			}
		}
		lines = append(lines, "", stDim.Render(fmt.Sprintf(
			i18n.Pick("%d jugadores · enter abrir perfil · esc volver", "%d players · enter open profile · esc back"),
			len(v.entries),
		)))
	}

	box := stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
	return zoneMgr.Scan(box)
}

// ─── Screen: Deadlock Player Profile ───────────────────────────────

type playerProfileView struct {
	searching     bool
	query         string
	searchResults []deadlock.SteamProfile
	searchCursor  int
	profile       *deadlock.PlayerProfile
	tab           int // 0 Overview · 1 Matches · 2 Mates & Enemies
	heroCursor    int
	loading       bool
	err           string
}

func (v *playerProfileView) openSearch(initial string) {
	v.searching = true
	v.query = initial
	v.searchCursor = 0
}

func (v *playerProfileView) closeSearch() {
	v.searching = false
	v.searchResults = nil
	v.searchCursor = 0
}

func (v *playerProfileView) handleSearchKey(msg tea.KeyMsg) (submitQuery string, pickedID int64, closed bool) {
	s := msg.String()
	rs := []rune(s)
	switch {
	case s == "esc":
		v.closeSearch()
		return "", 0, true
	case s == "up":
		if v.searchCursor > 0 {
			v.searchCursor--
		}
	case s == "down":
		if v.searchCursor < len(v.searchResults)-1 {
			v.searchCursor++
		}
	case s == "enter":
		if len(v.searchResults) > 0 && v.searchCursor >= 0 && v.searchCursor < len(v.searchResults) {
			id := v.searchResults[v.searchCursor].AccountID
			v.closeSearch()
			return "", id, false
		}
		q := strings.TrimSpace(v.query)
		if q != "" {
			if id, ok := deadlock.ParseSteamAccountID(q); ok {
				v.closeSearch()
				return "", id, false
			}
			return q, 0, false
		}
	case s == "backspace":
		if buf := []rune(v.query); len(buf) > 0 {
			v.query = string(buf[:len(buf)-1])
			v.searchResults = nil
			v.searchCursor = 0
		}
	case len(rs) == 1 && (unicode.IsLetter(rs[0]) || unicode.IsDigit(rs[0]) || rs[0] == ' ' || rs[0] == '_' || rs[0] == '-' || rs[0] == ':' || rs[0] == '[' || rs[0] == ']' || rs[0] == '.' || rs[0] == '?'):
		v.query += s
		v.searchResults = nil
		v.searchCursor = 0
	}
	return "", 0, false
}

func (v playerProfileView) View(a App) string {
	w := a.width
	if w <= 0 {
		w = 100
	}
	innerW := max(30, w-6)

	var lines []string
	if v.searching {
		lines = append(lines,
			stTitle.Render(i18n.Pick("👤 BUSCAR JUGADOR · Deadlock", "👤 SEARCH PLAYER · Deadlock")),
			"",
			stValue.Render(i18n.Pick("nombre o SteamID: ", "name or SteamID: "))+v.query+stDim.Render("▏"),
			stDim.Render(truncate(i18n.Pick("enter buscar/abrir · ↑↓ elegir · esc cancelar", "enter search/open · ↑↓ select · esc cancel"), innerW)),
		)
		if v.loading {
			lines = append(lines, "", stDim.Render(i18n.Pick("Buscando…", "Searching…")))
		}
		if v.err != "" {
			lines = append(lines, "", stWinrateBad.Render(truncate(v.err, innerW)))
		}
		if len(v.searchResults) > 0 {
			lines = append(lines, "")
			for i, sp := range v.searchResults[:min(10, len(v.searchResults))] {
				row := fmt.Sprintf("%s (%d)", sp.PersonaName, sp.AccountID)
				if sp.RankName != "" {
					row += " · " + sp.RankName
				}
				if sp.MatchesLast30d > 0 {
					row += fmt.Sprintf(" · %d %s", sp.MatchesLast30d, i18n.Pick("partidas/30d", "games/30d"))
				}
				row = truncate(row, max(16, innerW-4))
				if i == v.searchCursor {
					lines = append(lines, lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ "+row))
				} else {
					lines = append(lines, "  "+stKeyName.Render(row))
				}
			}
		}
		return stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
	}

	if v.loading {
		lines = append(lines, stTitle.Render(i18n.Pick("👤 PERFIL · Deadlock", "👤 PROFILE · Deadlock")), "", stDim.Render(i18n.Pick("Cargando perfil…", "Loading profile…")))
		return stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
	}
	if v.err != "" && v.profile == nil {
		lines = append(lines,
			stTitle.Render(i18n.Pick("👤 PERFIL · Deadlock", "👤 PROFILE · Deadlock")),
			"",
			stWinrateBad.Render(truncate(v.err, innerW)),
			"",
			stDim.Render(i18n.Pick("/ buscar jugador · r reintentar · esc volver", "/ search player · r retry · esc back")),
		)
		return stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
	}
	if v.profile == nil {
		lines = append(lines,
			stTitle.Render(i18n.Pick("👤 PERFIL · Deadlock", "👤 PROFILE · Deadlock")),
			"",
			stDim.Render(i18n.Pick("Pulsa / para buscar por nombre o SteamID3/SteamID64.", "Press / to search by name or SteamID3/SteamID64.")),
		)
		return stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
	}

	p := v.profile
	saved := ""
	if a.cfg.DeadlockAccountID == p.AccountID {
		saved = " ★"
	}
	lines = append(lines, stTitle.Render(truncate(fmt.Sprintf("👤 %s%s (%d)", p.PersonaName, saved, p.AccountID), innerW)))
	var meta []string
	if p.RankName != "" {
		meta = append(meta, p.RankName)
	}
	if p.WinStreak > 0 {
		meta = append(meta, fmt.Sprintf("%s %d", i18n.Pick("racha", "streak"), p.WinStreak))
	}
	if p.MatchesLast30d > 0 {
		meta = append(meta, fmt.Sprintf("%d %s", p.MatchesLast30d, i18n.Pick("partidas/30d", "games/30d")))
	}
	if len(meta) > 0 {
		lines = append(lines, stValue.Render(truncate(strings.Join(meta, " · "), innerW)))
	}
	if len(p.PartialWarnings) > 0 {
		lines = append(lines, stDim.Render(truncate("⚠ "+strings.Join(p.PartialWarnings, " · "), innerW)))
	}

	tabNames := []string{
		i18n.Pick("1 Resumen", "1 Overview"),
		i18n.Pick("2 Partidas", "2 Matches"),
		i18n.Pick("3 Aliados/Rivales", "3 Mates/Enemies"),
	}
	var tabParts []string
	for i, t := range tabNames {
		if i == v.tab {
			tabParts = append(tabParts, stPillActive.Render(t))
		} else {
			tabParts = append(tabParts, stPillInactive.Render(t))
		}
	}
	lines = append(lines, "", strings.Join(tabParts, " "), "")

	switch v.tab {
	case 0:
		lines = append(lines, stSection.Render(i18n.Pick("HÉROES MÁS JUGADOS", "TOP HEROES")))
		if len(p.HeroStats) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin estadísticas de héroes.", "No hero stats available.")))
		} else {
			limit := min(8, len(p.HeroStats))
			for i := 0; i < limit; i++ {
				hs := p.HeroStats[i]
				row := truncate(fmt.Sprintf("%-16s %3dg · WR %s · KDA %.2f", hs.HeroName, hs.Matches, pct(hs.WinRate), hs.KDA), max(20, innerW-4))
				if i == v.heroCursor {
					lines = append(lines, lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ "+row))
				} else {
					lines = append(lines, "  "+stKeyName.Render(row))
				}
			}
		}
		if len(p.RecentMatches) > 0 {
			lines = append(lines, "", stSection.Render(i18n.Pick("ÚLTIMAS PARTIDAS", "LATEST MATCHES")))
			for _, m := range p.RecentMatches[:min(5, len(p.RecentMatches))] {
				res := "L"
				if m.Won {
					res = "W"
				}
				row := fmt.Sprintf("[%s] %-14s %d/%d/%d · %s", res, m.HeroName, m.Kills, m.Deaths, m.Assists, formatMatchClock(float64(m.DurationS)))
				lines = append(lines, "  "+stDim.Render(truncate(row, innerW-2)))
			}
		}
	case 1:
		lines = append(lines, stSection.Render(i18n.Pick("HISTORIAL RECIENTE", "RECENT MATCHES")))
		if len(p.RecentMatches) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin partidas recientes.", "No recent matches.")))
		} else {
			for _, m := range p.RecentMatches {
				res := stWinrateBad.Render("L")
				if m.Won {
					res = wrStyle(0.56, 1000).Render("W")
				}
				delta := ""
				if m.RankedDelta != 0 {
					delta = fmt.Sprintf(" %+d", m.RankedDelta)
				}
				txt := fmt.Sprintf("%-14s %d/%d/%d · %s · %s%s", m.HeroName, m.Kills, m.Deaths, m.Assists, nThousand(m.NetWorth), formatMatchClock(float64(m.DurationS)), delta)
				lines = append(lines, " "+res+" "+stKeyName.Render(truncate(txt, max(16, innerW-5))))
			}
		}
	default:
		lines = append(lines, stSection.Render(i18n.Pick("ALIADOS FRECUENTES", "TOP TEAMMATES")))
		if len(p.TopMates) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin datos.", "No data.")))
		} else {
			for _, r := range p.TopMates {
				lines = append(lines, "  "+stKeyName.Render(truncate(fmt.Sprintf("%-20s %3dg · WR %s", r.PersonaName, r.Matches, pct(r.WinRate)), innerW-2)))
			}
		}
		lines = append(lines, "", stSection.Render(i18n.Pick("RIVALES FRECUENTES", "TOP OPPONENTS")))
		if len(p.TopEnemies) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin datos.", "No data.")))
		} else {
			for _, r := range p.TopEnemies {
				lines = append(lines, "  "+stKeyName.Render(truncate(fmt.Sprintf("%-20s %3dg · WR %s", r.PersonaName, r.Matches, pct(r.WinRate)), innerW-2)))
			}
		}
	}

	return stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(strings.Join(lines, "\n")))
}

// ─── CLI plain/color formatters ────────────────────────────────────

// FormatCommunityBuildsText formats community builds for CLI stdout.
func FormatCommunityBuildsText(heroName string, builds []deadlock.CommunityBuild, color bool) string {
	paint := func(st lipgloss.Style, s string) string {
		if !color {
			return s
		}
		return st.Render(s)
	}
	var out strings.Builder
	out.WriteString(paint(stTitle, fmt.Sprintf("%s — %s", heroName, i18n.Pick("Builds de la comunidad (Deadlock)", "Community Builds (Deadlock)"))) + "\n")
	if len(builds) == 0 {
		out.WriteString(paint(stDim, i18n.Pick("Sin builds encontradas.", "No builds found.")) + "\n")
		return out.String()
	}
	for i, b := range builds {
		author := ""
		if b.AuthorName != "" {
			author = i18n.Pick(" · por ", " · by ") + b.AuthorName
		}
		out.WriteString(fmt.Sprintf("\n%d. %s  (★ %s%s · v%d)\n",
			i+1, paint(stKeyName, b.Name), nThousand(b.Favorites), author, b.Version))
		if b.Description != "" {
			desc := strings.Join(strings.Fields(b.Description), " ")
			out.WriteString("   " + paint(stDim, truncate(desc, 120)) + "\n")
		}
		for _, cat := range b.Categories {
			if len(cat.Mods) == 0 {
				continue
			}
			var items []string
			for _, m := range cat.Mods {
				items = append(items, m.Name)
			}
			out.WriteString(fmt.Sprintf("   [%s] %s\n", cat.Name, strings.Join(items, ", ")))
		}
	}
	return out.String()
}

// FormatLeaderboardText formats a Deadlock leaderboard for CLI stdout.
func FormatLeaderboardText(region deadlock.LeaderboardRegion, heroName string, entries []deadlock.LeaderboardEntry, limit int, color bool) string {
	paint := func(st lipgloss.Style, s string) string {
		if !color {
			return s
		}
		return st.Render(s)
	}
	var out strings.Builder
	title := fmt.Sprintf("Deadlock Leaderboard — %s", region)
	if heroName != "" {
		title += " (" + heroName + ")"
	}
	out.WriteString(paint(stTitle, title) + "\n")
	if len(entries) == 0 {
		out.WriteString(paint(stDim, i18n.Pick("Sin entradas.", "No entries.")) + "\n")
		return out.String()
	}
	n := len(entries)
	if limit > 0 && limit < n {
		n = limit
	}
	for _, e := range entries[:n] {
		heroes := ""
		if len(e.TopHeroNames) > 0 {
			heroes = " · " + strings.Join(e.TopHeroNames[:min(3, len(e.TopHeroNames))], ", ")
		}
		idTxt := ""
		if e.AccountID > 0 {
			idTxt = fmt.Sprintf("  [%d]", e.AccountID)
		}
		out.WriteString(fmt.Sprintf("  #%-4d %s%s%s\n", e.Rank, paint(stKeyName, e.AccountName), heroes, paint(stDim, idTxt)))
	}
	return out.String()
}

// FormatPlayerProfileText formats a Deadlock player profile for CLI stdout.
func FormatPlayerProfileText(p *deadlock.PlayerProfile, color bool) string {
	if p == nil {
		return ""
	}
	paint := func(st lipgloss.Style, s string) string {
		if !color {
			return s
		}
		return st.Render(s)
	}
	var out strings.Builder
	out.WriteString(paint(stTitle, fmt.Sprintf("%s (%d) — Deadlock", p.PersonaName, p.AccountID)) + "\n")
	var meta []string
	if p.RankName != "" {
		meta = append(meta, p.RankName)
	}
	if p.WinStreak > 0 {
		meta = append(meta, fmt.Sprintf("%s %d", i18n.Pick("racha", "streak"), p.WinStreak))
	}
	if p.MatchesLast30d > 0 {
		meta = append(meta, fmt.Sprintf("%d %s", p.MatchesLast30d, i18n.Pick("partidas/30d", "games/30d")))
	}
	if len(meta) > 0 {
		out.WriteString(paint(stDim, strings.Join(meta, " · ")) + "\n")
	}
	for _, w := range p.PartialWarnings {
		out.WriteString(paint(stDim, "⚠ "+w) + "\n")
	}
	if len(p.HeroStats) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("HÉROES MÁS JUGADOS", "TOP HEROES")) + "\n")
		for _, hs := range p.HeroStats[:min(8, len(p.HeroStats))] {
			out.WriteString(fmt.Sprintf("  - %-16s %3dg · WR %s · KDA %.2f\n", hs.HeroName, hs.Matches, pct(hs.WinRate), hs.KDA))
		}
	}
	if len(p.RecentMatches) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("PARTIDAS RECIENTES", "RECENT MATCHES")) + "\n")
		for _, m := range p.RecentMatches[:min(8, len(p.RecentMatches))] {
			res := "L"
			if m.Won {
				res = "W"
			}
			out.WriteString(fmt.Sprintf("  [%s] %-14s %d/%d/%d · %s · %s\n",
				res, m.HeroName, m.Kills, m.Deaths, m.Assists, nThousand(m.NetWorth), formatMatchClock(float64(m.DurationS))))
		}
	}
	if len(p.TopMates) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("ALIADOS FRECUENTES", "TOP TEAMMATES")) + "\n")
		for _, r := range p.TopMates {
			out.WriteString(fmt.Sprintf("  - %-20s %3dg · WR %s\n", r.PersonaName, r.Matches, pct(r.WinRate)))
		}
	}
	if len(p.TopEnemies) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("RIVALES FRECUENTES", "TOP OPPONENTS")) + "\n")
		for _, r := range p.TopEnemies {
			out.WriteString(fmt.Sprintf("  - %-20s %3dg · WR %s\n", r.PersonaName, r.Matches, pct(r.WinRate)))
		}
	}
	return out.String()
}
