package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// CompareH2H summarizes direct matchup results of Left vs Right.
type CompareH2H struct {
	Games   int     `json:"games"`
	Wins    int     `json:"wins"`
	WinRate float64 `json:"win_rate"`
}

// CompareReport is the JSON and formatting payload for side-by-side comparison.
type CompareReport struct {
	Game         string           `json:"game"`
	Left         QuickBuildReport `json:"left"`
	Right        QuickBuildReport `json:"right"`
	WinRateDelta float64          `json:"win_rate_delta"`
	WilsonDelta  float64          `json:"wilson_delta"`
	HeadToHead   *CompareH2H      `json:"head_to_head,omitempty"`
	SharedItems  []string         `json:"shared_items,omitempty"`
}

// BuildCompareReport computes side-by-side metrics between two builds in s.
func BuildCompareReport(s *Session, leftChamp *ChampEntry, leftBuild *model.CleanBuild, rightChamp *ChampEntry, rightBuild *model.CleanBuild) CompareReport {
	left := BuildQuickReport(s, leftChamp, leftBuild)
	right := BuildQuickReport(s, rightChamp, rightBuild)
	rep := CompareReport{
		Game:         string(s.Game),
		Left:         left,
		Right:        right,
		WinRateDelta: left.WinRate - right.WinRate,
		WilsonDelta:  left.WilsonLower - right.WilsonLower,
	}

	// Head-to-head lookup: prefer left's matchup row vs right; otherwise invert right's row vs left.
	if rightBuild.ChampionID > 0 {
		for _, m := range leftBuild.Matchups {
			if m.HeroID == rightBuild.ChampionID && m.Games > 0 {
				rep.HeadToHead = &CompareH2H{Games: m.Games, Wins: m.Wins, WinRate: m.WinRate()}
				break
			}
		}
	}
	if rep.HeadToHead == nil && leftBuild.ChampionID > 0 {
		for _, m := range rightBuild.Matchups {
			if m.HeroID == leftBuild.ChampionID && m.Games > 0 {
				wins := m.Games - m.Wins
				rep.HeadToHead = &CompareH2H{Games: m.Games, Wins: wins, WinRate: float64(wins) / float64(m.Games)}
				break
			}
		}
	}

	// Shared top core items.
	leftSet := map[int]bool{}
	for _, it := range left.CoreItems {
		leftSet[it.ID] = true
	}
	seenShared := map[int]bool{}
	for _, it := range right.CoreItems {
		if leftSet[it.ID] && !seenShared[it.ID] {
			seenShared[it.ID] = true
			rep.SharedItems = append(rep.SharedItems, it.Name)
		}
	}
	return rep
}

