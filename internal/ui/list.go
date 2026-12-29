package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// champItem adapta un ChampEntry a la lista de bubbles: un campeón por
// fila, con todos sus roles resumidos en la descripción.
type champItem struct {
	champ      *ChampEntry
	session    *Session
	isFav      bool
	activeRole model.Role
}

func (i champItem) Title() string {
	if i.isFav {
		return "★ " + i.champ.Name
	}
	return i.champ.Name
}

func (i champItem) Description() string {
	if i.activeRole != "" {
		if b := i.champ.ByRole[i.activeRole]; b != nil {
			top := "—"
			if len(b.CoreItems) > 0 {
				top = i.session.ItemName(b.CoreItems[0].ID)
			}
			return fmt.Sprintf("%s %s · %s %s  │  top: %s",
				stValue.Render(roleShort(i.activeRole)),
				winRateStyle(b.WinRate).Render(pct(b.WinRate)),
				stDim.Render(nThousand(b.Total.Games)),
				stDim.Render(i18n.Pick("partidas", "games")),
				top)
		}
	}
	b := i.champ.Build(i.champ.MainRoleIdx())
	if b == nil {
		// Campeón sin rol canónico: no hay build que describir.
		return stDim.Render(i18n.Pick("sin datos", "no data"))
	}
	top := "—"
	if len(b.CoreItems) > 0 {
		top = i.session.ItemName(b.CoreItems[0].ID)
	}
	// Juegos sin roles (Deadlock): solo WR y partidas.
	if len(i.champ.Roles) == 1 && i.champ.Roles[0] == model.RoleAll {
		return i18n.Pickf("WR %s · %s partidas · top: %s", "WR %s · %s games · top: %s",
			winRateStyle(b.WinRate).Render(pct(b.WinRate)),
			stDim.Render(nThousand(b.Total.Games)),
			top)
	}
	parts := make([]string, 0, len(i.champ.Roles))
	for _, r := range i.champ.Roles {
		b := i.champ.ByRole[r]
		parts = append(parts, fmt.Sprintf("%s %s",
			roleShort(r),
			winRateStyle(b.WinRate).Render(pct(b.WinRate))))
	}
	return strings.Join(parts, stDim.Render(" · ")) +
		stDim.Render("  │  top: ") + top
}

// FilterValue indexa el nombre del campeón para el filtro.
func (i champItem) FilterValue() string {
	return i.champ.Name
}

// roleShort abrevia el rol para la descripción compacta.
func roleShort(r model.Role) string {
	switch r {
	case model.RoleTop:
		return "TOP"
	case model.RoleJungle:
		return "JG"
	case model.RoleMiddle:
		return "MID"
	case model.RoleBottom:
		return "ADC"
	case model.RoleSupport:
		return "SUP"
	}
	return r.String()
}

// buildList envuelve la lista de bubbles con los tipos del dominio.
type buildList struct {
	list.Model
	session *Session
	// sortMode: 0 WR desc · 1 partidas desc · 2 nombre A-Z.
	sortMode int
	// filterBuf acumula el texto del filtro propio (SetFilterText).
	filterBuf  string
	roleFilter model.Role
	favOnly    bool
	favorites  map[string]bool
}

// SortModes son los órdenes disponibles, en ciclo con `tab`.
var SortModes = []string{"WR ▼", "Partidas ▼", "Nombre"}

// sortModeLabel devuelve la etiqueta localizada del modo de ordenación.
func sortModeLabel(mode int) string {
	switch mode {
	case 1:
		return i18n.Pick("Partidas ▼", "Games ▼")
	case 2:
		return i18n.Pick("Nombre", "Name")
	default:
		return "WR ▼"
	}
}

func newBuildList() buildList {
	l := list.New([]list.Item{}, newListDelegate(), 60, 12)
	l.Title = i18n.Pick("Campeones", "Champions")
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.Styles.Title = stSection
	l.Styles.TitleBar = lipgloss.NewStyle().Padding(0, 0, 0, 1)
	l.FilterInput.Prompt = stValue.Render(i18n.Pick("filtrar: ", "filter: "))
	// El filtro lo lleva buildList (escribir = filtrar): la tecla `/`
	// de bubbles abriría un segundo modo de filtrado que pelea con él.
	l.KeyMap.Filter.SetEnabled(false)
	// La salida la gestiona App: bubbles/list no debe emitir tea.Quit al
	// pulsar `q` o `esc` (rompería la búsqueda de Qiyana/Quinn).
	l.DisableQuitKeybindings()
	return buildList{Model: l}
}

func newListDelegate() list.DefaultDelegate {
	d := list.NewDefaultDelegate()
	d.Styles.NormalTitle = stKeyName
	d.Styles.NormalDesc = stDim
	d.Styles.SelectedTitle = lipgloss.NewStyle().
		Foreground(colGoldLight).Bold(true).
		BorderLeft(true).BorderLeftForeground(colGold).PaddingLeft(1)
	d.Styles.SelectedDesc = lipgloss.NewStyle().
		Foreground(colTeal).
		BorderLeft(true).BorderLeftForeground(colGold).PaddingLeft(1)
	d.SetHeight(2)
	return d
}

