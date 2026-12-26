package ui

import (
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/config"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

func TestARAMAndTierSwitchingPaletteClickAndCache(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	var loadCalls atomic.Int32
	baseSession := loadOffline(t, model.GameLoL)
	loader := testLoader(t)
	loader.LoLBuildLoader = func(opts LoLQueryOptions) ([]*model.ChampionBuilds, error) {
		loadCalls.Add(1)
		role := model.RoleMiddle
		if opts.Queue.Effective() == model.QueueARAM {
			role = model.RoleAll
		}
		return []*model.ChampionBuilds{
			{
				Game:        model.GameLoL,
				ChampionID:  103,
				ChampionKey: "Ahri",
				Role:        role,
				Queue:       opts.Queue.Effective(),
				Tier:        opts.Tier.Effective(),
				Patch:       "16.24",
				Source:      "lolalytics.com",
				Total:       model.Stats{Games: 5000, Wins: 2650},
				Items:       []model.ItemStats{{ID: 6653, Stats: model.Stats{Games: 3000, Wins: 1600}}},
				Boots:       []model.ItemStats{{ID: 3020, Stats: model.Stats{Games: 3000, Wins: 1600}}},
				Spells:      []model.SummonerStats{{IDs: [2]int{4, 32}, Stats: model.Stats{Games: 2000, Wins: 1050}}},
			},
		}, nil
	}

	app := NewApp(loader)
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: baseSession})
	app = m.(App)

	// Switch to ARAM via ctrl+k palette.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	app = typePaletteText(t, app, "switch to aram")
	var cmd tea.Cmd
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenLoading || cmd == nil {
		t.Fatalf("expected async load into ARAM, screen=%v cmd=%v", app.screen, cmd)
	}
	// Run load command synchronously (first message from batch).
	msg := loadSessionCmd(model.GameLoL, LoLQueryOptions{Queue: model.QueueARAM, Tier: model.TierEmeraldPlus}, loader, nil)()
	m, _ = app.Update(msg)
	app = m.(App)

	if app.session.Queue != model.QueueARAM {
		t.Fatalf("expected ARAM session, got %q", app.session.Queue)
	}
	if got := stripANSIStr(app.header()); !strings.Contains(got, "LoL ARAM") {
		t.Errorf("header missing 'LoL ARAM': %q", got)
	}
	meta := stripANSIStr(app.listMeta())
	if strings.Contains(meta, "MID") || !strings.Contains(meta, "ARAM") {
		t.Errorf("ARAM listMeta should hide lane pills and show ARAM: %q", meta)
	}
	if got := config.Load().LoLQueue; got != "aram" {
		t.Errorf("expected persisted lol_queue=aram, got %q", got)
	}

	// Lane filter key '3' must be ignored in ARAM.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	app = m.(App)
	if app.list.RoleFilter() != "" {
		t.Errorf("role filter must stay empty in ARAM, got %q", app.list.RoleFilter())
	}

	// Click list-queue pill to return to Ranked (instant from cache!).
	_ = app.View()
	if z := zoneMgr.Get("list-queue"); !z.IsZero() {
		callsBefore := loadCalls.Load()
		m, _ = app.Update(tea.MouseMsg{X: z.StartX, Y: z.StartY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = m.(App)
		if app.session.Queue != model.QueueRanked {
			t.Fatalf("expected instant switch back to Ranked, got %q", app.session.Queue)
		}
		if loadCalls.Load() != callsBefore {
			t.Errorf("cached Ranked session should not reload")
		}
	} else {
		t.Fatal("expected list-queue bubblezone to be registered")
	}

	// Switch to Diamond+ via ctrl+k palette.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	app = typePaletteText(t, app, "diamond+")
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected load command for Diamond+")
	}
	msg = loadSessionCmd(model.GameLoL, LoLQueryOptions{Queue: model.QueueRanked, Tier: model.TierDiamondPlus}, loader, nil)()
	m, _ = app.Update(msg)
	app = m.(App)
	if app.session.Tier != model.TierDiamondPlus {
		t.Fatalf("expected Diamond+ session, got %q", app.session.Tier)
	}
	if !strings.Contains(stripANSIStr(app.header()), "Dia+") {
		t.Errorf("expected Dia+ badge in header: %q", stripANSIStr(app.header()))
	}
	if got := config.Load().LoLTier; got != "diamond_plus" {
		t.Errorf("expected persisted lol_tier=diamond_plus, got %q", got)
	}

	// Click list-tier pill to cycle Diamond+ -> Master+.
	_ = app.View()
	if z := zoneMgr.Get("list-tier"); !z.IsZero() {
		m, cmd = app.Update(tea.MouseMsg{X: z.StartX, Y: z.StartY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		app = m.(App)
		if app.lolTier != model.TierMasterPlus || cmd == nil {
			t.Fatalf("expected tier cycle to Master+, got tier=%q cmd=%v", app.lolTier, cmd)
		}
	} else {
		t.Fatal("expected list-tier bubblezone to be registered")
	}
}

func TestMatchupFlowDiffPickerAndEsc(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	ahri := findChampion(t, s, "Ahri")
	baseBuild := ahri.Build(ahri.MainRoleIdx())
	if len(baseBuild.Spells) == 0 {
		baseBuild.Spells = []model.SummonerStats{{IDs: [2]int{4, 14}, Stats: model.Stats{Games: 900, Wins: 460}}}
	}
	if len(baseBuild.ItemSlots) == 0 || len(baseBuild.ItemSlots[0]) == 0 {
		baseBuild.ItemSlots = [][]model.ItemStats{{{ID: 6655, Stats: model.Stats{Games: 800, Wins: 420}}}}
	}

	// Build a deterministic matchup counter build with item/boot/rune/spell swaps.
	var loadedReq MatchupRequest
	counterRaw := &model.ChampionBuilds{
		Game:        model.GameLoL,
		ChampionID:  baseBuild.ChampionID,
		ChampionKey: "Ahri",
		Role:        baseBuild.Role,
		Queue:       model.QueueRanked,
		Tier:        model.TierEmeraldPlus,
		Patch:       "16.24",
		Source:      "lolalytics.com",
		Total:       model.Stats{Games: 1200, Wins: 640},
		Items:       []model.ItemStats{{ID: 3157, Stats: model.Stats{Games: 900, Wins: 500}}},
		Boots:       []model.ItemStats{{ID: 3047, Stats: model.Stats{Games: 800, Wins: 440}}},
		ItemSlots:   [][]model.ItemStats{{{ID: 3157, Stats: model.Stats{Games: 600, Wins: 340}}}},
		RunePages:   []model.RunePageStats{{PrimaryTree: 8200, SecondaryTree: 8100, KeystoneID: 8214, Stats: model.Stats{Games: 900, Wins: 490}}},
		Spells:      []model.SummonerStats{{IDs: [2]int{4, 3}, Stats: model.Stats{Games: 700, Wins: 380}}},
		Matchup: &model.MatchupContext{
			EnemyID:      157,
			EnemyKey:     "Yasuo",
			EnemyName:    "Yasuo",
			EnemyRole:    model.RoleMiddle,
			UsualWinRate: 0.51,
			EnemyWinRate: 0.50,
			Delta1:       2.3,
		},
	}

	loader := testLoader(t)
	loader.LoLMatchupLoader = func(req MatchupRequest) (*model.ChampionBuilds, error) {
		loadedReq = req
		return counterRaw, nil
	}
	s.MatchupLoader = loader.LoLMatchupLoader

	app := NewApp(loader)
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)
	app.openDetailEntry(ahri, ahri.MainRoleIdx(), 0, false)
	app.screen = screenDetail

	// 'b' on Items tab opens enemyPicker; typing j, k, v must stay inside query.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	app = m.(App)
	if !app.detail.enemyPicker.open {
		t.Fatal("expected enemyPicker to open on 'b'")
	}
	for _, r := range []rune{'j', 'k', 'v', '?'} {
		m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		app = m.(App)
	}
	if app.showHelp || app.detail.enemyPicker.query != "jkv" {
		t.Fatalf("picker must accept j/k/v and ignore '?': showHelp=%v query=%q", app.showHelp, app.detail.enemyPicker.query)
	}
	assertNoSpanishLeaks(t, "enemyPicker.View", app.detail.enemyPicker.View(120, 40, "Ahri"))

	// Clear picker with esc, reopen and pick Yasuo.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.detail.enemyPicker.open {
		t.Fatal("expected esc to close enemyPicker")
	}

	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	app = m.(App)
	app = typePaletteText(t, app, "yasuo")
	var cmd tea.Cmd
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if cmd == nil || app.detail.matchupLoading == "" {
		t.Fatalf("expected matchup load command for Yasuo, loading=%q", app.detail.matchupLoading)
	}
	m, _ = app.Update(cmd())
	app = m.(App)

	if loadedReq.EnemyKey != "Yasuo" || app.detail.matchupBuild == nil {
		t.Fatalf("expected loaded Yasuo matchup build, req=%+v", loadedReq)
	}
	if app.detail.CurrentBuild() != app.detail.matchupBuild {
		t.Fatal("CurrentBuild must return active matchupBuild")
	}
	hdr := stripANSIStr(app.header())
	if !strings.Contains(hdr, "vs Yasuo") {
		t.Errorf("header missing 'vs Yasuo': %q", hdr)
	}
	banner := stripANSIStr(app.detail.matchupBanner())
	if !strings.Contains(banner, "VS Yasuo") || !strings.Contains(banner, "Counter vs Yasuo") {
		t.Errorf("unexpected matchup banner:\n%s", banner)
	}
	assertNoSpanishLeaks(t, "matchupBanner", banner)

	// MatchupDiff detects swaps.
	diff := ComputeMatchupDiff(s, baseBuild, app.detail.matchupBuild)
	if diff.Empty() || diff.BootsSwap == "" || diff.KeystoneSwap == "" || diff.SpellSwap == "" {
		t.Errorf("expected non-empty boots/keystone/spell diff, got %+v", diff)
	}

	// 'esc' clears active matchup build before returning to list.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.detail.matchupBuild != nil || app.screen != screenDetail {
		t.Fatalf("expected esc to restore standard build in detail, matchup=%v screen=%v", app.detail.matchupBuild, app.screen)
	}

	// Re-apply matchup build and verify role switch clears it.
	app.detail.setMatchupBuild(app.session.MatchupBuilds[matchupCacheKey{
		ChampKey: "Ahri", Role: baseBuild.Role, EnemyKey: "Yasuo", Tier: model.TierEmeraldPlus,
	}])
	if len(ahri.Roles) > 1 {
		m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
		app = m.(App)
		if app.detail.matchupBuild != nil {
			t.Fatal("role switch must clear active matchupBuild")
		}
	}

	// Verify shortHelp stays <= 5 on Matchups tab (LoL Ranked).
	app.detail.roleIdx = ahri.MainRoleIdx()
	app.detail.tab = len(app.detail.tabs()) - 1
	if !app.detail.isMatchupsTab() {
		t.Fatal("expected last LoL tab to be Matchups")
	}
	if n := len(app.shortHelp()); n > 5 {
		t.Errorf("Matchups shortHelp has %d bindings (max 5)", n)
	}

	// Pressing 'b' directly on Matchups tab loads/applies the selected opponent's counter build.
	if b := app.detail.CurrentBuild(); b != nil {
		b.Matchups = []model.HeroRef{{HeroID: 157, Games: 500, Wins: 260}}
		app.detail.matchupIdx = 0
		if _, ok := app.detail.selectedMatchup(); !ok {
			t.Fatal("expected selected matchup entry")
		}
		m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
		app = m.(App)
		if app.detail.enemyPicker.open || (cmd == nil && app.detail.matchupBuild == nil) {
			t.Fatalf("expected 'b' on Matchups tab to load/apply Yasuo directly, picker=%v matchup=%v",
				app.detail.enemyPicker.open, app.detail.matchupBuild != nil)
		}
	}
}

func TestLoLModesViewportWidthsAndENNoLeaks(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	for _, queue := range []model.Queue{model.QueueRanked, model.QueueARAM} {
		for _, sz := range [][2]int{{80, 24}, {100, 32}, {120, 40}} {
			s := loadOffline(t, model.GameLoL)
			s.Queue = queue
			s.Tier = model.TierDiamondPlus
			app := NewApp(testLoader(t))
			app.width, app.height = sz[0], sz[1]
			m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, queue: queue, tier: model.TierDiamondPlus, session: s})
			app = m.(App)

			plain := stripANSIStr(app.View())
			assertNoSpanishLeaks(t, string(queue), plain)
			for i, line := range strings.Split(plain, "\n") {
				if w := lipgloss.Width(line); w > sz[0] {
					t.Errorf("%s %dx%d: line %d width %d exceeds %d: %q", queue, sz[0], sz[1], i, w, sz[0], line)
				}
			}
			app.palette.openWith(app.paletteActions())
			assertNoSpanishLeaks(t, "palette "+string(queue), app.palette.View(sz[0], sz[1]))
			app.palette.close()
		}
	}
}