// ResolveCompareTarget parses:
// <game> <champA> [roleA] [vs] <champB> [roleB]
func ResolveCompareTarget(args []string) (g model.Game, qA string, rA model.Role, qB string, rB model.Role, err error) {
	if len(args) < 3 {
		return "", "", "", "", "", fmt.Errorf("%s", i18n.Pick(
			"uso: mobatui compare <juego> <campeónA> [rolA] [vs] <campeónB> [rolB]",
			"usage: mobatui compare <game> <championA> [roleA] [vs] <championB> [roleB]",
		))
	}
	g, ok := ParseGameArg(args[0])
	if !ok {
		return "", "", "", "", "", fmt.Errorf("%s", i18n.Pickf(
			"juego desconocido %q: usa lol o deadlock",
			"unknown game %q: use lol or deadlock",
			args[0],
		))
	}
	rest := args[1:]
	vsIdx := -1
	for i, tok := range rest {
		if strings.EqualFold(tok, "vs") {
			vsIdx = i
			break
		}
	}
	parseSide := func(toks []string) (string, model.Role, error) {
		if len(toks) == 0 {
			return "", "", fmt.Errorf("%s", i18n.Pick(
				"indica ambos campeones/héroes para comparar",
				"specify both champions/heroes to compare",
			))
		}
		if g == model.GameLoL && len(toks) >= 2 {
			if r, ok := ParseRoleArg(toks[len(toks)-1]); ok {
				return strings.TrimSpace(strings.Join(toks[:len(toks)-1], " ")), r, nil
			}
		}
		return strings.TrimSpace(strings.Join(toks, " ")), "", nil
	}

	if vsIdx >= 0 {
		qA, rA, err = parseSide(rest[:vsIdx])
		if err != nil {
			return "", "", "", "", "", err
		}
		qB, rB, err = parseSide(rest[vsIdx+1:])
		if err != nil {
			return "", "", "", "", "", err
		}
		return g, qA, rA, qB, rB, nil
	}

	switch len(rest) {
	case 2:
		return g, rest[0], "", rest[1], "", nil
	case 3:
		if g == model.GameLoL {
			if r, ok := ParseRoleArg(rest[1]); ok {
				return g, rest[0], r, rest[2], "", nil
			}
			if r, ok := ParseRoleArg(rest[2]); ok {
				return g, rest[0], "", rest[1], r, nil
			}
		}
		return "", "", "", "", "", fmt.Errorf("%s", i18n.Pick(
			"usa 'vs' para separar nombres con espacios (ej. mobatui compare lol lee sin vs ahri)",
			"use 'vs' to separate multi-word names (e.g. mobatui compare lol lee sin vs ahri)",
		))
	case 4:
		if g == model.GameLoL {
			role1, ok1 := ParseRoleArg(rest[1])
			role2, ok2 := ParseRoleArg(rest[3])
			if ok1 && ok2 {
				return g, rest[0], role1, rest[2], role2, nil
			}
		}
		return "", "", "", "", "", fmt.Errorf("%s", i18n.Pick(
			"usa 'vs' para separar nombres con espacios (ej. mobatui compare lol lee sin vs twisted fate)",
			"use 'vs' to separate multi-word names (e.g. mobatui compare lol lee sin vs twisted fate)",
		))
	default:
		return "", "", "", "", "", fmt.Errorf("%s", i18n.Pick(
			"usa 'vs' para separar ambos lados (ej. mobatui compare lol ahri mid vs syndra mid)",
			"use 'vs' to separate both sides (e.g. mobatui compare lol ahri mid vs syndra mid)",
		))
	}
}

