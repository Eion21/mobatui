package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

const (
	listPreviewMinWidth = 100
	listPreviewGap      = 2
)

// listPaneWidths splits the terminal width between the champion/hero list
// and the live preview panel. Below listPreviewMinWidth, previewW is 0 so
// narrow terminals and width-0 unit tests keep the classic single-pane list.
func listPaneWidths(totalW int) (listW, previewW int) {
	if totalW < listPreviewMinWidth {
		return totalW, 0
	}
	listW = totalW * 46 / 100
	if listW < 44 {
		listW = 44
	}
	if listW > 56 {
		listW = 56
	}
	previewW = totalW - listW - listPreviewGap
	if previewW > 74 {
		previewW = 74
	}
	if previewW < 36 {
		return totalW, 0
	}
	return listW, previewW
}

// listScreenView renders the list screen as a single pane on narrow terminals
// and as a side-by-side list + live build preview on wide terminals.
func (a App) listScreenView() string {
	listW, previewW := listPaneWidths(a.width)
	if previewW == 0 {
		return a.list.View()
	}
	paneH := max(6, a.height-5)
	left := lipgloss.NewStyle().
		Width(listW).
		MaxWidth(listW).
		Render(a.list.View())
	right := a.listPreviewView(previewW, paneH)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", listPreviewGap), right)
}

