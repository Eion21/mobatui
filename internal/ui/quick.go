package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/staticdata"
)

// ParseGameArg normalizes a CLI game identifier into a supported model.Game.
func ParseGameArg(s string) (model.Game, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lol", "league", "leagueoflegends", "league-of-legends":
		return model.GameLoL, true
	case "deadlock", "dl":
		return model.GameDeadlock, true
	default:
		return "", false
	}
}

// ParseRoleArg normalizes a CLI role alias (English or Spanish) to model.Role.
func ParseRoleArg(s string) (model.Role, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "top":
		return model.RoleTop, true
	case "jg", "jng", "jungle", "jungla":
		return model.RoleJungle, true
	case "mid", "middle", "medio":
		return model.RoleMiddle, true
	case "bot", "bottom", "adc", "carry":
		return model.RoleBottom, true
	case "sup", "supp", "support", "soporte":
		return model.RoleSupport, true
	case "all":
		return model.RoleAll, true
	default:
		return "", false
	}
}

// ResolveQuickTarget parses positional CLI arguments of the form:
// <game> [champion/hero] [role].
func ResolveQuickTarget(args []string) (g model.Game, champQuery string, role model.Role, err error) {
	if len(args) == 0 {
		return "", "", "", fmt.Errorf("%s", i18n.Pick(
			"indica un juego: lol o deadlock",
			"specify a game: lol or deadlock",
		))
	}
	g, ok := ParseGameArg(args[0])
	if !ok {
		return "", "", "", fmt.Errorf("%s", i18n.Pickf(
			"juego desconocido %q: usa lol o deadlock",
			"unknown game %q: use lol or deadlock",
			args[0],
		))
	}
	if len(args) == 1 {
		return g, "", "", nil
	}
	if g == model.GameLoL && len(args) >= 3 {
		if r, ok := ParseRoleArg(args[len(args)-1]); ok {
			return g, strings.TrimSpace(strings.Join(args[1:len(args)-1], " ")), r, nil
		}
	}
	return g, strings.TrimSpace(strings.Join(args[1:], " ")), "", nil
}

// ResolveQuickMatchupTarget parses positional CLI arguments of the form:
// <game> <champ> [role] vs <enemy> [enemyRole]
// When no "vs" separator is present, it delegates to ResolveQuickTarget with isMatchup=false.
func ResolveQuickMatchupTarget(args []string) (g model.Game, champQuery string, champRole model.Role, enemyQuery string, enemyRole model.Role, isMatchup bool, err error) {
	if len(args) == 0 {
		g, champQuery, champRole, err = ResolveQuickTarget(args)
		return g, champQuery, champRole, "", "", false, err
	}
	g, ok := ParseGameArg(args[0])
	if !ok {
		g, champQuery, champRole, err = ResolveQuickTarget(args)
		return g, champQuery, champRole, "", "", false, err
	}
	rest := args[1:]
	vsIdx := -1
	for i, tok := range rest {
		if strings.EqualFold(tok, "vs") {
			vsIdx = i
			break
		}
	}
	if vsIdx < 0 {
		g, champQuery, champRole, err = ResolveQuickTarget(args)
		return g, champQuery, champRole, "", "", false, err
	}
	parseSide := func(toks []string) (string, model.Role, error) {
		if len(toks) == 0 {
			return "", "", fmt.Errorf("%s", i18n.Pick(
				"indica ambos campeones: mobatui lol <campeón> [rol] vs <rival> [rol]",
				"specify both champions: mobatui lol <champion> [role] vs <enemy> [role]",
			))
		}
		if g == model.GameLoL && len(toks) >= 2 {
			if r, ok := ParseRoleArg(toks[len(toks)-1]); ok {
				return strings.TrimSpace(strings.Join(toks[:len(toks)-1], " ")), r, nil
			}
		}
		return strings.TrimSpace(strings.Join(toks, " ")), "", nil
	}
	champQuery, champRole, err = parseSide(rest[:vsIdx])
	if err != nil {
		return "", "", "", "", "", true, err
	}
	enemyQuery, enemyRole, err = parseSide(rest[vsIdx+1:])
	if err != nil {
		return "", "", "", "", "", true, err
	}
	return g, champQuery, champRole, enemyQuery, enemyRole, true, nil
}

func normSearchKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch r {
		case 'á', 'à', 'ä', 'â':
			r = 'a'
		case 'é', 'è', 'ë', 'ê':
			r = 'e'
		case 'í', 'ì', 'ï', 'î':
			r = 'i'
		case 'ó', 'ò', 'ö', 'ô':
			r = 'o'
		case 'ú', 'ù', 'ü', 'û':
			r = 'u'
		case 'ñ':
			r = 'n'
		case ' ', '\'', '.', '-':
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FindChampion resolves a user query against session champions/heroes using:
// exact match > unique prefix > unique substring.
// When multiple entries tie, it returns (nil, matches).
func FindChampion(s *Session, query string) (*ChampEntry, []*ChampEntry) {
	if s == nil {
		return nil, nil
	}
	q := normSearchKey(query)
	if q == "" {
		return nil, nil
	}
	for _, c := range s.Champions {
		if normSearchKey(c.Key) == q || normSearchKey(c.Name) == q {
			return c, nil
		}
	}
	var prefix []*ChampEntry
	for _, c := range s.Champions {
		if strings.HasPrefix(normSearchKey(c.Name), q) || strings.HasPrefix(normSearchKey(c.Key), q) {
			prefix = append(prefix, c)
		}
	}
	if len(prefix) == 1 {
		return prefix[0], nil
	}
	if len(prefix) > 1 {
		return nil, prefix
	}
	var substr []*ChampEntry
	for _, c := range s.Champions {
		if strings.Contains(normSearchKey(c.Name), q) || strings.Contains(normSearchKey(c.Key), q) {
			substr = append(substr, c)
		}
	}
	if len(substr) == 1 {
		return substr[0], nil
	}
	if len(substr) > 1 {
		return nil, substr
	}
	return nil, nil
}

// ResolveQuickBuild locates the requested champion/hero and role build.
func ResolveQuickBuild(s *Session, champQuery string, role model.Role) (*ChampEntry, *model.CleanBuild, error) {
	champ, matches := FindChampion(s, champQuery)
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
		return nil, nil, fmt.Errorf("%s", i18n.Pickf(
			"%q coincide con varios nombres: %s%s",
			"%q matches multiple entries: %s%s",
			champQuery, strings.Join(names, ", "), more,
		))
	}
	if champ == nil {
		return nil, nil, fmt.Errorf("%s", i18n.Pickf(
			"no se encontró %q en %s",
			"%q not found in %s",
			champQuery, s.Game.DisplayName(),
		))
	}
	if len(champ.Roles) == 0 {
		return nil, nil, fmt.Errorf("%s", i18n.Pickf(
			"%s no tiene datos de build",
			"%s has no build data",
			champ.Name,
		))
	}
	if role == "" {
		return champ, champ.Build(champ.MainRoleIdx()), nil
	}
	b, ok := champ.ByRole[role]
	if !ok || b == nil {
		avail := make([]string, 0, len(champ.Roles))
		for _, r := range champ.Roles {
			avail = append(avail, r.String())
		}
		return nil, nil, fmt.Errorf("%s", i18n.Pickf(
			"%s no tiene datos para el rol %s (disponibles: %s)",
			"%s has no data for role %s (available: %s)",
			champ.Name, role.String(), strings.Join(avail, ", "),
		))
	}
	return champ, b, nil
}

// QuickQuery identifies a user-supplied champion/hero lookup and optional role.
type QuickQuery struct {
	Query string
	Role  model.Role
}

// QuickTargetSpec identifies a resolved champion/hero ID, static key, and optional role.
type QuickTargetSpec struct {
	ID   int
	Key  string
	Role model.Role
}

// ResolveHeroFromCatalog resolves a query against a static provider Heroes map
// using exact > unique prefix > unique substring priority.
func ResolveHeroFromCatalog(heroes map[string]staticdata.HeroInfo, query string) (string, staticdata.HeroInfo, []staticdata.HeroInfo) {
	q := normSearchKey(query)
	if q == "" || len(heroes) == 0 {
		return "", staticdata.HeroInfo{}, nil
	}
	type pair struct {
		key  string
		info staticdata.HeroInfo
	}
	all := make([]pair, 0, len(heroes))
	for k, info := range heroes {
		all = append(all, pair{key: k, info: info})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].info.Name < all[j].info.Name })

	for _, p := range all {
		if normSearchKey(p.key) == q || normSearchKey(p.info.Name) == q {
			return p.key, p.info, nil
		}
	}
	var prefix []pair
	for _, p := range all {
		if strings.HasPrefix(normSearchKey(p.info.Name), q) || strings.HasPrefix(normSearchKey(p.key), q) {
			prefix = append(prefix, p)
		}
	}
	if len(prefix) == 1 {
		return prefix[0].key, prefix[0].info, nil
	}
	if len(prefix) > 1 {
		infos := make([]staticdata.HeroInfo, 0, len(prefix))
		for _, p := range prefix {
			infos = append(infos, p.info)
		}
		return "", staticdata.HeroInfo{}, infos
	}
	var substr []pair
	for _, p := range all {
		if strings.Contains(normSearchKey(p.info.Name), q) || strings.Contains(normSearchKey(p.key), q) {
			substr = append(substr, p)
		}
	}
	if len(substr) == 1 {
		return substr[0].key, substr[0].info, nil
	}
	if len(substr) > 1 {
		infos := make([]staticdata.HeroInfo, 0, len(substr))
		for _, p := range substr {
			infos = append(infos, p.info)
		}
		return "", staticdata.HeroInfo{}, infos
	}
	return "", staticdata.HeroInfo{}, nil
}

// LoadTargetedSession loads only the requested champion(s)/hero(es) when the
// loader provides SingleBuildLoaders[g] and a static Heroes catalog; otherwise
// falls back cleanly to LoadSession.
func LoadTargetedSession(g model.Game, targets []QuickQuery, l Loader) (*Session, error) {
	return LoadTargetedSessionWithOptions(g, targets, LoLQueryOptions{}, l)
}

