package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolitems"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/procmon"
)

const livePollInterval = 4 * time.Second

// LiveRouteStep tracks purchase progress for one step in a LoL build route.
type LiveRouteStep struct {
	Order           int      `json:"order"`
	ItemID          int      `json:"item_id"`
	Name            string   `json:"name"`
	BuyMinute       int      `json:"buy_minute,omitempty"`
	TotalCost       int      `json:"total_cost,omitempty"`
	RemainingCost   int      `json:"remaining_cost,omitempty"`
	Owned           bool     `json:"owned"`
	Buyable         bool     `json:"buyable,omitempty"`
	Next            bool     `json:"next,omitempty"`
	OwnedComponents []string `json:"owned_components,omitempty"`
}

// LiveEnemyStatus describes one enemy champion in the active match alongside
// historical matchup win rate when available from the loaded build.
type LiveEnemyStatus struct {
	ChampionKey  string  `json:"champion_key"`
	ChampionName string  `json:"champion_name"`
	Position     string  `json:"position,omitempty"`
	Level        int     `json:"level"`
	Kills        int     `json:"kills"`
	Deaths       int     `json:"deaths"`
	Assists      int     `json:"assists"`
	CS           int     `json:"cs"`
	IsDead       bool    `json:"is_dead,omitempty"`
	MatchupWR    float64 `json:"matchup_wr,omitempty"`
	MatchupGames int     `json:"matchup_games,omitempty"`
	KnownHeroID  int     `json:"known_hero_id,omitempty"`
}

// LiveRouteProgress summarizes route completion and opposing team matchups.
type LiveRouteProgress struct {
	Steps      []LiveRouteStep   `json:"steps"`
	NextStep   *LiveRouteStep    `json:"next_step,omitempty"`
	OwnedCount int               `json:"owned_count"`
	TotalSteps int               `json:"total_steps"`
	Enemies    []LiveEnemyStatus `json:"enemies,omitempty"`
}

// QuickLiveReport is the JSON/CLI payload for `mobatui lol live`.
type QuickLiveReport struct {
	GameMode    string             `json:"game_mode"`
	IsARAM      bool               `json:"is_aram"`
	GameTime    float64            `json:"game_time"`
	ChampionKey string             `json:"champion_key"`
	Champion    string             `json:"champion"`
	Role        string             `json:"role,omitempty"`
	Level       int                `json:"level"`
	CurrentGold int                `json:"current_gold"`
	Kills       int                `json:"kills"`
	Deaths      int                `json:"deaths"`
	Assists     int                `json:"assists"`
	CS          int                `json:"cs"`
	BuildPatch  string             `json:"build_patch,omitempty"`
	BuildSource string             `json:"build_source,omitempty"`
	BuildWR     float64            `json:"build_wr,omitempty"`
	OwnedItems  []string           `json:"owned_items,omitempty"`
	Progress    *LiveRouteProgress `json:"progress,omitempty"`
	Warnings    []string           `json:"warnings,omitempty"`
}