// FormatCompareText formats a side-by-side comparison for stdout or clipboard.
// When color is false, zero ANSI escape sequences are emitted.
func FormatCompareText(rep CompareReport, color bool) string {
	paint := func(st lipgloss.Style, text string) string {
		if !color {
			return text
		}
		return st.Render(text)
	}
	label := func(r QuickBuildReport) string {
		if rep.Game == string(model.GameLoL) && r.Role != "" {
			return fmt.Sprintf("%s (%s)", r.Name, r.Role)
		}
		return r.Name
	}

	const colW = 34
	row := func(left, right string) string {
		return fmt.Sprintf("  %-*s │ %s\n", colW, truncatePlain(left, colW), truncatePlain(right, colW))
	}
	var out strings.Builder
	title := fmt.Sprintf("%s  vs  %s", label(rep.Left), label(rep.Right))
	out.WriteString(paint(stTitle, title) + "\n")
	out.WriteString(paint(stDim, strings.Repeat("─", colW*2+5)) + "\n")

	out.WriteString(row(
		fmt.Sprintf("WR %s  (%s %s)", pct(rep.Left.WinRate), nThousand(rep.Left.Games), i18n.Pick("partidas", "games")),
		fmt.Sprintf("WR %s  (%s %s)", pct(rep.Right.WinRate), nThousand(rep.Right.Games), i18n.Pick("partidas", "games")),
	))
	out.WriteString(row(
		fmt.Sprintf("Wilson 95%%: %s–%s", pct(rep.Left.WilsonLower), pct(rep.Left.WilsonUpper)),
		fmt.Sprintf("Wilson 95%%: %s–%s", pct(rep.Right.WilsonLower), pct(rep.Right.WilsonUpper)),
	))
	deltaLine := i18n.Pickf("Diferencia WR (izq − der): %+.1f pts · Wilson: %+.1f pts",
		"WR delta (left − right): %+.1f pts · Wilson: %+.1f pts",
		rep.WinRateDelta*100, rep.WilsonDelta*100)
	out.WriteString("\n  " + paint(stDim, deltaLine) + "\n")

	if rep.HeadToHead != nil {
		h2h := i18n.Pickf("Enfrentamiento directo: %s WR %s vs %s (%s partidas)",
			"Head-to-head: %s WR %s vs %s (%s games)",
			rep.Left.Name, pct(rep.HeadToHead.WinRate), rep.Right.Name, nThousand(rep.HeadToHead.Games))
		out.WriteString("  " + paint(stValue, h2h) + "\n")
	}

	out.WriteString("\n" + paint(stSection, i18n.Pick("ÍTEMS PRINCIPALES", "CORE ITEMS")) + "\n")
	maxItems := max(len(rep.Left.CoreItems), len(rep.Right.CoreItems))
	if maxItems > 5 {
		maxItems = 5
	}
	for i := 0; i < maxItems; i++ {
		l, r := "—", "—"
		if i < len(rep.Left.CoreItems) {
			it := rep.Left.CoreItems[i]
			l = fmt.Sprintf("%s (%s)", it.Name, pct(it.WinRate))
		}
		if i < len(rep.Right.CoreItems) {
			it := rep.Right.CoreItems[i]
			r = fmt.Sprintf("%s (%s)", it.Name, pct(it.WinRate))
		}
		out.WriteString(row(l, r))
	}

	if rep.Left.Runes != nil || rep.Right.Runes != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("RUNAS", "RUNES")) + "\n")
		lr, rr := "—", "—"
		if rep.Left.Runes != nil {
			lr = rep.Left.Runes.Keystone + " · " + rep.Left.Runes.PrimaryTree
		}
		if rep.Right.Runes != nil {
			rr = rep.Right.Runes.Keystone + " · " + rep.Right.Runes.PrimaryTree
		}
		out.WriteString(row(lr, rr))
	}
	if rep.Left.Spells != nil || rep.Right.Spells != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("HECHIZOS", "SPELLS")) + "\n")
		ls, rs := "—", "—"
		if rep.Left.Spells != nil {
			ls = rep.Left.Spells.Names
		}
		if rep.Right.Spells != nil {
			rs = rep.Right.Spells.Names
		}
		out.WriteString(row(ls, rs))
	}
	if rep.Left.Skills != nil || rep.Right.Skills != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("HABILIDADES", "SKILLS")) + "\n")
		lk, rk := "—", "—"
		if rep.Left.Skills != nil && len(rep.Left.Skills.Priority) > 0 {
			lk = "max " + strings.Join(rep.Left.Skills.Priority, " > ")
		}
		if rep.Right.Skills != nil && len(rep.Right.Skills.Priority) > 0 {
			rk = "max " + strings.Join(rep.Right.Skills.Priority, " > ")
		}
		out.WriteString(row(lk, rk))
	}

	if len(rep.SharedItems) > 0 {
		out.WriteString("\n  " + paint(stDim, i18n.Pick("Ítems en común: ", "Shared items: ")+strings.Join(rep.SharedItems, ", ")) + "\n")
	}
	return out.String()
}

func truncatePlain(s string, max int) string {
	return truncate(s, max)
}

// ─── TUI compareView ───────────────────────────────────────────────

type compareView struct {
	session    *Session
	leftChamp  *ChampEntry
	leftRole   int
	rightChamp *ChampEntry
	rightRole  int
	picking    bool
	picker     buildList
	returnTo   screen
	width      int
	height     int
}

func newCompareView(s *Session, left *ChampEntry, leftRole int, returnTo screen, w, h int) compareView {
	picker := newBuildList()
	picker.LoadSession(s, 0)
	picker.Title = i18n.Pick("Comparar "+left.Name+" con…", "Compare "+left.Name+" with…")
	picker.Resize(max(40, w), max(10, h))
	return compareView{
		session:   s,
		leftChamp: left,
		leftRole:  leftRole,
		picking:   true,
		picker:    picker,
		returnTo:  returnTo,
		width:     w,
		height:    h,
	}
}