// LoadTargetedSessionWithOptions loads only the requested champion(s)/hero(es)
// honoring LoL queue and Elo tier options without falling back to SR Emerald+
// fixtures on non-default LoL queries.
func LoadTargetedSessionWithOptions(g model.Game, targets []QuickQuery, opts LoLQueryOptions, l Loader) (*Session, error) {
	opts = opts.effective()
	isDefaultLoL := g != model.GameLoL || (opts.Queue == model.QueueRanked && opts.Tier == model.TierEmeraldPlus)
	single := l.SingleBuildLoaders[g]
	provider := l.Providers[g]
	if provider == nil || len(targets) == 0 {
		return LoadSessionWithOptions(g, opts, l)
	}
	if g == model.GameLoL && l.LoLSingleBuildLoader == nil && (!isDefaultLoL || single == nil) {
		return LoadSessionWithOptions(g, opts, l)
	}
	if g != model.GameLoL && single == nil {
		return LoadSessionWithOptions(g, opts, l)
	}
	heroes, err := provider.Heroes()
	if err != nil || len(heroes) == 0 {
		return LoadSessionWithOptions(g, opts, l)
	}
	specs := make([]QuickTargetSpec, 0, len(targets))
	for _, t := range targets {
		key, info, matches := ResolveHeroFromCatalog(heroes, t.Query)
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
			return nil, fmt.Errorf("%s", i18n.Pickf(
				"%q coincide con varios nombres: %s%s",
				"%q matches multiple entries: %s%s",
				t.Query, strings.Join(names, ", "), more,
			))
		}
		if key == "" {
			return nil, fmt.Errorf("%s", i18n.Pickf(
				"no se encontró %q en %s",
				"%q not found in %s",
				t.Query, g.DisplayName(),
			))
		}
		specs = append(specs, QuickTargetSpec{ID: info.ID, Key: key, Role: t.Role})
	}
	var cbs []*model.ChampionBuilds
	if g == model.GameLoL && l.LoLSingleBuildLoader != nil {
		cbs, err = l.LoLSingleBuildLoader(specs, opts)
	} else {
		cbs, err = single(specs)
	}
	if err != nil {
		return nil, err
	}
	return buildSessionFromRawOpts(g, opts, cbs, l), nil
}

// LoadMatchupSession loads a LoL champion-vs-enemy counter build alongside a
// best-effort standard baseline build for computing counter adjustments.
func LoadMatchupSession(champQuery string, champRole model.Role, enemyQuery string, enemyRole model.Role, tier model.Tier, l Loader) (*Session, *ChampEntry, *model.CleanBuild, *model.CleanBuild, error) {
	provider := l.Providers[model.GameLoL]
	if provider == nil {
		return nil, nil, nil, nil, fmt.Errorf("%s", i18n.Pick(
			"catálogo de campeones de LoL no disponible",
			"LoL champion catalog unavailable",
		))
	}
	if l.LoLMatchupLoader == nil {
		return nil, nil, nil, nil, fmt.Errorf("%s", i18n.Pick(
			"cargador de matchups no disponible",
			"matchup loader unavailable",
		))
	}
	heroes, err := provider.Heroes()
	if err != nil || len(heroes) == 0 {
		return nil, nil, nil, nil, fmt.Errorf("%s", i18n.Pick(
			"no se pudo cargar el catálogo de campeones de LoL",
			"failed to load LoL champion catalog",
		))
	}
	resolve := func(query string) (string, staticdata.HeroInfo, error) {
		key, info, matches := ResolveHeroFromCatalog(heroes, query)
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
			return "", staticdata.HeroInfo{}, fmt.Errorf("%s", i18n.Pickf(
				"%q coincide con varios nombres: %s%s",
				"%q matches multiple entries: %s%s",
				query, strings.Join(names, ", "), more,
			))
		}
		if key == "" {
			return "", staticdata.HeroInfo{}, fmt.Errorf("%s", i18n.Pickf(
				"no se encontró %q en %s",
				"%q not found in %s",
				query, model.GameLoL.DisplayName(),
			))
		}
		return key, info, nil
	}

	champKey, champInfo, err := resolve(champQuery)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	enemyKey, enemyInfo, err := resolve(enemyQuery)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if champKey == enemyKey || (champInfo.ID > 0 && champInfo.ID == enemyInfo.ID) {
		return nil, nil, nil, nil, fmt.Errorf("%s", i18n.Pickf(
			"elige dos campeones distintos (recibido %s vs %s)",
			"choose two different champions (got %s vs %s)",
			champInfo.Name, enemyInfo.Name,
		))
	}

	opts := LoLQueryOptions{Queue: model.QueueRanked, Tier: tier.Effective()}
	var (
		s     *Session
		champ *ChampEntry
		base  *model.CleanBuild
	)
	if baseSess, bErr := LoadTargetedSessionWithOptions(model.GameLoL, []QuickQuery{{Query: champKey, Role: champRole}}, opts, l); bErr == nil && baseSess != nil {
		s = baseSess
		if c, b, rErr := ResolveQuickBuild(baseSess, champKey, champRole); rErr == nil {
			champ, base = c, b
		}
	}

	reqRole := champRole
	if reqRole == "" && base != nil {
		reqRole = base.Role
	}
	rawVS, err := l.LoLMatchupLoader(MatchupRequest{
		ChampID:   champInfo.ID,
		ChampKey:  champKey,
		Role:      reqRole,
		EnemyID:   enemyInfo.ID,
		EnemyKey:  enemyKey,
		EnemyRole: enemyRole,
		Tier:      opts.Tier,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	vs := clean.Build(rawVS, clean.Options{})
	if s == nil {
		s = buildSessionFromRawOpts(model.GameLoL, opts, nil, l)
	}
	if vs.Matchup == nil {
		vs.Matchup = &model.MatchupContext{
			EnemyID:   enemyInfo.ID,
			EnemyKey:  enemyKey,
			EnemyName: enemyInfo.Name,
			EnemyRole: enemyRole,
		}
	} else {
		if vs.Matchup.EnemyID == 0 {
			vs.Matchup.EnemyID = enemyInfo.ID
		}
		if vs.Matchup.EnemyKey == "" {
			vs.Matchup.EnemyKey = enemyKey
		}
		if vs.Matchup.EnemyName == "" {
			if n := s.Names.HeroNameByID[enemyInfo.ID]; n != "" {
				vs.Matchup.EnemyName = n
			} else {
				vs.Matchup.EnemyName = enemyInfo.Name
			}
		}
		if vs.Matchup.EnemyRole == "" && enemyRole != "" {
			vs.Matchup.EnemyRole = enemyRole
		}
	}
	if vs.Queue == "" {
		vs.Queue = model.QueueRanked
	}
	if vs.Tier == "" {
		vs.Tier = opts.Tier
	}
	if champ == nil {
		name := champInfo.Name
		if name == "" {
			name = champKey
		}
		champ = &ChampEntry{
			Key:    champKey,
			Name:   name,
			Title:  champInfo.Title,
			Roles:  []model.Role{vs.Role},
			ByRole: map[model.Role]*model.CleanBuild{vs.Role: vs},
		}
	} else if vs.Role != "" && (base == nil || base.Role != vs.Role) {
		if match := champ.ByRole[vs.Role]; match != nil {
			base = match
		}
	}
	return s, champ, base, vs, nil
}

// ─── JSON reports ──────────────────────────────────────────────────

// QuickItemReport describes a recommended item in quick CLI JSON output.
type QuickItemReport struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	WinRate   float64 `json:"win_rate"`
	PickRate  float64 `json:"pick_rate"`
	Games     int     `json:"games"`
	AvgBuyMin float64 `json:"avg_buy_min,omitempty"`
	Cost      int     `json:"cost,omitempty"`
	Tier      int     `json:"tier,omitempty"`
	Category  string  `json:"category,omitempty"`
}