// ComputeLiveRouteProgress compares the active player's inventory and gold
// against the champion's recommended LoL purchase route.
func ComputeLiveRouteProgress(s *Session, champ *ChampEntry, b *model.CleanBuild, snap *procmon.LiveSnapshot) LiveRouteProgress {
	var prog LiveRouteProgress
	if snap == nil {
		return prog
	}

	var cat map[int]lolitems.Item
	if s != nil {
		cat = s.ItemCatalog
	}

	itemName := func(id int) string {
		if s != nil {
			if n := s.ItemName(id); n != "" {
				return n
			}
		}
		if it, ok := cat[id]; ok && it.Name != "" {
			return it.Name
		}
		return fmt.Sprintf("#%d", id)
	}

	var rawSteps []struct {
		id     int
		name   string
		minute int
	}
	if s != nil && champ != nil && b != nil {
		if plan := s.LolPlan(b, champ.Key, b.Role, s.MissionStateFor(b.Role)); plan != nil && len(plan.Steps) > 0 {
			for _, st := range plan.Steps {
				n := st.Name
				if n == "" {
					n = itemName(st.Item)
				}
				rawSteps = append(rawSteps, struct {
					id     int
					name   string
					minute int
				}{id: st.Item, name: n, minute: st.BuyMinute})
			}
		}
	}
	if len(rawSteps) == 0 && b != nil {
		if len(b.Boots) > 0 && b.Boots[0].ID > 0 {
			rawSteps = append(rawSteps, struct {
				id     int
				name   string
				minute int
			}{id: b.Boots[0].ID, name: itemName(b.Boots[0].ID)})
		}
		for _, it := range b.CoreItems[:min(5, len(b.CoreItems))] {
			if it.ID > 0 {
				rawSteps = append(rawSteps, struct {
					id     int
					name   string
					minute int
				}{id: it.ID, name: itemName(it.ID), minute: int(it.AvgBuyS / 60)})
			}
		}
	}

	avail := snap.OwnedItemIDs()
	steps := make([]LiveRouteStep, 0, len(rawSteps))
	for i, rs := range rawSteps {
		totalCost := 0
		if it, ok := cat[rs.id]; ok {
			totalCost = it.Gold.Total
		}
		st := LiveRouteStep{
			Order:         i + 1,
			ItemID:        rs.id,
			Name:          rs.name,
			BuyMinute:     rs.minute,
			TotalCost:     totalCost,
			RemainingCost: totalCost,
		}
		if avail[rs.id] > 0 {
			avail[rs.id]--
			st.Owned = true
			st.RemainingCost = 0
			prog.OwnedCount++
		}
		steps = append(steps, st)
	}

	nextIdx := -1
	for i := range steps {
		if steps[i].Owned {
			continue
		}
		clone := make(map[int]int, len(avail))
		for k, v := range avail {
			clone[k] = v
		}
		rem, comps := remainingItemCost(steps[i].ItemID, clone, cat)
		steps[i].RemainingCost = rem
		steps[i].OwnedComponents = comps
		if nextIdx < 0 {
			nextIdx = i
			steps[i].Next = true
			steps[i].Buyable = int(snap.CurrentGold) >= rem
		}
	}
	prog.Steps = steps
	prog.TotalSteps = len(steps)
	if nextIdx >= 0 {
		ns := steps[nextIdx]
		prog.NextStep = &ns
	}

	matchupByID := make(map[int]model.HeroRef)
	if b != nil {
		for _, m := range b.Matchups {
			matchupByID[m.HeroID] = m
		}
	}
	enemies := make([]LiveEnemyStatus, 0, len(snap.Enemies))
	for _, en := range snap.Enemies {
		es := LiveEnemyStatus{
			ChampionKey:  en.ChampionKey,
			ChampionName: en.ChampionName,
			Position:     en.Position,
			Level:        en.Level,
			Kills:        en.Scores.Kills,
			Deaths:       en.Scores.Deaths,
			Assists:      en.Scores.Assists,
			CS:           en.Scores.CreepScore,
			IsDead:       en.IsDead,
		}
		if s != nil {
			key, info, _ := ResolveHeroFromCatalog(s.Names.Heroes, en.ChampionKey)
			if key == "" {
				key, info, _ = ResolveHeroFromCatalog(s.Names.Heroes, en.ChampionName)
			}
			if key != "" && info.ID > 0 {
				es.KnownHeroID = info.ID
				es.ChampionKey = key
				if info.Name != "" {
					es.ChampionName = info.Name
				}
				if mr, ok := matchupByID[info.ID]; ok && mr.Games > 0 {
					es.MatchupWR = mr.WinRate()
					es.MatchupGames = mr.Games
				}
			}
		}
		enemies = append(enemies, es)
	}
	prog.Enemies = enemies
	return prog
}

func remainingItemCost(itemID int, avail map[int]int, cat map[int]lolitems.Item) (int, []string) {
	it, ok := cat[itemID]
	if !ok || it.Gold.Total <= 0 {
		return 0, nil
	}
	var used []string
	var walk func(id int, depth int) int
	walk = func(id int, depth int) int {
		if depth > 6 {
			return 0
		}
		node, ok := cat[id]
		if !ok {
			return 0
		}
		credit := 0
		for _, compID := range node.From {
			if avail[compID] > 0 {
				avail[compID]--
				comp := cat[compID]
				credit += comp.Gold.Total
				if comp.Name != "" {
					used = append(used, comp.Name)
				}
				continue
			}
			credit += walk(compID, depth+1)
		}
		return credit
	}
	rem := it.Gold.Total - walk(itemID, 0)
	if rem < 0 {
		rem = 0
	}
	sort.Strings(used)
	return rem, used
}