func (cv *compareView) resize(w, h int) {
	cv.width, cv.height = w, h
	if cv.session != nil {
		cv.picker.Resize(max(40, w), max(10, h))
	}
}

func (cv compareView) Update(msg tea.Msg) (compareView, tea.Cmd, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		if cv.picking {
			var cmd tea.Cmd
			cv.picker, cmd = cv.picker.Update(msg)
			return cv, cmd, false
		}
		return cv, nil, false
	}

	if cv.picking {
		switch km.String() {
		case "esc":
			if cv.picker.FilterActive() {
				var cmd tea.Cmd
				cv.picker, cmd = cv.picker.Update(msg)
				return cv, cmd, false
			}
			return cv, nil, true
		case "enter":
			if sel := cv.picker.SelectedChampion(); sel != nil {
				cv.rightChamp = sel
				cv.rightRole = sel.MainRoleIdx()
				cv.picking = false
			}
			return cv, nil, false
		case "tab":
			if !cv.picker.FilterActive() {
				cv.picker.CycleSort()
				return cv, nil, false
			}
		}
		var cmd tea.Cmd
		cv.picker, cmd = cv.picker.Update(msg)
		return cv, cmd, false
	}

	switch km.String() {
	case "esc":
		return cv, nil, true
	case "r":
		if n := len(cv.leftChamp.Roles); n > 0 {
			cv.leftRole = (cv.leftRole + 1) % n
		}
	case "R":
		if n := len(cv.leftChamp.Roles); n > 0 {
			cv.leftRole = (cv.leftRole - 1 + n) % n
		}
	case "]":
		if cv.rightChamp != nil && len(cv.rightChamp.Roles) > 0 {
			cv.rightRole = (cv.rightRole + 1) % len(cv.rightChamp.Roles)
		}
	case "[":
		if cv.rightChamp != nil && len(cv.rightChamp.Roles) > 0 {
			cv.rightRole = (cv.rightRole - 1 + len(cv.rightChamp.Roles)) % len(cv.rightChamp.Roles)
		}
	case "x":
		if cv.rightChamp != nil {
			cv.leftChamp, cv.rightChamp = cv.rightChamp, cv.leftChamp
			cv.leftRole, cv.rightRole = cv.rightRole, cv.leftRole
		}
	case "c":
		cv.picking = true
		cv.picker.Title = i18n.Pick("Comparar "+cv.leftChamp.Name+" con…", "Compare "+cv.leftChamp.Name+" with…")
		cv.picker.filterBuf = ""
		cv.picker.Model.ResetFilter()
		cv.picker.rebuildItems()
	case "y":
		if cv.rightChamp != nil {
			lb, rb := cv.leftChamp.Build(cv.leftRole), cv.rightChamp.Build(cv.rightRole)
			if lb != nil && rb != nil {
				rep := BuildCompareReport(cv.session, cv.leftChamp, lb, cv.rightChamp, rb)
				if _, err := copyToClipboard(FormatCompareText(rep, false)); err != nil {
					return cv, toastCmd(err.Error()), false
				}
				return cv, toastCmd(i18n.Pick("Comparación copiada al portapapeles", "Comparison copied to clipboard")), false
			}
		}
	}
	return cv, nil, false
}