// QuickRouteStepReport describes a step of a composed LoL purchase route.
type QuickRouteStepReport struct {
	Order     int    `json:"order"`
	ID        int    `json:"id"`
	Name      string `json:"name"`
	BuyMinute int    `json:"buy_minute,omitempty"`
	Boots     bool   `json:"boots,omitempty"`
	Quest     bool   `json:"quest,omitempty"`
}

// QuickRouteReport summarizes the composed purchase route (LoL only).
type QuickRouteReport struct {
	Steps            []QuickRouteStepReport `json:"steps"`
	Note             string                 `json:"note"`
	Complete         bool                   `json:"complete"`
	IncompleteReason string                 `json:"incomplete_reason,omitempty"`
}

// QuickRunesReport describes the top rune page (LoL only).
type QuickRunesReport struct {
	PrimaryTree   string   `json:"primary_tree"`
	SecondaryTree string   `json:"secondary_tree"`
	Keystone      string   `json:"keystone"`
	Primary       []string `json:"primary"`
	Secondary     []string `json:"secondary"`
	Shards        []string `json:"shards"`
	WinRate       float64  `json:"win_rate"`
	Games         int      `json:"games"`
}

// QuickSpellsReport describes the top summoner spell pair (LoL only).
type QuickSpellsReport struct {
	Names   string  `json:"names"`
	WinRate float64 `json:"win_rate"`
	Games   int     `json:"games"`
}

// QuickSkillsReport describes skill max priority and optional full order.
type QuickSkillsReport struct {
	Priority []string `json:"priority"`
	Sequence string   `json:"sequence,omitempty"`
}

// QuickMatchupReport describes a hero matchup or synergy entry.
type QuickMatchupReport struct {
	HeroID  int     `json:"hero_id"`
	Name    string  `json:"name"`
	WinRate float64 `json:"win_rate"`
	Games   int     `json:"games"`
}

