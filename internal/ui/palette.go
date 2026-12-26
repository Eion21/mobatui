package ui

import (
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/Eion21/mobatui/internal/game"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

type paletteAction struct {
	ID       string
	Category string
	Title    string
	Shortcut string
	Desc     string
}

type paletteModel struct {
	open     bool
	query    string
	all      []paletteAction
	filtered []paletteAction
	cursor   int
}

func (p *paletteModel) openWith(actions []paletteAction) {
	p.all = actions
	p.query = ""
	p.cursor = 0
	p.open = true
	p.refilter()
}

func (p *paletteModel) close() {
	p.open = false
	p.query = ""
	p.cursor = 0
}

func (p *paletteModel) refilter() {
	q := strings.ToLower(strings.TrimSpace(p.query))
	qNorm := normSearchKey(p.query)
	if q == "" {
		p.filtered = append([]paletteAction(nil), p.all...)
	} else {
		var out []paletteAction
		for _, act := range p.all {
			haystack := strings.ToLower(act.Title + " " + act.Category + " " + act.Desc + " " + act.Shortcut)
			hayNorm := normSearchKey(act.Title + " " + act.Category + " " + act.Desc)
			if strings.Contains(haystack, q) || (qNorm != "" && strings.Contains(hayNorm, qNorm)) {
				out = append(out, act)
			}
		}
		p.filtered = out
	}
	if p.cursor >= len(p.filtered) {
		p.cursor = max(0, len(p.filtered)-1)
	}
}

func (p *paletteModel) Update(msg tea.KeyMsg) (picked *paletteAction, closed bool) {
	s := msg.String()
	rs := []rune(s)
	switch {
	case s == "esc":
		p.close()
		return nil, true
	case s == "up":
		if p.cursor > 0 {
			p.cursor--
		}
	case s == "down":
		if p.cursor < len(p.filtered)-1 {
			p.cursor++
		}
	case s == "enter":
		if len(p.filtered) > 0 && p.cursor >= 0 && p.cursor < len(p.filtered) {
			act := p.filtered[p.cursor]
			p.close()
			return &act, true
		}
		p.close()
		return nil, true
	case s == "backspace":
		if buf := []rune(p.query); len(buf) > 0 {
			p.query = string(buf[:len(buf)-1])
			p.refilter()
		}
	case len(rs) == 1 && (unicode.IsLetter(rs[0]) || unicode.IsDigit(rs[0]) || rs[0] == ' ' || rs[0] == '-' || rs[0] == ':' || rs[0] == '*'):
		p.query += s
		p.refilter()
	}
	return nil, false
}

func (p paletteModel) View(w, h int) string {
	boxW := min(68, max(44, w-6))
	innerW := max(28, boxW-6)

	var lines []string
	lines = append(lines, stTitle.Render(i18n.Pick("⌘ ACCIONES", "⌘ ACTIONS")))
	lines = append(lines, stValue.Render(i18n.Pick("buscar comando: ", "type a command: "))+p.query+stDim.Render("▏"))
	lines = append(lines, lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW)))

	maxRows := min(12, max(5, h-10))
	if len(p.filtered) == 0 {
		lines = append(lines, stDim.Render(i18n.Pick("Sin acciones coincidentes.", "No matching actions.")))
	} else {
		start := 0
		if p.cursor >= maxRows {
			start = p.cursor - maxRows + 1
		}
		end := min(len(p.filtered), start+maxRows)
		for i := start; i < end; i++ {
			act := p.filtered[i]
			badge := ""
			badgeW := 0
			if act.Shortcut != "" {
				badge = stKeyBadge.Render(act.Shortcut)
				badgeW = lipgloss.Width(badge)
			}
			catTxt := truncate(act.Category, 9)
			catCol := fmt.Sprintf("%-9s", catTxt)
			prefix := "  "
			if i == p.cursor {
				prefix = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ ")
			}
			titleAvail := max(10, innerW-runewidth.StringWidth(prefix)-11-badgeW-1)
			titleStr := truncate(act.Title, titleAvail)
			pad := max(1, innerW-2-11-runewidth.StringWidth(titleStr)-badgeW)

			catStyled := stDim.Render(catCol)
			titleStyled := stKeyName.Render(titleStr)
			if i == p.cursor {
				titleStyled = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render(titleStr)
				catStyled = stValue.Render(catCol)
			}
			lines = append(lines, prefix+catStyled+"  "+titleStyled+strings.Repeat(" ", pad)+badge)
		}
		if p.cursor >= 0 && p.cursor < len(p.filtered) && p.filtered[p.cursor].Desc != "" {
			lines = append(lines, "", stDim.Render(truncate(p.filtered[p.cursor].Desc, innerW)))
		}
	}

	lines = append(lines, "", stDim.Render(i18n.Pick(
		"↑↓ elegir · enter ejecutar · esc cerrar",
		"↑↓ select · enter run · esc close",
	)))

	box := stPanel.Width(max(30, boxW-2)).MaxWidth(boxW).Render(keepPanelBG(strings.Join(lines, "\n")))
	return lipgloss.Place(max(w, boxW), max(h, 16), lipgloss.Center, lipgloss.Center, box)
}