// BuildQuickLiveReport combines a live snapshot with optional build progress.
func BuildQuickLiveReport(s *Session, champ *ChampEntry, b *model.CleanBuild, snap *procmon.LiveSnapshot) QuickLiveReport {
	rep := QuickLiveReport{}
	if snap == nil {
		return rep
	}
	rep.GameMode = snap.GameMode
	rep.IsARAM = snap.IsARAM()
	rep.GameTime = snap.GameTime
	rep.ChampionKey = snap.Active.ChampionKey
	rep.Champion = snap.Active.ChampionName
	if r := snap.ActiveRole(); r != "" {
		rep.Role = r.String()
	}
	rep.Level = snap.Active.Level
	rep.CurrentGold = int(snap.CurrentGold)
	rep.Kills = snap.Active.Scores.Kills
	rep.Deaths = snap.Active.Scores.Deaths
	rep.Assists = snap.Active.Scores.Assists
	rep.CS = snap.Active.Scores.CreepScore
	for _, it := range snap.Active.Items {
		if it.ID <= 0 || it.Consumable {
			continue
		}
		label := it.Name
		if label == "" && s != nil {
			label = s.ItemName(it.ID)
		}
		if label == "" {
			label = fmt.Sprintf("#%d", it.ID)
		}
		if it.Count > 1 {
			label = fmt.Sprintf("%s x%d", label, it.Count)
		}
		rep.OwnedItems = append(rep.OwnedItems, label)
	}
	if b != nil {
		rep.BuildPatch = b.Patch
		rep.BuildSource = b.Source
		rep.BuildWR = b.WinRate
		prog := ComputeLiveRouteProgress(s, champ, b, snap)
		rep.Progress = &prog
	}
	return rep
}

// FormatQuickLiveText renders the live match HUD snapshot for CLI stdout.
func FormatQuickLiveText(rep QuickLiveReport, color bool) string {
	paint := func(st lipgloss.Style, s string) string {
		if !color {
			return s
		}
		return st.Render(s)
	}
	var out strings.Builder
	mode := rep.GameMode
	if rep.IsARAM {
		mode = "ARAM"
	} else if rep.Role != "" {
		mode = rep.Role
	}
	hdr := fmt.Sprintf("LIVE · %s (%s) · %s · Lv %d · %d/%d/%d · %d CS · %s",
		rep.Champion, mode, formatMatchClock(rep.GameTime),
		rep.Level, rep.Kills, rep.Deaths, rep.Assists, rep.CS, formatGold(rep.CurrentGold))
	out.WriteString(paint(stTitle, hdr) + "\n")
	if rep.BuildPatch != "" || rep.BuildSource != "" {
		meta := fmt.Sprintf("%s %s · %s · WR %s",
			i18n.Pick("Build parche", "Build patch"), rep.BuildPatch, rep.BuildSource, pct(rep.BuildWR))
		out.WriteString(paint(stDim, meta) + "\n")
	}
	for _, w := range rep.Warnings {
		out.WriteString(paint(stDim, "⚠ "+w) + "\n")
	}

	if rep.Progress != nil && len(rep.Progress.Steps) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("RUTA EN VIVO", "LIVE ROUTE")) + "\n")
		for _, st := range rep.Progress.Steps {
			mark := "○"
			suffix := ""
			switch {
			case st.Owned:
				mark = "✓"
				suffix = i18n.Pick(" (comprado)", " (owned)")
			case st.Next:
				mark = "▸"
				if st.Buyable {
					suffix = i18n.Pick(" · ✓ ¡alcanza!", " · ✓ buyable now!")
				} else if st.RemainingCost > 0 {
					need := st.RemainingCost - rep.CurrentGold
					suffix = fmt.Sprintf(" · %s (%s %s)",
						formatGold(st.RemainingCost),
						i18n.Pick("faltan", "need"),
						formatGold(need))
				}
				if len(st.OwnedComponents) > 0 {
					suffix += " · " + i18n.Pick("tienes: ", "owned: ") + strings.Join(st.OwnedComponents, ", ")
				}
			}
			out.WriteString(fmt.Sprintf("  %s %d. %s%s\n", mark, st.Order, st.Name, suffix))
		}
	}

	if len(rep.OwnedItems) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("INVENTARIO ACTUAL", "CURRENT INVENTORY")) + "\n")
		out.WriteString("  " + strings.Join(rep.OwnedItems, " · ") + "\n")
	}

	if rep.Progress != nil && len(rep.Progress.Enemies) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("EQUIPO RIVAL", "ENEMY TEAM")) + "\n")
		for _, en := range rep.Progress.Enemies {
			wr := ""
			if en.MatchupGames > 0 {
				wr = fmt.Sprintf(" · vs WR %s", pct(en.MatchupWR))
			}
			pos := shortPos(en.Position)
			if pos != "" {
				pos += " "
			}
			dead := ""
			if en.IsDead {
				dead = i18n.Pick(" [muerto]", " [dead]")
			}
			out.WriteString(fmt.Sprintf("  - %s%s Lv %d · %d/%d/%d%s%s\n",
				pos, en.ChampionName, en.Level, en.Kills, en.Deaths, en.Assists, wr, dead))
		}
	}
	return out.String()
}