// QuickBuildReport is the JSON payload for `mobatui <game> <champ> --json`.
type QuickBuildReport struct {
	Game          string                `json:"game"`
	Queue         string                `json:"queue,omitempty"`
	Tier          string                `json:"tier,omitempty"`
	Key           string                `json:"key"`
	Name          string                `json:"name"`
	Title         string                `json:"title,omitempty"`
	Role          string                `json:"role"`
	Roles         []string              `json:"roles"`
	Patch         string                `json:"patch,omitempty"`
	CatalogPatch  string                `json:"catalog_patch,omitempty"`
	Source        string                `json:"source,omitempty"`
	DataState     string                `json:"data_state,omitempty"`
	Games         int                   `json:"games"`
	Wins          int                   `json:"wins"`
	WinRate       float64               `json:"win_rate"`
	WilsonLower   float64               `json:"wilson_lower"`
	WilsonUpper   float64               `json:"wilson_upper"`
	Matchup       *model.MatchupContext `json:"matchup,omitempty"`
	CounterDiff   *MatchupDiff          `json:"counter_diff,omitempty"`
	Route         *QuickRouteReport     `json:"route,omitempty"`
	CoreItems     []QuickItemReport     `json:"core_items"`
	Boots         []QuickItemReport     `json:"boots,omitempty"`
	Runes         *QuickRunesReport     `json:"runes,omitempty"`
	Spells        *QuickSpellsReport    `json:"spells,omitempty"`
	Skills        *QuickSkillsReport    `json:"skills,omitempty"`
	BestMatchups  []QuickMatchupReport  `json:"best_matchups,omitempty"`
	WorstMatchups []QuickMatchupReport  `json:"worst_matchups,omitempty"`
	Synergies     []QuickMatchupReport  `json:"synergies,omitempty"`
}

// QuickListEntry summarizes a single champion/hero for `mobatui <game> --json`.
type QuickListEntry struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	MainRole    string   `json:"main_role"`
	Roles       []string `json:"roles"`
	WinRate     float64  `json:"win_rate"`
	WilsonLower float64  `json:"wilson_lower"`
	Games       int      `json:"games"`
	TopItem     string   `json:"top_item,omitempty"`
}

// QuickListReport is the JSON payload for `mobatui <game> --json`.
type QuickListReport struct {
	Game         string           `json:"game"`
	Queue        string           `json:"queue,omitempty"`
	Tier         string           `json:"tier,omitempty"`
	CatalogPatch string           `json:"catalog_patch,omitempty"`
	Source       string           `json:"source,omitempty"`
	DataState    string           `json:"data_state,omitempty"`
	Count        int              `json:"count"`
	Entries      []QuickListEntry `json:"entries"`
}

func matchupEnemyLabel(m *model.MatchupContext) string {
	if m == nil {
		return ""
	}
	if m.EnemyName != "" {
		return m.EnemyName
	}
	return m.EnemyKey
}

func formatBuildTitle(g model.Game, champName string, b *model.CleanBuild) string {
	title := champName
	if g == model.GameLoL && b != nil {
		switch {
		case b.Queue == model.QueueARAM:
			title += " (ARAM)"
		case b.Matchup != nil:
			enemy := matchupEnemyLabel(b.Matchup)
			if b.Role != "" {
				title += fmt.Sprintf(" (%s vs %s)", b.Role.String(), enemy)
			} else {
				title += fmt.Sprintf(" (vs %s)", enemy)
			}
		case b.Role != "":
			title += " (" + b.Role.String() + ")"
		}
	}
	return title
}

// BuildQuickReport constructs a structured report for a single build.
func BuildQuickReport(s *Session, champ *ChampEntry, b *model.CleanBuild) QuickBuildReport {
	return BuildQuickReportWithDiff(s, champ, b, nil)
}