func (a App) paletteActions() []paletteAction {
	catNav := i18n.Pick("NAVEGAR", "NAVIGATE")
	catFilt := i18n.Pick("FILTROS", "FILTERS")
	catBuild := "BUILD"
	catGlobal := "GLOBAL"

	switch a.screen {
	case screenPick:
		return []paletteAction{
			{ID: "open_lol", Category: catNav, Title: "League of Legends", Shortcut: "1", Desc: i18n.Pick("Abrir builds y rutas de LoL", "Open LoL builds and routes")},
			{ID: "open_deadlock", Category: catNav, Title: "Deadlock", Shortcut: "2", Desc: i18n.Pick("Abrir builds y tendencias de Deadlock", "Open Deadlock builds and trends")},
			{ID: "live_hud", Category: catNav, Title: i18n.Pick("HUD en vivo (LoL)", "Live Match HUD (LoL)"), Shortcut: "L", Desc: i18n.Pick("Seguir tu partida activa en 127.0.0.1:2999", "Track active match on 127.0.0.1:2999")},
			{ID: "deadlock_leaderboard", Category: catNav, Title: i18n.Pick("Leaderboards de Deadlock", "Deadlock Leaderboards"), Desc: i18n.Pick("Top jugadores por región y héroe", "Top players by region and hero")},
			{ID: "deadlock_player", Category: catNav, Title: i18n.Pick("Perfil de jugador (Deadlock)", "Player Profile (Deadlock)"), Desc: i18n.Pick("Buscar por nombre o SteamID", "Search by name or SteamID")},
			{ID: "toggle_monitor", Category: catGlobal, Title: i18n.Pick("Alternar monitor de juegos", "Toggle match monitor"), Shortcut: "m", Desc: i18n.Pick("Detectar LoL o Deadlock en segundo plano", "Detect running LoL or Deadlock client")},
			{ID: "reload_game", Category: catGlobal, Title: i18n.Pick("Recargar juego seleccionado", "Reload selected game"), Shortcut: "r", Desc: i18n.Pick("Saltar la caché en memoria y volver a cargar", "Skip in-memory cache and reload")},
			{ID: "help", Category: catGlobal, Title: i18n.Pick("Ver atajos de ayuda", "Open shortcut help"), Shortcut: "?", Desc: i18n.Pick("Mostrar la guía completa de teclas", "Show the full keyboard reference")},
		}
	case screenList:
		acts := []paletteAction{
			{ID: "compare", Category: catBuild, Title: i18n.Pick("Comparar build…", "Compare build…"), Shortcut: "=", Desc: i18n.Pick("Comparar el campeón seleccionado lado a lado", "Compare the selected champion side by side")},
			{ID: "item_search", Category: catBuild, Title: i18n.Pick("¿Quién usa este ítem?", "Who builds this item?"), Shortcut: ":", Desc: i18n.Pick("Buscar campeones/héroes por ítem", "Reverse lookup champions/heroes by item")},
			{ID: "toggle_fav", Category: catFilt, Title: i18n.Pick("Marcar / quitar favorito", "Toggle favorite"), Shortcut: "*", Desc: i18n.Pick("Guardar en tu champion pool", "Save to your champion pool")},
			{ID: "toggle_fav_only", Category: catFilt, Title: i18n.Pick("Alternar solo favoritos", "Toggle favorites only"), Shortcut: "ctrl+f", Desc: i18n.Pick("Mostrar únicamente favoritos", "Show only favorited entries")},
			{ID: "cycle_sort", Category: catFilt, Title: i18n.Pick("Cambiar orden de la lista", "Cycle sort order"), Shortcut: "tab", Desc: i18n.Pick("WR (Wilson) · Partidas · Nombre", "WR (Wilson) · Games · Name")},
		}
		if a.session != nil && a.session.Game == model.GameLoL {
			acts = append(acts, paletteAction{ID: "live_hud", Category: catNav, Title: i18n.Pick("HUD en vivo (LoL)", "Live Match HUD (LoL)"), Desc: i18n.Pick("Ver progreso de tu partida activa", "View live match progress")})
			if a.session.Queue.Effective() == model.QueueRanked {
				acts = append(acts,
					paletteAction{ID: "role_all", Category: catFilt, Title: i18n.Pick("Rol: Todos", "Role: All"), Shortcut: "0", Desc: i18n.Pick("Quitar filtro de carril", "Clear lane filter")},
					paletteAction{ID: "role_top", Category: catFilt, Title: i18n.Pick("Filtrar por TOP", "Filter by TOP"), Shortcut: "1"},
					paletteAction{ID: "role_jg", Category: catFilt, Title: i18n.Pick("Filtrar por JG", "Filter by JG"), Shortcut: "2"},
					paletteAction{ID: "role_mid", Category: catFilt, Title: i18n.Pick("Filtrar por MID", "Filter by MID"), Shortcut: "3"},
					paletteAction{ID: "role_bot", Category: catFilt, Title: i18n.Pick("Filtrar por ADC", "Filter by ADC"), Shortcut: "4"},
					paletteAction{ID: "role_sup", Category: catFilt, Title: i18n.Pick("Filtrar por SUP", "Filter by SUP"), Shortcut: "5"},
				)
			}
			acts = append(acts, lolModePaletteActions(a.session, catFilt)...)
		}
		if a.session != nil && a.session.Game == model.GameDeadlock {
			acts = append(acts,
				paletteAction{ID: "deadlock_leaderboard", Category: catNav, Title: i18n.Pick("Leaderboards de Deadlock", "Deadlock Leaderboards")},
				paletteAction{ID: "deadlock_player", Category: catNav, Title: i18n.Pick("Perfil de jugador (Deadlock)", "Player Profile (Deadlock)")},
			)
		}
		acts = append(acts,
			paletteAction{ID: "back_pick", Category: catNav, Title: i18n.Pick("Cambiar de juego", "Switch game"), Shortcut: "esc"},
			paletteAction{ID: "help", Category: catGlobal, Title: i18n.Pick("Ver atajos de ayuda", "Open shortcut help"), Shortcut: "?"},
		)
		return acts
	case screenDetail:
		acts := []paletteAction{}
		if a.session != nil && a.session.Game == model.GameLoL {
			acts = append(acts, paletteAction{ID: "live_hud", Category: catNav, Title: i18n.Pick("HUD en vivo (LoL)", "Live Match HUD (LoL)"), Shortcut: "L"})
			if a.session.Queue.Effective() == model.QueueRanked {
				acts = append(acts, paletteAction{ID: "counter_build", Category: catBuild, Title: i18n.Pick("Build contra rival…", "Counter build vs enemy…"), Shortcut: "b", Desc: i18n.Pick("Cargar ítems y runas contra un campeón", "Load items and runes against an enemy")})
				if a.detail.matchupBuild != nil {
					acts = append(acts, paletteAction{ID: "clear_matchup", Category: catBuild, Title: i18n.Pick("Volver a build general", "Back to standard build"), Shortcut: "esc"})
				}
			}
		}
		if a.session != nil && a.session.Game == model.GameDeadlock {
			acts = append(acts,
				paletteAction{ID: "deadlock_community", Category: catBuild, Title: i18n.Pick("Builds comunitarias", "Community builds"), Shortcut: "b", Desc: i18n.Pick("Abrir pestaña Comunidad de este héroe", "Open Community tab for this hero")},
				paletteAction{ID: "deadlock_hero_leaderboard", Category: catNav, Title: i18n.Pick("Leaderboard de este héroe", "Hero leaderboard"), Shortcut: "L"},
				paletteAction{ID: "deadlock_leaderboard", Category: catNav, Title: i18n.Pick("Leaderboard regional", "Regional leaderboard")},
				paletteAction{ID: "deadlock_player", Category: catNav, Title: i18n.Pick("Perfil de jugador", "Player profile"), Shortcut: "P"},
			)
		}
		acts = append(acts,
			paletteAction{ID: "compare", Category: catBuild, Title: i18n.Pick("Comparar build…", "Compare build…"), Shortcut: "c", Desc: i18n.Pick("Elegir otro campeón/héroe para comparar", "Pick another champion/hero to compare")},
			paletteAction{ID: "copy_md", Category: catBuild, Title: i18n.Pick("Copiar build (Markdown)", "Copy build (Markdown)"), Shortcut: "y", Desc: i18n.Pick("Copiar resumen limpio al portapapeles", "Copy clean summary to clipboard")},
			paletteAction{ID: "export_build", Category: catBuild, Title: i18n.Pick("Exportar build (JSON)", "Export build (JSON)"), Shortcut: "e", Desc: i18n.Pick("Item Set oficial en LoL o JSON en Deadlock", "Official LoL Item Set or Deadlock JSON")},
			paletteAction{ID: "toggle_fav", Category: catFilt, Title: i18n.Pick("Marcar / quitar favorito", "Toggle favorite"), Shortcut: "f"},
			paletteAction{ID: "item_search", Category: catBuild, Title: i18n.Pick("¿Quién usa un ítem?", "Who builds an item?"), Shortcut: ":"},
		)
		if a.detail.champ != nil && len(a.detail.champ.Roles) > 1 {
			acts = append(acts, paletteAction{ID: "next_role", Category: catNav, Title: i18n.Pick("Siguiente rol", "Next role"), Shortcut: "r"})
		}
		acts = append(acts, paletteAction{ID: "cycle_art", Category: catGlobal, Title: i18n.Pick("Cambiar modo de retrato", "Cycle portrait mode"), Shortcut: "a"})
		if a.session != nil && a.session.Game == model.GameDeadlock {
			acts = append(acts, paletteAction{ID: "toggle_upgrades", Category: catFilt, Title: i18n.Pick("Plegar/desplegar mejoras", "Toggle upgrade cards"), Shortcut: "u"})
		}
		if a.session != nil && a.session.Game == model.GameLoL {
			if a.detail.champ != nil {
				if cb := a.detail.CurrentBuild(); cb != nil && cb.Role == model.RoleBottom {
					acts = append(acts, paletteAction{ID: "toggle_mission", Category: catFilt, Title: i18n.Pick("Misión BOT (antes/después)", "BOT quest (pre/post)"), Shortcut: "M"})
				}
			}
			acts = append(acts, lolModePaletteActions(a.session, catFilt)...)
		}
		acts = append(acts,
			paletteAction{ID: "back_list", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
			paletteAction{ID: "help", Category: catGlobal, Title: i18n.Pick("Ver atajos de ayuda", "Open shortcut help"), Shortcut: "?"},
		)
		return acts
	case screenCompare:
		return []paletteAction{
			{ID: "pick_right", Category: catBuild, Title: i18n.Pick("Cambiar build derecha", "Pick right build"), Shortcut: "c"},
			{ID: "swap_sides", Category: catBuild, Title: i18n.Pick("Intercambiar lados", "Swap sides"), Shortcut: "x"},
			{ID: "copy_compare", Category: catBuild, Title: i18n.Pick("Copiar comparación", "Copy comparison"), Shortcut: "y"},
			{ID: "back", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
		}
	case screenItemSearch:
		return []paletteAction{
			{ID: "back", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
		}
	case screenLiveHUD:
		return []paletteAction{
			{ID: "live_refresh", Category: catGlobal, Title: i18n.Pick("Actualizar partida en vivo", "Refresh live match"), Shortcut: "r"},
			{ID: "back", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
		}
	case screenLeaderboard:
		return []paletteAction{
			{ID: "lb_global", Category: catFilt, Title: i18n.Pick("Ver ranking global de la región", "Show global regional leaderboard"), Shortcut: "h"},
			{ID: "deadlock_player", Category: catNav, Title: i18n.Pick("Buscar jugador", "Search player")},
			{ID: "back", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
		}
	case screenPlayerProfile:
		return []paletteAction{
			{ID: "player_search", Category: catNav, Title: i18n.Pick("Buscar jugador…", "Search player…"), Shortcut: "/"},
			{ID: "player_save", Category: catFilt, Title: i18n.Pick("Guardar mi SteamID", "Save my SteamID"), Shortcut: "s"},
			{ID: "deadlock_leaderboard", Category: catNav, Title: i18n.Pick("Leaderboards de Deadlock", "Deadlock Leaderboards")},
			{ID: "back", Category: catNav, Title: i18n.Pick("Volver", "Back"), Shortcut: "esc"},
		}
	}
	return []paletteAction{
		{ID: "help", Category: catGlobal, Title: i18n.Pick("Ver atajos de ayuda", "Open shortcut help"), Shortcut: "?"},
	}
}

func (a App) execPaletteAction(id string) (App, tea.Cmd) {
	switch id {
	case "help":
		a.showHelp = true
		return a, nil
	case "open_lol":
		a.pickIdx = 0
		return a.updatePick(tea.KeyMsg{Type: tea.KeyEnter})
	case "open_deadlock":
		if len(game.All) > 1 {
			a.pickIdx = 1
		}
		return a.updatePick(tea.KeyMsg{Type: tea.KeyEnter})
	case "toggle_monitor":
		a.cfg.MonitorOff = !a.cfg.MonitorOff
		a.cfg.Save()
		if a.cfg.MonitorOff {
			a.stopMonitor()
			return a, toastCmd(i18n.Pick("Monitor de juegos: desactivado", "Match monitor: off"))
		}
		cmd := a.startMonitor()
		return a, tea.Batch(cmd, toastCmd(i18n.Pick("Monitor de juegos: activo", "Match monitor: on")))
	case "reload_game":
		return a.updatePick(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	case "compare":
		if a.screen == screenDetail && a.session != nil && a.detail.champ != nil {
			a.compare = newCompareView(a.session, a.detail.champ, a.detail.roleIdx, screenDetail, a.width, a.height)
			a.screen = screenCompare
			return a, nil
		}
		if e := a.list.SelectedChampion(); e != nil && a.session != nil {
			roleIdx := e.MainRoleIdx()
			if rf := a.list.RoleFilter(); rf != "" {
				for i, r := range e.Roles {
					if r == rf {
						roleIdx = i
						break
					}
				}
			}
			a.compare = newCompareView(a.session, e, roleIdx, screenList, a.width, a.height)
			a.screen = screenCompare
			return a, nil
		}
	case "item_search":
		if a.session != nil {
			a.itemSearch = newItemSearchInteractive(a.session, a.screen, a.width, a.height)
			a.screen = screenItemSearch
			return a, nil
		}
	case "toggle_fav":
		if a.screen == screenDetail && a.session != nil && a.detail.champ != nil {
			added := a.cfg.ToggleFavorite(string(a.session.Game), a.detail.champ.Key)
			a.cfg.Save()
			a.detail.favorite = added
			a.list.SetFavorites(a.cfg.FavoritesFor(string(a.session.Game)))
			if added {
				return a, toastCmd(i18n.Pickf("★ %s añadido a favoritos", "★ %s added to favorites", a.detail.champ.Name))
			}
			return a, toastCmd(i18n.Pickf("%s quitado de favoritos", "%s removed from favorites", a.detail.champ.Name))
		}
		if e := a.list.SelectedChampion(); e != nil && a.session != nil {
			added := a.cfg.ToggleFavorite(string(a.session.Game), e.Key)
			a.cfg.Save()
			a.list.SetFavorites(a.cfg.FavoritesFor(string(a.session.Game)))
			if added {
				return a, toastCmd(i18n.Pickf("★ %s añadido a favoritos", "★ %s added to favorites", e.Name))
			}
			return a, toastCmd(i18n.Pickf("%s quitado de favoritos", "%s removed from favorites", e.Name))
		}
	case "toggle_fav_only":
		if a.list.ToggleFavOnly() {
			return a, toastCmd(i18n.Pick("Solo favoritos", "Favorites only"))
		}
		return a, toastCmd(i18n.Pick("Todos", "All"))
	case "cycle_sort":
		mode := a.list.CycleSort()
		a.cfg.SortMode = a.list.sortMode
		a.cfg.Save()
		return a, toastCmd(i18n.Pick("Orden: ", "Sort: ") + mode)
	case "role_all":
		a.list.SetRoleFilter("")
		return a, toastCmd(i18n.Pick("Rol: Todos", "Role: All"))
	case "role_top":
		a.list.SetRoleFilter(model.RoleTop)
		return a, toastCmd(i18n.Pick("Rol: TOP", "Role: TOP"))
	case "role_jg":
		a.list.SetRoleFilter(model.RoleJungle)
		return a, toastCmd(i18n.Pick("Rol: JG", "Role: JG"))
	case "role_mid":
		a.list.SetRoleFilter(model.RoleMiddle)
		return a, toastCmd(i18n.Pick("Rol: MID", "Role: MID"))
	case "role_bot":
		a.list.SetRoleFilter(model.RoleBottom)
		return a, toastCmd(i18n.Pick("Rol: ADC", "Role: ADC"))
	case "role_sup":
		a.list.SetRoleFilter(model.RoleSupport)
		return a, toastCmd(i18n.Pick("Rol: SUP", "Role: SUP"))
	case "copy_md":
		if cb := a.detail.CurrentBuild(); cb != nil && a.session != nil && a.detail.champ != nil {
			var base *model.CleanBuild
			if a.detail.matchupBuild != nil {
				base = a.detail.baseBuild()
			}
			md := FormatQuickBuildMarkdownWithDiff(a.session, a.detail.champ, cb, base)
			if _, err := copyToClipboard(md); err != nil {
				return a, toastCmd(err.Error())
			}
			return a, toastCmd(i18n.Pick("Build copiada al portapapeles", "Build copied to clipboard"))
		}
	case "export_build":
		if cb := a.detail.CurrentBuild(); cb != nil && a.session != nil && a.detail.champ != nil {
			name, err := exportDetailBuild(a.session, a.detail.champ, cb, ".")
			if err != nil {
				return a, toastCmd(err.Error())
			}
			return a, toastCmd(i18n.Pick("Exportado: ", "Exported: ") + name)
		}
	case "next_role":
		var cmd tea.Cmd
		a.detail, cmd = a.detail.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
		return a, cmd
	case "cycle_art":
		var cmd tea.Cmd
		a.detail, cmd = a.detail.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
		return a, cmd
	case "toggle_upgrades":
		var cmd tea.Cmd
		a.detail, cmd = a.detail.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
		return a, cmd
	case "toggle_mission":
		var cmd tea.Cmd
		a.detail, cmd = a.detail.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'M'}})
		return a, cmd
	case "pick_right":
		var cmd tea.Cmd
		a.compare, cmd, _ = a.compare.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
		return a, cmd
	case "swap_sides":
		var cmd tea.Cmd
		a.compare, cmd, _ = a.compare.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
		return a, cmd
	case "copy_compare":
		var cmd tea.Cmd
		a.compare, cmd, _ = a.compare.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
		return a, cmd
	case "back_pick":
		a.screen = screenPick
		a.session = nil
		return a, nil
	case "back_list":
		if len(a.detailHistory) > 0 {
			last := a.detailHistory[len(a.detailHistory)-1]
			a.detailHistory = a.detailHistory[:len(a.detailHistory)-1]
			if prev := a.findChampByKey(last.champKey); prev != nil {
				a.openDetailEntry(prev, last.roleIdx, last.tab, false)
				return a, a.detail.artCmd()
			}
		}
		a.screen = screenList
		return a, nil
	case "back":
		if a.screen == screenCompare {
			a.screen = a.compare.returnTo
		} else if a.screen == screenItemSearch {
			a.screen = a.itemSearch.returnTo
		}
		return a, nil
	case "counter_build":
		if a.session != nil && a.session.Game == model.GameLoL && a.detail.champ != nil {
			if a.session.Queue.Effective() == model.QueueARAM {
				return a, toastCmd(i18n.Pick("Las builds contra rival son solo en Ranked", "Counter builds are Ranked-only"))
			}
			a.detail.enemyPicker.openWith(a.session, a.detail.champ.Key)
			return a, nil
		}
	case "clear_matchup":
		a.detail.clearMatchup()
		a.detail.sync()
		return a, toastCmd(i18n.Pick("Build general", "Standard build"))
	case "toggle_queue":
		nextQ := model.QueueARAM
		if a.session != nil && a.session.Queue.Effective() == model.QueueARAM {
			nextQ = model.QueueRanked
		}
		return a.switchLoLOptions(nextQ, a.lolTier)
	case "tier_all":
		return a.switchLoLOptions(a.lolQueue, model.TierAll)
	case "tier_gold":
		return a.switchLoLOptions(a.lolQueue, model.TierGoldPlus)
	case "tier_plat":
		return a.switchLoLOptions(a.lolQueue, model.TierPlatinumPlus)
	case "tier_emerald":
		return a.switchLoLOptions(a.lolQueue, model.TierEmeraldPlus)
	case "tier_diamond":
		return a.switchLoLOptions(a.lolQueue, model.TierDiamondPlus)
	case "tier_master":
		return a.switchLoLOptions(a.lolQueue, model.TierMasterPlus)
	case "tier_challenger":
		return a.switchLoLOptions(a.lolQueue, model.TierChallenger)
	case "live_hud":
		return a.openLiveHUD(a.screen)
	case "live_refresh":
		return a, fetchLiveSnapCmd(a.loader.LoLLiveFetcher)
	case "deadlock_community":
		if a.session != nil && a.session.Game == model.GameDeadlock && a.detail.champ != nil {
			a.detail.tab = 4
			a.detail.sync()
			return a, a.maybeLoadCommunityBuilds(false)
		}
	case "deadlock_hero_leaderboard":
		if a.session != nil && a.session.Game == model.GameDeadlock && a.detail.champ != nil {
			return a.openLeaderboard("", a.detail.heroID(), a.detail.champ.Name, a.screen)
		}
		return a.openLeaderboard("", 0, "", a.screen)
	case "deadlock_leaderboard":
		return a.openLeaderboard("", 0, "", a.screen)
	case "lb_global":
		a.leaderboard.heroID = 0
		a.leaderboard.heroName = ""
		a.leaderboard.loading = true
		a.leaderboard.err = ""
		return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, a.leaderboard.region, 0)
	case "deadlock_player":
		return a.openPlayerProfile(0, "", a.screen)
	case "player_search":
		a.playerProfile.openSearch("")
		return a, nil
	case "player_save":
		if a.playerProfile.profile != nil && a.playerProfile.profile.AccountID > 0 {
			a.cfg.DeadlockAccountID = a.playerProfile.profile.AccountID
			a.cfg.Save()
			return a, toastCmd(i18n.Pick("SteamID guardado", "SteamID saved"))
		}
	}
	return a, nil
}

func lolModePaletteActions(s *Session, catFilt string) []paletteAction {
	isARAM := s != nil && s.Queue.Effective() == model.QueueARAM
	toggleTitle := i18n.Pick("Modo: cambiar a ARAM", "Mode: switch to ARAM")
	if isARAM {
		toggleTitle = i18n.Pick("Modo: cambiar a Ranked (SR)", "Mode: switch to Ranked (SR)")
	}
	acts := []paletteAction{
		{ID: "toggle_queue", Category: catFilt, Title: toggleTitle, Desc: i18n.Pick("Cambiar entre Grieta del Invocador y ARAM", "Switch between Summoner's Rift and ARAM")},
		{ID: "tier_all", Category: catFilt, Title: i18n.Pick("Rango: Todos", "Tier: All")},
		{ID: "tier_gold", Category: catFilt, Title: i18n.Pick("Rango: Oro+", "Tier: Gold+")},
		{ID: "tier_plat", Category: catFilt, Title: i18n.Pick("Rango: Platino+", "Tier: Platinum+")},
		{ID: "tier_emerald", Category: catFilt, Title: i18n.Pick("Rango: Esmeralda+", "Tier: Emerald+")},
		{ID: "tier_diamond", Category: catFilt, Title: i18n.Pick("Rango: Diamante+", "Tier: Diamond+")},
		{ID: "tier_master", Category: catFilt, Title: i18n.Pick("Rango: Maestro+", "Tier: Master+")},
		{ID: "tier_challenger", Category: catFilt, Title: i18n.Pick("Rango: Retador", "Tier: Challenger")},
	}
	return acts
}