// sortChampions ordena una copia de la lista según el modo.
func sortChampions(champs []*ChampEntry, mode int) []*ChampEntry {
	return sortChampionsForRole(champs, mode, "")
}

func sortChampionsForRole(champs []*ChampEntry, mode int, role model.Role) []*ChampEntry {
	out := append([]*ChampEntry(nil), champs...)
	buildOf := func(c *ChampEntry) *model.CleanBuild {
		if role != "" {
			if b := c.ByRole[role]; b != nil {
				return b
			}
		}
		return c.Build(c.MainRoleIdx())
	}
	wrOf := func(c *ChampEntry) float64 {
		if b := buildOf(c); b != nil {
			return b.WinRate
		}
		return 0
	}
	gamesOf := func(c *ChampEntry) int {
		if b := buildOf(c); b != nil {
			return b.Total.Games
		}
		return 0
	}
	wilsonOf := func(c *ChampEntry) float64 {
		if b := buildOf(c); b != nil {
			return clean.WilsonLower(b.Total.Wins, b.Total.Games)
		}
		return 0
	}
	switch mode {
	case 1: // partidas
		sort.SliceStable(out, func(i, j int) bool {
			return gamesOf(out[i]) > gamesOf(out[j])
		})
	case 2: // nombre
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	default: // WR por límite inferior de Wilson
		// Ordenar por el WR crudo pone arriba a quien tiene 3 partidas
		// al 100%: Wilson penaliza las muestras pequeñas, igual que en
		// ítems y runas.
		sort.SliceStable(out, func(i, j int) bool {
			wi, wj := wilsonOf(out[i]), wilsonOf(out[j])
			if wi != wj {
				return wi > wj
			}
			return wrOf(out[i]) > wrOf(out[j])
		})
	}
	return out
}

// mainWR/mainGames: métricas del rol principal para ordenar la lista.
// Build() ya resuelve el índice con guard, así que un campeón sin roles
// no puede desbordar aquí.
func mainWR(c *ChampEntry) float64 {
	if b := c.Build(c.MainRoleIdx()); b != nil {
		return b.WinRate
	}
	return 0
}

func mainGames(c *ChampEntry) int {
	if b := c.Build(c.MainRoleIdx()); b != nil {
		return b.Total.Games
	}
	return 0
}

// mainWilson es el límite inferior de Wilson del rol principal: la
// métrica con la que se ordena "WR ▼" para no premiar muestras
// pequeñas.
func mainWilson(c *ChampEntry) float64 {
	if b := c.Build(c.MainRoleIdx()); b != nil {
		return clean.WilsonLower(b.Total.Wins, b.Total.Games)
	}
	return 0
}

// rebuildItems refreshes list items using active role filter, favorites filter,
// and sort mode while keeping the highlighted champion and text filter intact.
func (bl *buildList) rebuildItems() {
	if bl.session == nil {
		return
	}
	prevKey := ""
	if sel := bl.SelectedChampion(); sel != nil {
		prevKey = sel.Key
	}
	prevFilter := bl.filterBuf

	filtered := make([]*ChampEntry, 0, len(bl.session.Champions))
	for _, c := range bl.session.Champions {
		if bl.roleFilter != "" && c.ByRole[bl.roleFilter] == nil {
			continue
		}
		if bl.favOnly && !bl.favorites[c.Key] {
			continue
		}
		filtered = append(filtered, c)
	}
	ordered := sortChampionsForRole(filtered, bl.sortMode, bl.roleFilter)
	items := make([]list.Item, 0, len(ordered))
	for _, c := range ordered {
		items = append(items, champItem{
			champ:      c,
			session:    bl.session,
			isFav:      bl.favorites[c.Key],
			activeRole: bl.roleFilter,
		})
	}
	_ = bl.Model.SetItems(items)
	if prevFilter != "" {
		bl.filterBuf = prevFilter
		bl.Model.SetFilterText(prevFilter)
	}
	if prevKey != "" {
		bl.SelectChampion(prevKey)
	}
}

// SetFavorites updates the favorite key set and refreshes list decorations/filtering.
func (bl *buildList) SetFavorites(keys []string) {
	if len(keys) == 0 {
		bl.favorites = nil
	} else {
		m := make(map[string]bool, len(keys))
		for _, k := range keys {
			if k != "" {
				m[k] = true
			}
		}
		bl.favorites = m
	}
	bl.rebuildItems()
}

// SetRoleFilter filters LoL champions to those with data for role r ("" = all).
func (bl *buildList) SetRoleFilter(r model.Role) {
	if bl.session == nil || bl.session.Game != model.GameLoL {
		return
	}
	if bl.roleFilter == r {
		return
	}
	bl.roleFilter = r
	bl.rebuildItems()
}