// BuildQuickReportWithDiff constructs a structured report for a build,
// attaching a counter-adjustment diff when b is a matchup build and base is non-nil.
func BuildQuickReportWithDiff(s *Session, champ *ChampEntry, b, base *model.CleanBuild) QuickBuildReport {
	lo, hi := clean.WilsonInterval(b.Total.Wins, b.Total.Games)
	roles := make([]string, 0, len(champ.Roles))
	for _, r := range champ.Roles {
		roles = append(roles, r.String())
	}
	rep := QuickBuildReport{
		Game:         string(s.Game),
		Key:          champ.Key,
		Name:         champ.Name,
		Title:        champ.Title,
		Role:         b.Role.String(),
		Roles:        roles,
		Patch:        b.Patch,
		CatalogPatch: s.Version,
		Source:       b.Source,
		DataState:    s.DataKind,
		Games:        b.Total.Games,
		Wins:         b.Total.Wins,
		WinRate:      b.WinRate,
		WilsonLower:  lo,
		WilsonUpper:  hi,
		Matchup:      b.Matchup,
		CoreItems:    buildQuickItems(s, b.CoreItems, 8),
		Boots:        buildQuickItems(s, b.Boots, 2),
	}
	if s.Game == model.GameLoL {
		q := b.Queue
		if q == "" {
			q = s.Queue
		}
		if q != "" {
			rep.Queue = string(q)
		}
		t := b.Tier
		if t == "" {
			t = s.Tier
		}
		if t != "" {
			rep.Tier = string(t)
		}
	}
	if b.Matchup != nil && base != nil {
		d := ComputeMatchupDiff(s, base, b)
		rep.CounterDiff = &d
	}

	if s.Game == model.GameLoL {
		if plan := s.LolPlan(b, champ.Key, b.Role, s.MissionStateFor(b.Role)); plan != nil && len(plan.Steps) > 0 {
			steps := make([]QuickRouteStepReport, 0, len(plan.Steps))
			for i, st := range plan.Steps {
				name := st.Name
				if name == "" {
					name = s.ItemName(st.Item)
				}
				steps = append(steps, QuickRouteStepReport{
					Order:     i + 1,
					ID:        st.Item,
					Name:      name,
					BuyMinute: st.BuyMinute,
					Boots:     st.Boots,
					Quest:     st.Quest,
				})
			}
			rr := &QuickRouteReport{
				Steps: steps,
				Note: i18n.Pick(
					"ruta compuesta a partir de posiciones de compra observadas",
					"composed from observed purchase positions",
				),
				Complete: plan.Complete,
			}
			if !plan.Complete {
				rr.IncompleteReason = planIncompleteReason(plan)
			}
			rep.Route = rr
		}
	}

	if len(b.RunePages) > 0 {
		p := b.RunePages[0]
		prim := make([]string, 0, len(p.PrimaryIDs))
		for _, id := range p.PrimaryIDs {
			prim = append(prim, s.RuneName(id))
		}
		sec := make([]string, 0, len(p.SecondaryIDs))
		for _, id := range p.SecondaryIDs {
			sec = append(sec, s.RuneName(id))
		}
		shards := make([]string, 0, len(p.Shards))
		for _, id := range p.Shards {
			if id != 0 {
				shards = append(shards, s.ShardName(id))
			}
		}
		rep.Runes = &QuickRunesReport{
			PrimaryTree:   s.TreeName(p.PrimaryTree),
			SecondaryTree: s.TreeName(p.SecondaryTree),
			Keystone:      s.RuneName(p.KeystoneID),
			Primary:       prim,
			Secondary:     sec,
			Shards:        shards,
			WinRate:       p.WinRate,
			Games:         p.Games,
		}
	}

	if len(b.Spells) > 0 {
		sp := b.Spells[0]
		rep.Spells = &QuickSpellsReport{
			Names:   s.SpellPairName(sp.IDs),
			WinRate: sp.WinRate(),
			Games:   sp.Games,
		}
	}

	if len(b.SkillOrder.Priority) > 0 || b.SkillOrder.Sequence != "" {
		prio := make([]string, 0, len(b.SkillOrder.Priority))
		for _, r := range b.SkillOrder.Priority {
			prio = append(prio, string(r))
		}
		rep.Skills = &QuickSkillsReport{
			Priority: prio,
			Sequence: b.SkillOrder.Sequence,
		}
	}

	if len(b.Matchups) > 0 {
		best, worst := splitMatchupReports(s, b.Matchups, 3)
		rep.BestMatchups = best
		rep.WorstMatchups = worst
	}
	if len(b.Synergies) > 0 {
		best, _ := splitMatchupReports(s, b.Synergies, 3)
		rep.Synergies = best
	}
	return rep
}

func buildQuickItems(s *Session, items []model.RankedItem, limit int) []QuickItemReport {
	if len(items) == 0 {
		return nil
	}
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]QuickItemReport, 0, len(items))
	for _, it := range items {
		r := QuickItemReport{
			ID:       it.ID,
			Name:     s.ItemName(it.ID),
			WinRate:  it.WinRate,
			PickRate: it.PickRate,
			Games:    it.Games,
		}
		if it.AvgBuyS > 0 {
			r.AvgBuyMin = it.AvgBuyS / 60
		}
		if meta, ok := s.ItemMeta[it.ID]; ok {
			r.Cost = meta.Cost
			r.Tier = meta.Tier
			r.Category = meta.Category
		}
		out = append(out, r)
	}
	return out
}

func splitMatchupReports(s *Session, refs []model.HeroRef, limit int) (best, worst []QuickMatchupReport) {
	sorted := append([]model.HeroRef(nil), refs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		wi, wj := clean.WilsonLower(sorted[i].Wins, sorted[i].Games), clean.WilsonLower(sorted[j].Wins, sorted[j].Games)
		if wi != wj {
			return wi > wj
		}
		return sorted[i].WinRate() > sorted[j].WinRate()
	})
	toReport := func(r model.HeroRef) QuickMatchupReport {
		name := fmt.Sprintf("#%d", r.HeroID)
		if s.Names.HeroNameByID != nil {
			if n := s.Names.HeroNameByID[r.HeroID]; n != "" {
				name = n
			}
		}
		return QuickMatchupReport{
			HeroID:  r.HeroID,
			Name:    name,
			WinRate: r.WinRate(),
			Games:   r.Games,
		}
	}
	for i := 0; i < len(sorted) && i < limit; i++ {
		best = append(best, toReport(sorted[i]))
	}
	for i := len(sorted) - 1; i >= 0 && len(worst) < limit; i-- {
		worst = append(worst, toReport(sorted[i]))
	}
	return best, worst
}