// listPreviewView renders a zero-network summary panel for the currently
// highlighted champion/hero inside the list view.
func (a App) listPreviewView(width, maxH int) string {
	innerW := max(20, width-runePanelChrome)
	maxBodyLines := max(6, maxH-4) // 2 border lines + 2 vertical padding lines

	panelStyle := stPanel.Width(max(20, width-2)).MaxWidth(width)
	render := func(lines []string) string {
		if len(lines) > maxBodyLines {
			lines = lines[:maxBodyLines]
		}
		body := strings.Join(lines, "\n")
		return panelStyle.Render(keepPanelBG(body))
	}

	if a.session == nil {
		return render([]string{stDim.Render(truncate(i18n.Pick("Sin datos cargados.", "No data loaded."), innerW))})
	}
	sel := a.list.SelectedChampion()
	if sel == nil {
		return render([]string{stDim.Render(truncate(i18n.Pick("Sin coincidencias para el filtro actual.", "No matches for the current filter."), innerW))})
	}
	var b *model.CleanBuild
	activeRole := a.list.RoleFilter()
	if activeRole != "" {
		b = sel.ByRole[activeRole]
	}
	if b == nil {
		b = sel.Build(sel.MainRoleIdx())
	}
	if b == nil {
		return render([]string{
			stTitle.Render(truncate(sel.Name, innerW)),
			"",
			stDim.Render(truncate(i18n.Pick("Sin datos de build disponibles.", "No build data available."), innerW)),
		})
	}

	header := a.previewHeaderLines(sel, b, innerW)
	divider := lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW))

	var body []string
	body = append(body, header...)
	body = append(body, divider)

	// Core items (up to 5).
	if len(b.CoreItems) > 0 {
		body = append(body, stSection.Render(i18n.Pick("◆ ÍTEMS PRINCIPALES", "◆ CORE ITEMS")))
		limit := min(5, len(b.CoreItems))
		for _, it := range b.CoreItems[:limit] {
			body = append(body, previewItemRow(a.session.ItemName(it.ID), it.WinRate, it.PickRate, it.Games, innerW))
		}
	}

	// LoL extras: boots, runes, summoner spells.
	if a.session.Game == model.GameLoL {
		if len(b.Boots) > 0 {
			bt := b.Boots[0]
			body = append(body, "")
			body = append(body, stSection.Render(i18n.Pick("◆ BOTAS", "◆ BOOTS")))
			body = append(body, previewItemRow(a.session.ItemName(bt.ID), bt.WinRate, bt.PickRate, bt.Games, innerW))
		}
		if len(b.RunePages) > 0 {
			p := b.RunePages[0]
			body = append(body, "")
			body = append(body, stSection.Render(i18n.Pick("◆ RUNAS", "◆ RUNES")))
			meta := fmt.Sprintf("WR %s", pct(p.WinRate))
			leftText := fmt.Sprintf("%s · %s / %s",
				a.session.RuneName(p.KeystoneID),
				a.session.TreeName(p.PrimaryTree),
				a.session.TreeName(p.SecondaryTree),
			)
			avail := max(8, innerW-runewidth.StringWidth(meta)-2)
			body = append(body,
				stKeyName.Render(truncate(leftText, avail))+"  "+wrStyle(p.WinRate, p.Games).Render(meta))
		}
		if len(b.Spells) > 0 {
			sp := b.Spells[0]
			body = append(body, "")
			body = append(body, stSection.Render(i18n.Pick("◆ HECHIZOS", "◆ SPELLS")))
			meta := fmt.Sprintf("WR %s", pct(sp.WinRate()))
			avail := max(8, innerW-runewidth.StringWidth(meta)-2)
			body = append(body,
				stKeyName.Render(truncate(a.session.SpellPairName(sp.IDs), avail))+"  "+wrStyle(sp.WinRate(), sp.Games).Render(meta))
		}
	}

	// Skill priority (both LoL and Deadlock).
	if len(b.SkillOrder.Priority) > 0 {
		body = append(body, "")
		body = append(body, stSection.Render(i18n.Pick("◆ HABILIDADES", "◆ SKILLS")))
		body = append(body, previewSkillPriorityLine(b.SkillOrder.Priority))
	}

	// Deadlock extras: trend and toughest/easiest matchups.
	if a.session.Game == model.GameDeadlock {
		if len(b.WRTrend) >= 2 {
			first := b.WRTrend[0]
			last := b.WRTrend[len(b.WRTrend)-1]
			trend := i18n.Pickf("Tendencia %s (%s) → %s (%s)", "Trend %s (%s) → %s (%s)",
				pct(first.WR), monthLabel(first.Time), pct(last.WR), monthLabel(last.Time))
			body = append(body, "")
			body = append(body, stDim.Render(truncate(trend, innerW)))
		}
		if worst, best, ok := previewMatchupExtremes(b.Matchups); ok {
			body = append(body, "")
			body = append(body, stSection.Render("◆ MATCHUPS"))
			wName := a.heroNameByID(worst.HeroID)
			bName := a.heroNameByID(best.HeroID)
			line := fmt.Sprintf("%s %s %s  ·  %s %s %s",
				i18n.Pick("Difícil:", "Hard:"), truncate(wName, 14), pct(worst.WinRate()),
				i18n.Pick("Fácil:", "Easy:"), truncate(bName, 14), pct(best.WinRate()),
			)
			body = append(body, stDim.Render(truncate(line, innerW)))
		}
	}

	ctaText := i18n.Pick("enter abrir build completa", "enter open full build")
	if a.session.Game == model.GameLoL {
		ctaText = i18n.Pick("enter abrir build, ruta y runas", "enter open full build, route & runes")
	}
	cta := stValue.Render(truncate(ctaText, innerW))

	// Reserve space for a blank separator + CTA at the bottom when height allows.
	if maxBodyLines >= 4 {
		contentLimit := maxBodyLines - 2
		if len(body) > contentLimit {
			body = body[:contentLimit]
		}
		for len(body) > 0 && body[len(body)-1] == "" {
			body = body[:len(body)-1]
		}
		for len(body) < contentLimit {
			body = append(body, "")
		}
		body = append(body, "", cta)
	}
	return render(body)
}

