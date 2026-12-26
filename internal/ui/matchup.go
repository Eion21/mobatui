package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// LoLQueryOptions selects the LoL queue mode and Elo bracket for loading.
type LoLQueryOptions struct {
	Queue model.Queue
	Tier  model.Tier
}

func (o LoLQueryOptions) effective() LoLQueryOptions {
	return LoLQueryOptions{
		Queue: o.Queue.Effective(),
		Tier:  o.Tier.Effective(),
	}
}

// MatchupRequest identifies a champion-vs-enemy counter build fetch.
type MatchupRequest struct {
	ChampID   int
	ChampKey  string
	Role      model.Role
	EnemyID   int
	EnemyKey  string
	EnemyRole model.Role
	Tier      model.Tier
}

type matchupCacheKey struct {
	ChampKey  string
	Role      model.Role
	EnemyKey  string
	EnemyRole model.Role
	Tier      model.Tier
}

type matchupBuildLoadedMsg struct {
	key   matchupCacheKey
	build *model.CleanBuild
	err   error
}

func loadMatchupCmd(loader func(MatchupRequest) (*model.ChampionBuilds, error), req MatchupRequest, key matchupCacheKey) tea.Cmd {
	return func() tea.Msg {
		if loader == nil {
			return matchupBuildLoadedMsg{
				key: key,
				err: fmt.Errorf("%s", i18n.Pick("cargador de matchups no disponible", "matchup loader unavailable")),
			}
		}
		cb, err := loader(req)
		if err != nil {
			return matchupBuildLoadedMsg{key: key, err: err}
		}
		return matchupBuildLoadedMsg{key: key, build: clean.Build(cb, clean.Options{})}
	}
}

// MatchupDiff summarizes concrete adjustments in a counter build compared
// against the champion's standard build in the same role.
type MatchupDiff struct {
	AddedCore     []string `json:"added_core,omitempty"`
	FirstItemSwap string   `json:"first_item_swap,omitempty"`
	BootsSwap     string   `json:"boots_swap,omitempty"`
	KeystoneSwap  string   `json:"keystone_swap,omitempty"`
	SpellSwap     string   `json:"spell_swap,omitempty"`
}

// Empty reports whether the counter build matches the standard baseline on all tracked choices.
func (d MatchupDiff) Empty() bool {
	return len(d.AddedCore) == 0 &&
		d.FirstItemSwap == "" &&
		d.BootsSwap == "" &&
		d.KeystoneSwap == "" &&
		d.SpellSwap == ""
}

// ComputeMatchupDiff extracts concise differences between base and vs builds.
func ComputeMatchupDiff(s *Session, base, vs *model.CleanBuild) MatchupDiff {
	var diff MatchupDiff
	if s == nil || base == nil || vs == nil {
		return diff
	}

	// Core top 3 additions.
	baseCore := map[int]bool{}
	for _, it := range base.CoreItems[:min(3, len(base.CoreItems))] {
		baseCore[it.ID] = true
	}
	for _, it := range vs.CoreItems[:min(3, len(vs.CoreItems))] {
		if !baseCore[it.ID] {
			diff.AddedCore = append(diff.AddedCore, s.ItemName(it.ID))
		}
	}

	// First purchased item slot swap (item1).
	if len(base.ItemSlots) > 0 && len(base.ItemSlots[0]) > 0 &&
		len(vs.ItemSlots) > 0 && len(vs.ItemSlots[0]) > 0 {
		bID := base.ItemSlots[0][0].ID
		vID := vs.ItemSlots[0][0].ID
		if bID > 0 && vID > 0 && bID != vID {
			diff.FirstItemSwap = s.ItemName(bID) + " → " + s.ItemName(vID)
		}
	}

	// Boots swap.
	if len(base.Boots) > 0 && len(vs.Boots) > 0 && base.Boots[0].ID != vs.Boots[0].ID {
		diff.BootsSwap = s.ItemName(vs.Boots[0].ID)
	}

	// Rune keystone swap.
	if len(base.RunePages) > 0 && len(vs.RunePages) > 0 &&
		base.RunePages[0].KeystoneID != vs.RunePages[0].KeystoneID &&
		vs.RunePages[0].KeystoneID > 0 {
		diff.KeystoneSwap = s.RuneName(vs.RunePages[0].KeystoneID)
	}

	// Summoner spell pair swap.
	if len(base.Spells) > 0 && len(vs.Spells) > 0 && base.Spells[0].IDs != vs.Spells[0].IDs {
		diff.SpellSwap = s.SpellPairName(vs.Spells[0].IDs)
	}

	return diff
}

// SummaryLine formats the matchup diff as a compact bilingual status string.
func (d MatchupDiff) SummaryLine(enemyName string) string {
	if enemyName == "" {
		enemyName = i18n.Pick("rival", "enemy")
	}
	if d.Empty() {
		return i18n.Pickf("✓ Build estándar recomendada frente a %s", "✓ Standard build recommended vs %s", enemyName)
	}
	var parts []string
	if d.FirstItemSwap != "" {
		parts = append(parts, i18n.Pick("1º: ", "1st: ")+d.FirstItemSwap)
	}
	for _, name := range d.AddedCore {
		parts = append(parts, "+"+name)
	}
	if d.BootsSwap != "" {
		parts = append(parts, i18n.Pick("Botas: ", "Boots: ")+d.BootsSwap)
	}
	if d.KeystoneSwap != "" {
		parts = append(parts, i18n.Pick("Runas: ", "Runes: ")+d.KeystoneSwap)
	}
	if d.SpellSwap != "" {
		parts = append(parts, i18n.Pick("Hechizos: ", "Spells: ")+d.SpellSwap)
	}
	return i18n.Pickf("⚡ Ajustes vs %s: ", "⚡ Counter vs %s: ", enemyName) + strings.Join(parts, " · ")
}