// BuildQuickListReport builds the Wilson-sorted roster summary for JSON output.
func BuildQuickListReport(s *Session) QuickListReport {
	src := "fixtures"
	if len(s.Builds) > 0 && s.Builds[0].Source != "" {
		src = s.Builds[0].Source
	}
	ordered := sortChampions(s.Champions, 0)
	entries := make([]QuickListEntry, 0, len(ordered))
	for _, c := range ordered {
		roles := make([]string, 0, len(c.Roles))
		for _, r := range c.Roles {
			roles = append(roles, r.String())
		}
		entry := QuickListEntry{
			Key:   c.Key,
			Name:  c.Name,
			Roles: roles,
		}
		if b := c.Build(c.MainRoleIdx()); b != nil {
			entry.MainRole = b.Role.String()
			entry.WinRate = b.WinRate
			entry.WilsonLower = clean.WilsonLower(b.Total.Wins, b.Total.Games)
			entry.Games = b.Total.Games
			if len(b.CoreItems) > 0 {
				entry.TopItem = s.ItemName(b.CoreItems[0].ID)
			}
		}
		entries = append(entries, entry)
	}
	rep := QuickListReport{
		Game:         string(s.Game),
		CatalogPatch: s.Version,
		Source:       src,
		DataState:    s.DataKind,
		Count:        len(entries),
		Entries:      entries,
	}
	if s.Game == model.GameLoL {
		if s.Queue != "" {
			rep.Queue = string(s.Queue)
		}
		if s.Tier != "" {
			rep.Tier = string(s.Tier)
		}
	}
	return rep
}

// ─── plain / colored CLI formatter ─────────────────────────────────

// FormatQuickBuild formats a single champion/hero build for quick stdout output.
// When color is false, zero ANSI escape sequences are emitted.
func FormatQuickBuild(s *Session, champ *ChampEntry, b *model.CleanBuild, color bool) string {
	return FormatQuickBuildWithDiff(s, champ, b, nil, color)
}