func (a App) previewHeaderLines(sel *ChampEntry, b *model.CleanBuild, innerW int) []string {
	art, hasArt := a.session.ChampionArt[sel.Key]
	useArt := hasArt && art.Mini != "" && innerW >= 34
	textW := innerW
	artW := 0
	if useArt {
		artW = lipgloss.Width(art.Mini)
		if innerW-artW-2 >= 20 {
			textW = innerW - artW - 2
		} else {
			useArt = false
		}
	}

	var lines []string
	lines = append(lines, stTitle.Render(truncate(sel.Name, textW)))
	if sel.Title != "" {
		lines = append(lines, stDim.Render(truncate(sel.Title, textW)))
	}

	wrStyled := wrStyle(b.WinRate, b.Total.Games).Render("WR " + pct(b.WinRate))
	gamesPlain := i18n.Pickf("%s partidas", "%s games", nThousand(b.Total.Games))
	lines = append(lines, wrStyled+stDim.Render(" · "+gamesPlain))

	if b.Total.Games > 0 {
		lo, hi := clean.WilsonInterval(b.Total.Wins, b.Total.Games)
		ci := fmt.Sprintf("Wilson 95%%: %s–%s", pct(lo), pct(hi))
		if runewidth.StringWidth(ci) <= textW {
			lines = append(lines, stDim.Render(ci))
		} else {
			ev := i18n.Pickf("evidencia %s", "evidence %s", evidenceWord(b.Total.Games))
			lines = append(lines, stDim.Render(truncate(ev, textW)))
		}
	}

	patch := headerPatchLabel(patchProvenance{StatsPatch: b.Patch, CatalogPatch: a.session.Version}, false)
	if patch != "" {
		lines = append(lines, stDim.Render(truncate(patch, textW)))
	}

	if a.session.Game == model.GameLoL && len(sel.Roles) > 0 {
		mainRole := sel.Roles[sel.MainRoleIdx()]
		var parts []string
		for _, r := range sel.Roles {
			rb := sel.ByRole[r]
			if rb == nil {
				continue
			}
			label := roleShort(r)
			if r == mainRole {
				parts = append(parts, stValue.Render(label)+" "+wrStyle(rb.WinRate, rb.Total.Games).Render(pct(rb.WinRate)))
			} else {
				parts = append(parts, stDim.Render(label+" "+pct(rb.WinRate)))
			}
		}
		if len(parts) > 0 {
			roleLine := strings.Join(parts, stDim.Render(" · "))
			if lipgloss.Width(roleLine) <= textW {
				lines = append(lines, roleLine)
			} else {
				// Keep the main role plus remaining count if all roles do not fit.
				plain := roleShort(mainRole) + " " + pct(b.WinRate)
				if len(sel.Roles) > 1 {
					plain += fmt.Sprintf(" (+%d)", len(sel.Roles)-1)
				}
				lines = append(lines, stValue.Render(truncate(plain, textW)))
			}
		}
	}

	if !useArt {
		return lines
	}
	block := lipgloss.JoinHorizontal(lipgloss.Top, art.Mini, "  ", strings.Join(lines, "\n"))
	return strings.Split(block, "\n")
}

func previewItemRow(name string, wr, pick float64, games, innerW int) string {
	meta := fmt.Sprintf("WR %s · %s", pct(wr), pct(pick))
	metaW := runewidth.StringWidth(meta)
	prefix := "• "
	avail := max(8, innerW-runewidth.StringWidth(prefix)-metaW-2)
	truncName := truncate(name, avail)
	gap := max(2, innerW-runewidth.StringWidth(prefix)-runewidth.StringWidth(truncName)-metaW)
	wrTxt := wrStyle(wr, games).Render("WR " + pct(wr))
	pickTxt := stDim.Render(" · " + pct(pick))
	return stDim.Render(prefix) + stKeyName.Render(truncName) + strings.Repeat(" ", gap) + wrTxt + pickTxt
}

func previewSkillPriorityLine(prio []rune) string {
	parts := make([]string, 0, len(prio))
	for _, r := range prio {
		parts = append(parts, skillStyle(r).Render(string(r)))
	}
	return stDim.Render("max ") + strings.Join(parts, stDim.Render(" > "))
}

func previewMatchupExtremes(matchups []model.HeroRef) (worst, best model.HeroRef, ok bool) {
	if len(matchups) == 0 {
		return model.HeroRef{}, model.HeroRef{}, false
	}
	var pool []model.HeroRef
	for _, m := range matchups {
		if m.Games >= 20 {
			pool = append(pool, m)
		}
	}
	if len(pool) == 0 {
		pool = matchups
	}
	worst, best = pool[0], pool[0]
	for _, m := range pool[1:] {
		if m.WinRate() < worst.WinRate() {
			worst = m
		}
		if m.WinRate() > best.WinRate() {
			best = m
		}
	}
	return worst, best, true
}

func (a App) heroNameByID(id int) string {
	if a.session != nil && a.session.Names.HeroNameByID != nil {
		if name := a.session.Names.HeroNameByID[id]; name != "" {
			return name
		}
	}
	return fmt.Sprintf("#%d", id)
}