// ─── Polling messages & commands ───────────────────────────────────

type livePollTickMsg struct{}

type liveSnapLoadedMsg struct {
	snap *procmon.LiveSnapshot
	err  error
}

func livePollTickCmd() tea.Cmd {
	return tea.Tick(livePollInterval, func(time.Time) tea.Msg {
		return livePollTickMsg{}
	})
}

func fetchLiveSnapCmd(fetcher func(context.Context) (*procmon.LiveSnapshot, error)) tea.Cmd {
	return func() tea.Msg {
		if fetcher == nil {
			return liveSnapLoadedMsg{
				err: fmt.Errorf("%s", i18n.Pick(
					"monitor en vivo no disponible",
					"live match fetcher unavailable",
				)),
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		snap, err := fetcher(ctx)
		return liveSnapLoadedMsg{snap: snap, err: err}
	}
}

// ─── Live HUD view model ───────────────────────────────────────────

type liveHUDView struct {
	enemyIdx int
}

func (v *liveHUDView) clamp(n int) {
	if n <= 0 {
		v.enemyIdx = 0
		return
	}
	if v.enemyIdx >= n {
		v.enemyIdx = n - 1
	}
	if v.enemyIdx < 0 {
		v.enemyIdx = 0
	}
}

func (v liveHUDView) activeMatchSession(a App) (*Session, *ChampEntry, *model.CleanBuild) {
	if a.liveSnap == nil {
		return nil, nil, nil
	}
	var s *Session
	if a.session != nil && a.session.Game == model.GameLoL {
		s = a.session
	} else {
		q := model.QueueRanked
		if a.liveSnap.IsARAM() {
			q = model.QueueARAM
		}
		if cs, ok := a.sessions[makeSessionKey(model.GameLoL, q, a.lolTier)]; ok {
			s = cs
		} else {
			for k, cs := range a.sessions {
				if k.Game == model.GameLoL {
					s = cs
					break
				}
			}
		}
	}
	if s == nil {
		return nil, nil, nil
	}
	champ, _ := FindChampion(s, a.liveSnap.Active.ChampionKey)
	if champ == nil {
		champ, _ = FindChampion(s, a.liveSnap.Active.ChampionName)
	}
	if champ == nil {
		return s, nil, nil
	}
	role := a.liveSnap.ActiveRole()
	var b *model.CleanBuild
	if !a.liveSnap.IsARAM() && role != "" {
		b = champ.ByRole[role]
	}
	if b == nil {
		b = champ.Build(champ.MainRoleIdx())
	}
	return s, champ, b
}

func (v liveHUDView) View(a App) string {
	w := a.width
	if w <= 0 {
		w = 100
	}
	innerW := max(30, w-6)

	if a.liveSnap == nil {
		msg := i18n.Pick(
			"Esperando una partida activa de League of Legends…",
			"Waiting for an active League of Legends match…",
		)
		detail := i18n.Pick(
			"Consulta local en https://127.0.0.1:2999/liveclientdata/allgamedata (solo datos públicos de la partida).",
			"Polls https://127.0.0.1:2999/liveclientdata/allgamedata locally (public match data only).",
		)
		errLine := ""
		if a.liveErr != "" {
			errLine = "\n\n" + stDim.Render(truncate(a.liveErr, innerW))
		}
		hint := i18n.Pick("r comprobar ahora · esc volver", "r check now · esc back")
		body := stTitle.Render(i18n.Pick("● HUD EN VIVO · LoL", "● LIVE HUD · LoL")) + "\n\n" +
			stValue.Render(truncate(msg, innerW)) + "\n" +
			stDim.Render(truncate(detail, innerW)) + errLine + "\n\n" +
			stHelp.Render(truncate(hint, innerW))
		box := stPanel.Width(max(34, w-2)).MaxWidth(w).Render(keepPanelBG(body))
		if a.height > 10 {
			return lipgloss.Place(w, max(10, a.height-4), lipgloss.Center, lipgloss.Center, box)
		}
		return box
	}

	snap := a.liveSnap
	s, champ, b := v.activeMatchSession(a)
	prog := ComputeLiveRouteProgress(s, champ, b, snap)
	v.clamp(len(prog.Enemies))

	mode := snap.GameMode
	if snap.IsARAM() {
		mode = "ARAM"
	} else if r := snap.ActiveRole(); r != "" {
		mode = roleShort(r)
	}
	champLabel := snap.Active.ChampionName
	if champ != nil && champ.Name != "" {
		champLabel = champ.Name
	}
	bannerTxt := fmt.Sprintf("● LIVE · %s (%s) · %s · Lv %d · %d/%d/%d · %d CS · %s",
		champLabel, mode, formatMatchClock(snap.GameTime),
		snap.Active.Level, snap.Active.Scores.Kills, snap.Active.Scores.Deaths, snap.Active.Scores.Assists,
		snap.Active.Scores.CreepScore, formatGold(int(snap.CurrentGold)))
	banner := stPillActive.Render(truncate(bannerTxt, max(24, w-4)))

	renderRoute := func(pw int) string {
		lines := []string{stSection.Render(i18n.Pick("RUTA DE COMPRA", "PURCHASE ROUTE"))}
		if len(prog.Steps) == 0 {
			lines = append(lines, stDim.Render(truncate(i18n.Pick(
				"Abre LoL en la TUI para cargar la ruta recomendada.",
				"Load LoL in the TUI to track the recommended route.",
			), pw)))
		} else {
			for _, st := range prog.Steps {
				mark := stDim.Render("○")
				lineTxt := fmt.Sprintf("%d. %s", st.Order, st.Name)
				extra := ""
				switch {
				case st.Owned:
					mark = wrStyle(0.56, 1000).Render("✓")
					extra = i18n.Pick(" comprado", " owned")
				case st.Next:
					mark = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸")
					if st.Buyable {
						extra = i18n.Pick(" · ¡alcanza!", " · buyable!")
					} else if st.RemainingCost > 0 {
						need := st.RemainingCost - int(snap.CurrentGold)
						extra = fmt.Sprintf(" · %s (%s %s)",
							formatGold(st.RemainingCost),
							i18n.Pick("faltan", "need"),
							formatGold(need))
					}
				}
				full := truncate(lineTxt+extra, max(12, pw-3))
				if st.Next {
					lines = append(lines, mark+" "+lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render(full))
					if len(st.OwnedComponents) > 0 {
						cl := i18n.Pick("   tienes: ", "   owned: ") + strings.Join(st.OwnedComponents, ", ")
						lines = append(lines, stDim.Render(truncate(cl, pw)))
					}
				} else if st.Owned {
					lines = append(lines, mark+" "+stDim.Render(full))
				} else {
					lines = append(lines, mark+" "+stKeyName.Render(full))
				}
			}
		}

		// Active inventory summary.
		lines = append(lines, "", stSection.Render(i18n.Pick("INVENTARIO", "INVENTORY")))
		var inv []string
		for _, it := range snap.Active.Items {
			if it.ID <= 0 || it.Consumable {
				continue
			}
			n := it.Name
			if n == "" && s != nil {
				n = s.ItemName(it.ID)
			}
			if n == "" {
				n = fmt.Sprintf("#%d", it.ID)
			}
			inv = append(inv, n)
		}
		if len(inv) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin ítems todavía.", "No items yet.")))
		} else {
			lines = append(lines, stKeyName.Render(truncate(strings.Join(inv, " · "), pw)))
		}
		return stPanel.Width(pw).MaxWidth(pw + 2).Render(keepPanelBG(strings.Join(lines, "\n")))
	}

	renderEnemies := func(pw int) string {
		lines := []string{stSection.Render(i18n.Pick("EQUIPO RIVAL", "ENEMY TEAM"))}
		if len(prog.Enemies) == 0 {
			lines = append(lines, stDim.Render(i18n.Pick("Sin rivales reportados.", "No enemies reported.")))
		} else {
			for i, en := range prog.Enemies {
				prefix := "  "
				pos := shortPos(en.Position)
				if pos != "" {
					pos += " "
				}
				wr := ""
				if en.MatchupGames > 0 {
					wr = " · " + pct(en.MatchupWR)
				}
				dead := ""
				if en.IsDead {
					dead = " ✕"
				}
				row := fmt.Sprintf("%s%s Lv%d %d/%d/%d%s%s", pos, en.ChampionName, en.Level, en.Kills, en.Deaths, en.Assists, wr, dead)
				row = truncate(row, max(12, pw-4))
				if i == v.enemyIdx {
					prefix = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ ")
					row = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render(row)
				} else {
					row = stKeyName.Render(row)
				}
				lines = append(lines, prefix+row)
			}
		}
		lines = append(lines, "", stDim.Render(truncate(i18n.Pick(
			"b counter · enter rival · o tu campeón",
			"b counter · enter enemy · o your champ",
		), pw)))
		return stPanel.Width(pw).MaxWidth(pw + 2).Render(keepPanelBG(strings.Join(lines, "\n")))
	}

	if w >= 92 {
		leftW := (w - 8) * 56 / 100
		rightW := max(26, w-leftW-10)
		cols := lipgloss.JoinHorizontal(lipgloss.Top, renderRoute(leftW), "  ", renderEnemies(rightW))
		return banner + "\n\n" + cols
	}
	pw := max(30, w-4)
	return banner + "\n\n" + renderRoute(pw) + "\n" + renderEnemies(pw)
}

// liveCompactStrip renders a single-line live match summary inside detailView
// only when the active LoL match champion matches the displayed champion.
func liveCompactStrip(s *Session, champ *ChampEntry, b *model.CleanBuild, snap *procmon.LiveSnapshot, width int) string {
	if snap == nil || champ == nil {
		return ""
	}
	if !strings.EqualFold(snap.Active.ChampionKey, champ.Key) && !strings.EqualFold(snap.Active.ChampionName, champ.Name) {
		return ""
	}
	prog := ComputeLiveRouteProgress(s, champ, b, snap)
	parts := []string{
		fmt.Sprintf("● LIVE %s", formatMatchClock(snap.GameTime)),
		formatGold(int(snap.CurrentGold)),
		fmt.Sprintf("%d/%d", prog.OwnedCount, prog.TotalSteps),
	}
	if prog.NextStep != nil {
		next := "→ " + prog.NextStep.Name
		if prog.NextStep.Buyable {
			next += " ✓"
		} else if prog.NextStep.RemainingCost > 0 {
			need := prog.NextStep.RemainingCost - int(snap.CurrentGold)
			next += fmt.Sprintf(" (-%s)", formatGold(need))
		}
		parts = append(parts, next)
	}
	txt := strings.Join(parts, " · ")
	if width > 0 {
		txt = truncate(txt, max(20, width-4))
	}
	return stPillActive.Render(txt)
}

func formatMatchClock(secs float64) string {
	if secs < 0 {
		secs = 0
	}
	total := int(secs)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func formatGold(g int) string {
	if g < 0 {
		g = 0
	}
	if g >= 1000 {
		return fmt.Sprintf("%d,%03dg", g/1000, g%1000)
	}
	return fmt.Sprintf("%dg", g)
}

func shortPos(pos string) string {
	switch strings.ToUpper(strings.TrimSpace(pos)) {
	case "TOP":
		return "TOP"
	case "JUNGLE":
		return "JG"
	case "MIDDLE", "MID":
		return "MID"
	case "BOTTOM", "BOT":
		return "ADC"
	case "UTILITY", "SUPPORT":
		return "SUP"
	default:
		return ""
	}
}