// FormatQuickBuildWithDiff formats a build for stdout, including a counter-build
// adjustment summary when b is a matchup build and base is non-nil.
func FormatQuickBuildWithDiff(s *Session, champ *ChampEntry, b, base *model.CleanBuild, color bool) string {
	rep := BuildQuickReportWithDiff(s, champ, b, base)
	paint := func(st lipgloss.Style, text string) string {
		if !color {
			return text
		}
		return st.Render(text)
	}
	paintWR := func(wr float64, games int, text string) string {
		if !color {
			return text
		}
		return wrStyle(wr, games).Render(text)
	}
	paintSkill := func(r rune) string {
		if !color {
			return string(r)
		}
		return skillStyle(r).Render(string(r))
	}

	var out strings.Builder

	// Header
	titleLine := formatBuildTitle(s.Game, champ.Name, b) + " — " + s.Game.DisplayName()
	out.WriteString(paint(stTitle, titleLine) + "\n")

	var meta []string
	if rep.Tier != "" && model.Tier(rep.Tier).Effective() != model.TierEmeraldPlus {
		meta = append(meta, model.Tier(rep.Tier).ShortLabel())
	}
	if rep.Patch != "" {
		meta = append(meta, i18n.Pick("Parche ", "Patch ")+rep.Patch)
	} else if rep.CatalogPatch != "" {
		meta = append(meta, i18n.Pick("Catálogo ", "Catalog ")+rep.CatalogPatch)
	}
	if rep.Source != "" {
		meta = append(meta, rep.Source)
	}
	meta = append(meta,
		"WR "+paintWR(rep.WinRate, rep.Games, pct(rep.WinRate)),
		fmt.Sprintf("%s %s", nThousand(rep.Games), i18n.Pick("partidas", "games")),
		fmt.Sprintf("Wilson 95%%: %s–%s", pct(rep.WilsonLower), pct(rep.WilsonUpper)),
	)
	out.WriteString(paint(stDim, strings.Join(meta, " · ")) + "\n")

	if b.Matchup != nil {
		enemy := matchupEnemyLabel(b.Matchup)
		parts := []string{fmt.Sprintf("VS %s", enemy)}
		if b.Matchup.EnemyWinRate > 0 {
			parts = append(parts, "WR "+pct(b.Matchup.EnemyWinRate))
		}
		if b.Matchup.UsualWinRate > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", i18n.Pick("base", "usual"), pct(b.Matchup.UsualWinRate)))
		}
		if b.Matchup.Delta1 != 0 {
			parts = append(parts, fmt.Sprintf("Δ %+.1f%%", b.Matchup.Delta1))
		}
		out.WriteString(paint(stDim, strings.Join(parts, " · ")) + "\n")
	}

	if rep.CounterDiff != nil {
		out.WriteString(paint(stKeyName, rep.CounterDiff.SummaryLine(matchupEnemyLabel(b.Matchup))) + "\n")
	}

	if len(champ.Roles) > 1 && b.Matchup == nil {
		var roleParts []string
		for _, r := range champ.Roles {
			rb := champ.ByRole[r]
			if rb == nil {
				continue
			}
			roleParts = append(roleParts, fmt.Sprintf("%s %s", roleShort(r), pct(rb.WinRate)))
		}
		out.WriteString(paint(stDim, i18n.Pick("Roles: ", "Roles: ")+strings.Join(roleParts, " · ")) + "\n")
	}

	if fresh := strings.TrimSpace(freshnessNote(s)); fresh != "" {
		out.WriteString(paint(stDim, fresh) + "\n")
	}

	// Composed LoL route
	if rep.Route != nil && len(rep.Route.Steps) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("RUTA DE COMPRA", "PURCHASE ROUTE")) + "\n")
		for _, st := range rep.Route.Steps {
			detail := ""
			if st.Quest {
				detail = i18n.Pick(" (misión)", " (quest)")
			} else if st.BuyMinute > 0 {
				detail = fmt.Sprintf(" (~%d min)", st.BuyMinute)
			}
			out.WriteString(fmt.Sprintf("  %d. %s%s\n", st.Order, st.Name, paint(stDim, detail)))
		}
		out.WriteString("  " + paint(stDim, rep.Route.Note) + "\n")
		if !rep.Route.Complete && rep.Route.IncompleteReason != "" {
			out.WriteString("  " + paint(stDim, rep.Route.IncompleteReason) + "\n")
		}
	}

	// Core items
	if len(rep.CoreItems) > 0 {
		out.WriteString("\n" + paint(stSection, i18n.Pick("ÍTEMS PRINCIPALES", "CORE ITEMS")) + "\n")
		for _, it := range rep.CoreItems {
			extra := ""
			if it.AvgBuyMin > 0 {
				extra += fmt.Sprintf(" · ~%.0f min", it.AvgBuyMin)
			}
			if it.Cost > 0 && s.Game == model.GameDeadlock {
				extra += fmt.Sprintf(" · %d %s", it.Cost, i18n.Pick("almas", "souls"))
			}
			line := fmt.Sprintf("  - %s  WR %s · pick %s%s",
				paint(stKeyName, it.Name),
				paintWR(it.WinRate, it.Games, pct(it.WinRate)),
				paint(stDim, pct(it.PickRate)),
				paint(stDim, extra),
			)
			out.WriteString(line + "\n")
		}
	}

	// Boots
	if len(rep.Boots) > 0 {
		bt := rep.Boots[0]
		out.WriteString("\n" + paint(stSection, i18n.Pick("BOTAS", "BOOTS")) + "\n")
		out.WriteString(fmt.Sprintf("  - %s  WR %s · pick %s\n",
			paint(stKeyName, bt.Name),
			paintWR(bt.WinRate, bt.Games, pct(bt.WinRate)),
			paint(stDim, pct(bt.PickRate)),
		))
	}

	// Runes
	if rep.Runes != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("RUNAS", "RUNES")) + "\n")
		out.WriteString(fmt.Sprintf("  %s · %s / %s  WR %s\n",
			paint(stKeyName, rep.Runes.Keystone),
			rep.Runes.PrimaryTree,
			rep.Runes.SecondaryTree,
			paintWR(rep.Runes.WinRate, rep.Runes.Games, pct(rep.Runes.WinRate)),
		))
		if len(rep.Runes.Primary) > 0 {
			out.WriteString("  " + paint(stDim, i18n.Pick("Primario: ", "Primary: ")+strings.Join(rep.Runes.Primary, " · ")) + "\n")
		}
		if len(rep.Runes.Secondary) > 0 {
			out.WriteString("  " + paint(stDim, i18n.Pick("Secundario: ", "Secondary: ")+strings.Join(rep.Runes.Secondary, " · ")) + "\n")
		}
		if len(rep.Runes.Shards) > 0 {
			out.WriteString("  " + paint(stDim, i18n.Pick("Fragmentos: ", "Shards: ")+strings.Join(rep.Runes.Shards, " · ")) + "\n")
		}
	}

	// Spells
	if rep.Spells != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("HECHIZOS", "SPELLS")) + "\n")
		out.WriteString(fmt.Sprintf("  %s  WR %s\n",
			paint(stKeyName, rep.Spells.Names),
			paintWR(rep.Spells.WinRate, rep.Spells.Games, pct(rep.Spells.WinRate)),
		))
	}

	// Skills
	if rep.Skills != nil {
		out.WriteString("\n" + paint(stSection, i18n.Pick("HABILIDADES", "SKILLS")) + "\n")
		if len(b.SkillOrder.Priority) > 0 {
			parts := make([]string, 0, len(b.SkillOrder.Priority))
			for _, r := range b.SkillOrder.Priority {
				parts = append(parts, paintSkill(r))
			}
			out.WriteString("  max " + strings.Join(parts, " > ") + "\n")
		}
		if rep.Skills.Sequence != "" {
			out.WriteString("  " + paint(stDim, rep.Skills.Sequence) + "\n")
		}
	}

	// Matchups (Deadlock)
	if len(rep.WorstMatchups) > 0 || len(rep.BestMatchups) > 0 {
		out.WriteString("\n" + paint(stSection, "MATCHUPS") + "\n")
		if len(rep.WorstMatchups) > 0 {
			var parts []string
			for _, m := range rep.WorstMatchups {
				parts = append(parts, fmt.Sprintf("%s %s", m.Name, pct(m.WinRate)))
			}
			out.WriteString("  " + paint(stDim, i18n.Pick("Difíciles: ", "Hard: ")+strings.Join(parts, " · ")) + "\n")
		}
		if len(rep.BestMatchups) > 0 {
			var parts []string
			for _, m := range rep.BestMatchups {
				parts = append(parts, fmt.Sprintf("%s %s", m.Name, pct(m.WinRate)))
			}
			out.WriteString("  " + paint(stDim, i18n.Pick("Favorables: ", "Easy: ")+strings.Join(parts, " · ")) + "\n")
		}
	}

	return out.String()
}