type enemyOption struct {
	ID   int
	Key  string
	Name string
}

type enemyPickerModel struct {
	open     bool
	query    string
	all      []enemyOption
	filtered []enemyOption
	cursor   int
}

func (p *enemyPickerModel) openWith(s *Session, excludeKey string) {
	p.all = nil
	if s != nil {
		for k, info := range s.Names.Heroes {
			if k == excludeKey || info.ID <= 0 {
				continue
			}
			name := info.Name
			if name == "" {
				name = k
			}
			p.all = append(p.all, enemyOption{ID: info.ID, Key: k, Name: name})
		}
		// Fallback to loaded session champions if static Heroes map is empty.
		if len(p.all) == 0 {
			for _, c := range s.Champions {
				if c.Key == excludeKey {
					continue
				}
				id := 0
				if b := c.Build(c.MainRoleIdx()); b != nil {
					id = b.ChampionID
				}
				if id > 0 {
					p.all = append(p.all, enemyOption{ID: id, Key: c.Key, Name: c.Name})
				}
			}
		}
	}
	sort.Slice(p.all, func(i, j int) bool { return p.all[i].Name < p.all[j].Name })
	p.query = ""
	p.cursor = 0
	p.open = true
	p.refilter()
}

func (p *enemyPickerModel) close() {
	p.open = false
	p.query = ""
	p.cursor = 0
}

func (p *enemyPickerModel) refilter() {
	qNorm := normSearchKey(p.query)
	if qNorm == "" {
		p.filtered = append([]enemyOption(nil), p.all...)
	} else {
		var out []enemyOption
		for _, opt := range p.all {
			if strings.Contains(normSearchKey(opt.Name), qNorm) || strings.Contains(normSearchKey(opt.Key), qNorm) {
				out = append(out, opt)
			}
		}
		p.filtered = out
	}
	if p.cursor >= len(p.filtered) {
		p.cursor = max(0, len(p.filtered)-1)
	}
}

func (p *enemyPickerModel) Update(msg tea.KeyMsg) (picked *enemyOption, closed bool) {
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
			opt := p.filtered[p.cursor]
			p.close()
			return &opt, true
		}
		p.close()
		return nil, true
	case s == "backspace":
		if buf := []rune(p.query); len(buf) > 0 {
			p.query = string(buf[:len(buf)-1])
			p.refilter()
		}
	case len(rs) == 1 && (unicode.IsLetter(rs[0]) || unicode.IsDigit(rs[0]) || rs[0] == ' ' || rs[0] == '\'' || rs[0] == '.' || rs[0] == '-'):
		p.query += s
		p.refilter()
	}
	return nil, false
}

func (p enemyPickerModel) View(w, h int, champName string) string {
	boxW := min(58, max(40, w-6))
	innerW := max(26, boxW-6)

	var lines []string
	title := i18n.Pickf("⚔ BUILD CONTRA RIVAL · %s", "⚔ COUNTER BUILD · %s", champName)
	lines = append(lines, stTitle.Render(truncate(title, innerW)))
	lines = append(lines, stValue.Render(i18n.Pick("buscar rival: ", "find enemy: "))+p.query+stDim.Render("▏"))
	lines = append(lines, lipgloss.NewStyle().Foreground(colBorder).Render(strings.Repeat("─", innerW)))

	maxRows := min(12, max(5, h-10))
	if len(p.filtered) == 0 {
		lines = append(lines, stDim.Render(i18n.Pick("Sin campeones coincidentes.", "No matching champions.")))
	} else {
		start := 0
		if p.cursor >= maxRows {
			start = p.cursor - maxRows + 1
		}
		end := min(len(p.filtered), start+maxRows)
		for i := start; i < end; i++ {
			opt := p.filtered[i]
			prefix := "  "
			name := truncate(opt.Name, max(10, innerW-runewidth.StringWidth(prefix)-2))
			if i == p.cursor {
				prefix = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render("▸ ")
				name = lipgloss.NewStyle().Foreground(colGoldLight).Bold(true).Render(name)
			} else {
				name = stKeyName.Render(name)
			}
			lines = append(lines, prefix+name)
		}
	}

	lines = append(lines, "", stDim.Render(i18n.Pick(
		"↑↓ elegir · enter cargar build vs · esc cancelar",
		"↑↓ select · enter load vs build · esc cancel",
	)))

	box := stPanel.Width(max(28, boxW-2)).MaxWidth(boxW).Render(keepPanelBG(strings.Join(lines, "\n")))
	return lipgloss.Place(max(w, boxW), max(h, 16), lipgloss.Center, lipgloss.Center, box)
}