func (cv compareView) View() string {
	if cv.picking {
		hint := stDim.Render(i18n.Pick(
			"   escribe para filtrar · enter comparar · esc volver",
			"   type to filter · enter compare · esc back",
		))
		return hint + "\n" + cv.picker.View()
	}
	if cv.leftChamp == nil || cv.rightChamp == nil {
		return stPanel.Render(stDim.Render(i18n.Pick("Selecciona dos builds para comparar.", "Select two builds to compare.")))
	}
	lb, rb := cv.leftChamp.Build(cv.leftRole), cv.rightChamp.Build(cv.rightRole)
	if lb == nil || rb == nil {
		return stPanel.Render(stDim.Render(i18n.Pick("Sin datos de build para comparar.", "Missing build data to compare.")))
	}
	rep := BuildCompareReport(cv.session, cv.leftChamp, lb, cv.rightChamp, rb)

	renderCol := func(r QuickBuildReport, colW int) string {
		innerW := max(22, colW-4)
		title := r.Name
		if cv.session.Game == model.GameLoL && r.Role != "" {
			title += " (" + r.Role + ")"
		}
		lines := []string{
			stTitle.Render(truncate(title, innerW)),
			wrStyle(r.WinRate, r.Games).Render("WR "+pct(r.WinRate)) +
				stDim.Render(fmt.Sprintf(" · %s %s", nThousand(r.Games), i18n.Pick("partidas", "games"))),
			stDim.Render(fmt.Sprintf("Wilson 95%%: %s–%s", pct(r.WilsonLower), pct(r.WilsonUpper))),
			lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW)),
		}
		if len(r.CoreItems) > 0 {
			lines = append(lines, stSection.Render(i18n.Pick("◆ ÍTEMS", "◆ ITEMS")))
			for _, it := range r.CoreItems[:min(5, len(r.CoreItems))] {
				lines = append(lines, previewItemRow(it.Name, it.WinRate, it.PickRate, it.Games, innerW))
			}
		}
		if r.Runes != nil {
			lines = append(lines, "", stSection.Render(i18n.Pick("◆ RUNAS", "◆ RUNES")),
				stKeyName.Render(truncate(r.Runes.Keystone, innerW)))
		}
		if r.Spells != nil {
			lines = append(lines, "", stSection.Render(i18n.Pick("◆ HECHIZOS", "◆ SPELLS")),
				stKeyName.Render(truncate(r.Spells.Names, innerW)))
		}
		if r.Skills != nil && len(r.Skills.Priority) > 0 {
			lines = append(lines, "", stSection.Render(i18n.Pick("◆ HABILIDADES", "◆ SKILLS")),
				stDim.Render("max "+strings.Join(r.Skills.Priority, " > ")))
		}
		return stPanel.Width(max(24, colW-2)).MaxWidth(colW).Render(keepPanelBG(strings.Join(lines, "\n")))
	}

	var grid string
	summaryW := 0
	if cv.width >= 84 {
		colW := min(54, (cv.width-4)/2)
		summaryW = colW*2 + 2
		grid = lipgloss.JoinHorizontal(lipgloss.Top, renderCol(rep.Left, colW), "  ", renderCol(rep.Right, colW))
	} else {
		colW := max(30, cv.width-2)
		summaryW = colW
		grid = lipgloss.JoinVertical(lipgloss.Left, renderCol(rep.Left, colW), renderCol(rep.Right, colW))
	}

	var summary []string
	summary = append(summary, stDim.Render(i18n.Pickf(
		"Δ WR (izq − der): %+.1f pts · Δ Wilson: %+.1f pts",
		"Δ WR (left − right): %+.1f pts · Δ Wilson: %+.1f pts",
		rep.WinRateDelta*100, rep.WilsonDelta*100,
	)))
	if rep.HeadToHead != nil {
		summary = append(summary, stValue.Render(i18n.Pickf(
			"Matchup directo: %s %s vs %s (%s partidas)",
			"Head-to-head: %s %s vs %s (%s games)",
			rep.Left.Name, pct(rep.HeadToHead.WinRate), rep.Right.Name, nThousand(rep.HeadToHead.Games),
		)))
	}
	if len(rep.SharedItems) > 0 {
		summary = append(summary, stDim.Render(i18n.Pick("En común: ", "Shared: ")+strings.Join(rep.SharedItems, ", ")))
	}

	sumStyle := stPanel
	if summaryW > 2 {
		sumStyle = sumStyle.Width(summaryW - 2).MaxWidth(summaryW)
	}
	return lipgloss.JoinVertical(lipgloss.Left, grid, sumStyle.Render(keepPanelBG(strings.Join(summary, "\n"))))
}