// CycleRoleFilter cycles "" -> TOP -> JUNGLE -> MIDDLE -> BOTTOM -> SUPPORT -> "".
func (bl *buildList) CycleRoleFilter(delta int) model.Role {
	if bl.session == nil || bl.session.Game != model.GameLoL {
		return ""
	}
	order := append([]model.Role{""}, model.AllRoles...)
	cur := 0
	for i, r := range order {
		if r == bl.roleFilter {
			cur = i
			break
		}
	}
	next := (cur + delta) % len(order)
	if next < 0 {
		next += len(order)
	}
	bl.roleFilter = order[next]
	bl.rebuildItems()
	return bl.roleFilter
}

// ToggleFavOnly toggles showing only favorited champions/heroes.
func (bl *buildList) ToggleFavOnly() bool {
	bl.favOnly = !bl.favOnly
	bl.rebuildItems()
	return bl.favOnly
}

// RoleFilter returns the currently active LoL role filter ("" = all).
func (bl buildList) RoleFilter() model.Role { return bl.roleFilter }

// FavOnly reports whether the favorites-only filter is enabled.
func (bl buildList) FavOnly() bool { return bl.favOnly }

// LoadSession rellena la lista con un ítem por campeón/héroe, ordenado
// según el modo.
func (bl *buildList) LoadSession(s *Session, sortMode int) {
	bl.session = s
	bl.sortMode = sortMode
	bl.filterBuf = ""
	bl.roleFilter = ""
	bl.favOnly = false
	bl.Model.ResetFilter()
	bl.Title = i18n.Pick("Campeones", "Champions")
	if s.Game == model.GameDeadlock {
		bl.Title = i18n.Pick("Héroes", "Heroes")
	}
	bl.FilterInput.Prompt = stValue.Render(i18n.Pick("filtrar: ", "filter: "))
	bl.rebuildItems()
}

// SelectChampion mueve el cursor al campeón indicado (restaurar la
// última sesión); false si no está.
func (bl *buildList) SelectChampion(key string) bool {
	for i, it := range bl.Items() {
		if ci, ok := it.(champItem); ok && ci.champ.Key == key {
			bl.Select(i)
			return true
		}
	}
	return false
}

// CycleSort avanza al siguiente orden y reordena la lista.
func (bl *buildList) CycleSort() string {
	bl.sortMode = (bl.sortMode + 1) % len(SortModes)
	bl.rebuildItems()
	return sortModeLabel(bl.sortMode)
}

// Counts devuelve (visibles, total) respetando el filtro.
func (bl buildList) Counts() (int, int) {
	return len(bl.VisibleItems()), len(bl.Items())
}

// SelectedChampion devuelve el campeón bajo el cursor (nil si no hay).
func (bl buildList) SelectedChampion() *ChampEntry {
	it, ok := bl.SelectedItem().(champItem)
	if !ok {
		return nil
	}
	return it.champ
}

// FilterActive expone si el filtro está en uso (escribiendo o
// aplicado).
func (bl buildList) FilterActive() bool {
	return bl.FilterState() != list.Unfiltered
}

// Update enruta los mensajes y filtra al escribir: la primera letra
// no reservada activa el filtro; mientras está aplicado, letras y
// dígitos lo refinan, backspace borra y esc cancela (desde App).
func (bl buildList) Update(msg tea.Msg) (buildList, tea.Cmd) {
	if km, ok := msg.(tea.KeyMsg); ok {
		s := km.String()
		rs := []rune(s)
		switch bl.FilterState() {
		case list.Unfiltered:
			if len(rs) == 1 && unicode.IsLetter(rs[0]) {
				bl.filterBuf = s
				bl.Model.SetFilterText(s)
				return bl, nil
			}
		case list.FilterApplied:
			switch {
			case s == "esc":
				bl.filterBuf = ""
				bl.Model.ResetFilter()
				return bl, nil
			case s == "backspace":
				if buf := []rune(bl.filterBuf); len(buf) > 0 {
					bl.filterBuf = string(buf[:len(buf)-1])
				}
				if bl.filterBuf == "" {
					bl.Model.ResetFilter()
				} else {
					bl.Model.SetFilterText(bl.filterBuf)
				}
				return bl, nil
			case len(rs) == 1 && (unicode.IsLetter(rs[0]) || unicode.IsDigit(rs[0]) || rs[0] == ' ' || rs[0] == '\'' || rs[0] == '.' || rs[0] == '-'):
				bl.filterBuf += s
				bl.Model.SetFilterText(bl.filterBuf)
				return bl, nil
			}
		}
	}
	m, cmd := bl.Model.Update(msg)
	bl.Model = m
	return bl, cmd
}

func (bl *buildList) Resize(w, h int) {
	// Reserve 6 lines for breadcrumb header, filter toolbar, and footer.
	bl.Model.SetSize(w, max(6, h-6))
}

// pct formatea 0.539 → "53.9%".
func pct(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}

// nThousand formatea 48213 → "48.2k".
func nThousand(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}
