package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// ItemBuilderEntry describes one champion/hero+role build that uses an item.
type ItemBuilderEntry struct {
	ChampionKey  string  `json:"champion_key"`
	ChampionName string  `json:"champion_name"`
	Role         string  `json:"role"`
	Slot         string  `json:"slot"` // core | boots | ward | start
	WinRate      float64 `json:"win_rate"`
	PickRate     float64 `json:"pick_rate"`
	WilsonLower  float64 `json:"wilson_lower"`
	AvgBuyMin    float64 `json:"avg_buy_min,omitempty"`
	Games        int     `json:"games"`
}

// ItemSearchReport is the JSON and CLI payload for reverse item lookup.
type ItemSearchReport struct {
	Game     string             `json:"game"`
	ItemID   int                `json:"item_id"`
	ItemName string             `json:"item_name"`
	Cost     int                `json:"cost,omitempty"`
	Tier     int                `json:"tier,omitempty"`
	Category string             `json:"category,omitempty"`
	Count    int                `json:"count"`
	Builders []ItemBuilderEntry `json:"builders"`
}

type itemMatch struct {
	ID   int
	Name string
}

func collectSessionItems(s *Session) ([]itemMatch, map[int]bool) {
	inBuilds := map[int]bool{}
	for _, b := range s.Builds {
		for _, it := range b.CoreItems {
			inBuilds[it.ID] = true
		}
		for _, it := range b.Boots {
			inBuilds[it.ID] = true
		}
		for _, it := range b.Wards {
			inBuilds[it.ID] = true
		}
		for _, it := range b.StartItems {
			inBuilds[it.ID] = true
		}
	}
	seen := map[int]bool{}
	var out []itemMatch
	for id := range inBuilds {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, itemMatch{ID: id, Name: s.ItemName(id)})
		}
	}
	for id, name := range s.Names.Items {
		if id > 0 && name != "" && !seen[id] {
			seen[id] = true
			out = append(out, itemMatch{ID: id, Name: name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, inBuilds
}

// FindItem resolves an item query preferring items present in s.Builds.
func FindItem(s *Session, query string) (int, string, []itemMatch) {
	if s == nil {
		return 0, "", nil
	}
	q := normSearchKey(query)
	if q == "" {
		return 0, "", nil
	}
	all, inBuilds := collectSessionItems(s)
	matchIn := func(onlyInBuilds bool) (int, string, []itemMatch) {
		var exact, prefix, substr []itemMatch
		for _, it := range all {
			if onlyInBuilds && !inBuilds[it.ID] {
				continue
			}
			k := normSearchKey(it.Name)
			switch {
			case k == q:
				exact = append(exact, it)
			case strings.HasPrefix(k, q):
				prefix = append(prefix, it)
			case strings.Contains(k, q):
				substr = append(substr, it)
			}
		}
		if len(exact) == 1 {
			return exact[0].ID, exact[0].Name, nil
		}
		if len(exact) > 1 {
			return 0, "", exact
		}
		if len(prefix) == 1 {
			return prefix[0].ID, prefix[0].Name, nil
		}
		if len(prefix) > 1 {
			return 0, "", prefix
		}
		if len(substr) == 1 {
			return substr[0].ID, substr[0].Name, nil
		}
		if len(substr) > 1 {
			return 0, "", substr
		}
		return 0, "", nil
	}
	if id, name, matches := matchIn(true); id != 0 || len(matches) > 0 {
		return id, name, matches
	}
	return matchIn(false)
}

// SearchItemBuildersByID returns all champion/hero builds using itemID.
func SearchItemBuildersByID(s *Session, itemID int) ItemSearchReport {
	rep := ItemSearchReport{
		Game:     string(s.Game),
		ItemID:   itemID,
		ItemName: s.ItemName(itemID),
	}
	if meta, ok := s.ItemMeta[itemID]; ok {
		rep.Cost = meta.Cost
		rep.Tier = meta.Tier
		rep.Category = meta.Category
	}

	nameByKey := map[string]string{}
	for _, c := range s.Champions {
		nameByKey[c.Key] = c.Name
	}

	seen := map[string]bool{}
	add := func(b *model.CleanBuild, slot string, wr, pick, wilson, avgBuyS float64, games int) {
		k := b.ChampionKey + "|" + b.Role.String()
		if seen[k] {
			return
		}
		seen[k] = true
		cname := b.ChampionName
		if cname == "" {
			cname = nameByKey[b.ChampionKey]
		}
		if cname == "" {
			cname = b.ChampionKey
		}
		e := ItemBuilderEntry{
			ChampionKey:  b.ChampionKey,
			ChampionName: cname,
			Role:         b.Role.String(),
			Slot:         slot,
			WinRate:      wr,
			PickRate:     pick,
			WilsonLower:  wilson,
			Games:        games,
		}
		if avgBuyS > 0 {
			e.AvgBuyMin = avgBuyS / 60
		}
		rep.Builders = append(rep.Builders, e)
	}

	for _, b := range s.Builds {
		for _, it := range b.CoreItems {
			if it.ID == itemID {
				add(b, "core", it.WinRate, it.PickRate, it.Wilson, it.AvgBuyS, it.Games)
			}
		}
		for _, it := range b.Boots {
			if it.ID == itemID {
				add(b, "boots", it.WinRate, it.PickRate, it.Wilson, it.AvgBuyS, it.Games)
			}
		}
		for _, it := range b.Wards {
			if it.ID == itemID {
				add(b, "ward", it.WinRate, it.PickRate, it.Wilson, it.AvgBuyS, it.Games)
			}
		}
		for _, it := range b.StartItems {
			if it.ID == itemID {
				pick := 0.0
				if b.Total.Games > 0 {
					pick = float64(it.Games) / float64(b.Total.Games)
				}
				add(b, "start", it.WinRate(), pick, clean.WilsonLower(it.Wins, it.Games), it.AvgBuyS, it.Games)
			}
		}
	}

	sort.SliceStable(rep.Builders, func(i, j int) bool {
		if rep.Builders[i].PickRate != rep.Builders[j].PickRate {
			return rep.Builders[i].PickRate > rep.Builders[j].PickRate
		}
		if rep.Builders[i].WilsonLower != rep.Builders[j].WilsonLower {
			return rep.Builders[i].WilsonLower > rep.Builders[j].WilsonLower
		}
		return rep.Builders[i].Games > rep.Builders[j].Games
	})
	rep.Count = len(rep.Builders)
	return rep
}

// SearchItemBuilders resolves query to a unique item and returns all builders using it.
func SearchItemBuilders(s *Session, query string) (ItemSearchReport, error) {
	id, _, matches := FindItem(s, query)
	if len(matches) > 1 {
		limit := min(6, len(matches))
		names := make([]string, 0, limit)
		for _, m := range matches[:limit] {
			names = append(names, m.Name)
		}
		more := ""
		if len(matches) > limit {
			more = "…"
		}
		return ItemSearchReport{}, fmt.Errorf("%s", i18n.Pickf(
			"%q coincide con varios ítems: %s%s",
			"%q matches multiple items: %s%s",
			query, strings.Join(names, ", "), more,
		))
	}
	if id == 0 {
		return ItemSearchReport{}, fmt.Errorf("%s", i18n.Pickf(
			"no se encontró el ítem %q en %s",
			"item %q not found in %s",
			query, s.Game.DisplayName(),
		))
	}
	return SearchItemBuildersByID(s, id), nil
}

// FormatItemSearchText formats reverse item search results for CLI stdout.
func FormatItemSearchText(rep ItemSearchReport, color bool) string {
	paint := func(st lipgloss.Style, text string) string {
		if !color {
			return text
		}
		return st.Render(text)
	}
	var out strings.Builder
	header := fmt.Sprintf("%s — %s", rep.ItemName, model.Game(rep.Game).DisplayName())
	out.WriteString(paint(stTitle, header) + "\n")
	if rep.Cost > 0 && rep.Game == string(model.GameDeadlock) {
		out.WriteString(paint(stDim, i18n.Pickf("Coste: %d almas", "Cost: %d souls", rep.Cost)) + "\n")
	}
	if len(rep.Builders) == 0 {
		out.WriteString("\n" + paint(stDim, i18n.Pick("Ningún campeón/héroe usa este ítem en los datos cargados.", "No champions/heroes use this item in loaded data.")) + "\n")
		return out.String()
	}
	out.WriteString(paint(stDim, i18n.Pickf("%d builds encontradas", "%d builds found", rep.Count)) + "\n\n")
	for _, e := range rep.Builders[:min(25, len(rep.Builders))] {
		who := e.ChampionName
		if rep.Game == string(model.GameLoL) && e.Role != "" {
			who += " (" + roleShort(model.Role(e.Role)) + ")"
		}
		extra := ""
		if e.AvgBuyMin > 0 {
			extra = fmt.Sprintf(" · ~%.0f min", e.AvgBuyMin)
		}
		line := fmt.Sprintf("  - %-24s  WR %s · pick %s · %s%s",
			truncate(who, 24),
			pct(e.WinRate),
			pct(e.PickRate),
			e.Slot,
			extra,
		)
		out.WriteString(line + "\n")
	}
	return out.String()
}

// ─── TUI itemSearchView ────────────────────────────────────────────

type openItemSearchMsg struct {
	ItemID int
}

type itemSearchView struct {
	session  *Session
	query    string
	matches  []itemMatch
	itemIdx  int
	report   ItemSearchReport
	rowIdx   int
	returnTo screen
	width    int
	height   int
}

func newItemSearchByID(s *Session, itemID int, returnTo screen, w, h int) itemSearchView {
	rep := SearchItemBuildersByID(s, itemID)
	return itemSearchView{
		session:  s,
		query:    rep.ItemName,
		matches:  []itemMatch{{ID: itemID, Name: rep.ItemName}},
		report:   rep,
		returnTo: returnTo,
		width:    w,
		height:   h,
	}
}

func newItemSearchInteractive(s *Session, returnTo screen, w, h int) itemSearchView {
	v := itemSearchView{
		session:  s,
		returnTo: returnTo,
		width:    w,
		height:   h,
	}
	v.refresh()
	return v
}

func (v *itemSearchView) refresh() {
	if v.session == nil {
		return
	}
	all, inBuilds := collectSessionItems(v.session)
	q := normSearchKey(v.query)
	var out []itemMatch
	for _, it := range all {
		if !inBuilds[it.ID] {
			continue
		}
		if q == "" || strings.Contains(normSearchKey(it.Name), q) {
			out = append(out, it)
		}
	}
	v.matches = out
	if v.itemIdx >= len(v.matches) {
		v.itemIdx = 0
	}
	v.rowIdx = 0
	if len(v.matches) > 0 {
		v.report = SearchItemBuildersByID(v.session, v.matches[v.itemIdx].ID)
	} else {
		v.report = ItemSearchReport{Game: string(v.session.Game)}
	}
}

func (v itemSearchView) Update(msg tea.Msg) (itemSearchView, *ItemBuilderEntry, bool) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return v, nil, false
	}
	s := km.String()
	rs := []rune(s)
	switch {
	case s == "esc":
		return v, nil, true
	case s == "up":
		if v.rowIdx > 0 {
			v.rowIdx--
		}
	case s == "down":
		if v.rowIdx < len(v.report.Builders)-1 {
			v.rowIdx++
		}
	case s == "tab":
		if len(v.matches) > 1 {
			v.itemIdx = (v.itemIdx + 1) % len(v.matches)
			v.rowIdx = 0
			v.report = SearchItemBuildersByID(v.session, v.matches[v.itemIdx].ID)
		}
	case s == "shift+tab":
		if len(v.matches) > 1 {
			v.itemIdx = (v.itemIdx - 1 + len(v.matches)) % len(v.matches)
			v.rowIdx = 0
			v.report = SearchItemBuildersByID(v.session, v.matches[v.itemIdx].ID)
		}
	case s == "enter":
		if v.rowIdx >= 0 && v.rowIdx < len(v.report.Builders) {
			picked := v.report.Builders[v.rowIdx]
			return v, &picked, false
		}
	case s == "backspace":
		if buf := []rune(v.query); len(buf) > 0 {
			v.query = string(buf[:len(buf)-1])
			v.itemIdx = 0
			v.refresh()
		}
	case len(rs) == 1 && (unicode.IsLetter(rs[0]) || unicode.IsDigit(rs[0]) || rs[0] == ' ' || rs[0] == '\'' || rs[0] == '-' || rs[0] == '.'):
		v.query += s
		v.itemIdx = 0
		v.refresh()
	}
	return v, nil, false
}

func (v itemSearchView) View() string {
	panelW := min(88, max(44, v.width-4))
	if v.width <= 0 {
		panelW = 72
	}
	innerW := max(30, panelW-6)

	var lines []string
	title := i18n.Pick("¿Quién usa este ítem?", "Who builds this item?")
	lines = append(lines, stTitle.Render(title))
	lines = append(lines, stValue.Render(i18n.Pick("buscar ítem: ", "search item: "))+v.query+stDim.Render("▏"))
	lines = append(lines, lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW)))
	if len(v.matches) > 0 {
		matchHint := v.matches[v.itemIdx].Name
		if len(v.matches) > 1 {
			matchHint += i18n.Pickf("  (%d/%d · tab)", "  (%d/%d · tab)", v.itemIdx+1, len(v.matches))
		}
		lines = append(lines, stSection.Render("◆ "+truncate(matchHint, innerW-2)))
	} else {
		lines = append(lines, stDim.Render(i18n.Pick("Sin ítems coincidentes.", "No matching items.")))
	}
	lines = append(lines, "")

	maxRows := max(6, min(18, v.height-10))
	start := 0
	if v.rowIdx >= maxRows {
		start = v.rowIdx - maxRows + 1
	}
	end := min(len(v.report.Builders), start+maxRows)
	for i := start; i < end; i++ {
		e := v.report.Builders[i]
		who := e.ChampionName
		if v.session != nil && v.session.Game == model.GameLoL && e.Role != "" {
			who += " (" + roleShort(model.Role(e.Role)) + ")"
		}
		whoCol := fmt.Sprintf("%-24s", truncate(who, 24))
		wrTxt := wrStyle(e.WinRate, e.Games).Render("WR " + pct(e.WinRate))
		metaTxt := stDim.Render(fmt.Sprintf(" · pick %s · %s", pct(e.PickRate), e.Slot))
		if i == v.rowIdx {
			lines = append(lines,
				lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ "+whoCol)+"  "+wrTxt+metaTxt)
		} else {
			lines = append(lines, "  "+stKeyName.Render(whoCol)+"  "+wrTxt+metaTxt)
		}
	}
	if len(v.report.Builders) == 0 && len(v.matches) > 0 {
		lines = append(lines, stDim.Render(i18n.Pick("Ninguna build registrada usa este ítem.", "No loaded build uses this item.")))
	}
	return stPanel.Width(max(32, panelW-2)).MaxWidth(panelW).Render(keepPanelBG(strings.Join(lines, "\n")))
}
