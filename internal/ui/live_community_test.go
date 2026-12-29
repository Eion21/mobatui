package ui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/config"
	"github.com/Eion21/mobatui/internal/deadlock"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolitems"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/procmon"
)

func TestLoLLiveHUDProgressGoldComponentsAndCounterJump(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	ahri := findChampion(t, s, "Ahri")
	base := ahri.Build(ahri.MainRoleIdx())
	// Ensure deterministic ItemCatalog with Lost Chapter (3802, 1200g) -> Malignance (3118, 2700g).
	s.ItemCatalog = map[int]lolitems.Item{
		3118: {ID: 3118, Name: "Malignance", Gold: lolitems.Gold{Total: 2700}, From: []int{3802, 3108}},
		3802: {ID: 3802, Name: "Lost Chapter", Gold: lolitems.Gold{Total: 1200}},
		3108: {ID: 3108, Name: "Fiendish Codex", Gold: lolitems.Gold{Total: 850}},
		3020: {ID: 3020, Name: "Sorcerer's Shoes", Gold: lolitems.Gold{Total: 1100}},
	}
	base.Boots = []model.RankedItem{{ItemStats: model.ItemStats{ID: 3020}}}
	base.CoreItems = []model.RankedItem{{ItemStats: model.ItemStats{ID: 3118}}}
	base.ItemSlots = [][]model.ItemStats{{{ID: 3118, Stats: model.Stats{Games: 500, Wins: 270}}}}
	base.Matchups = []model.HeroRef{{HeroID: 157, Games: 400, Wins: 196}}

	var matchupReq MatchupRequest
	loader := testLoader(t)
	loader.LoLMatchupLoader = func(req MatchupRequest) (*model.ChampionBuilds, error) {
		matchupReq = req
		return &model.ChampionBuilds{
			Game:        model.GameLoL,
			ChampionID:  base.ChampionID,
			ChampionKey: "Ahri",
			Role:        model.RoleMiddle,
			Queue:       model.QueueRanked,
			Tier:        model.TierEmeraldPlus,
			Total:       model.Stats{Games: 500, Wins: 260},
			Items:       []model.ItemStats{{ID: 3157, Stats: model.Stats{Games: 400, Wins: 210}}},
			Matchup:     &model.MatchupContext{EnemyID: 157, EnemyKey: "Yasuo", EnemyName: "Yasuo", Delta1: 1.5},
		}, nil
	}
	s.MatchupLoader = loader.LoLMatchupLoader

	app := NewApp(loader)
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	// Open Live HUD in waiting state.
	app, _ = app.openLiveHUD(screenList)
	waitPlain := stripANSIStr(app.View())
	if !strings.Contains(waitPlain, "Waiting for an active") {
		t.Errorf("expected waiting state text:\n%s", waitPlain)
	}
	assertNoSpanishLeaks(t, "liveHUD waiting EN", waitPlain)

	// Receive live match snapshot holding Lost Chapter + 1000g (needs 1500g more for Malignance).
	snap := &procmon.LiveSnapshot{
		GameMode:    "CLASSIC",
		GameTime:    540,
		MapNumber:   11,
		CurrentGold: 1000,
		Active: procmon.LivePlayer{
			ChampionKey:  "Ahri",
			ChampionName: "Ahri",
			Team:         "ORDER",
			Position:     "MIDDLE",
			Level:        8,
			Scores:       procmon.LiveScore{Kills: 2, Deaths: 1, Assists: 3, CreepScore: 78},
			Items:        []procmon.LiveItem{{ID: 3802, Name: "Lost Chapter", Count: 1}},
		},
		Enemies: []procmon.LivePlayer{
			{ChampionKey: "Yasuo", ChampionName: "Yasuo", Team: "CHAOS", Position: "MIDDLE", Level: 8, Scores: procmon.LiveScore{Kills: 1, Deaths: 2}},
		},
	}
	m, _ = app.Update(liveSnapLoadedMsg{snap: snap})
	app = m.(App)

	prog := ComputeLiveRouteProgress(s, ahri, base, snap)
	if prog.NextStep == nil {
		t.Fatal("expected NextStep in route progress")
	}
	var malStep *LiveRouteStep
	for i := range prog.Steps {
		if prog.Steps[i].ItemID == 3118 {
			malStep = &prog.Steps[i]
			break
		}
	}
	if malStep == nil || malStep.RemainingCost != 1500 || len(malStep.OwnedComponents) != 1 || malStep.OwnedComponents[0] != "Lost Chapter" {
		t.Fatalf("expected Malignance remaining=1500 with Lost Chapter owned, got %+v", malStep)
	}

	activePlain := stripANSIStr(app.View())
	if !strings.Contains(activePlain, "LIVE · Ahri") || !strings.Contains(activePlain, "Yasuo") {
		t.Errorf("active live HUD missing key info:\n%s", activePlain)
	}
	assertNoSpanishLeaks(t, "liveHUD active EN", activePlain)

	// Detail view compact strip appears only for Ahri.
	app.openDetailEntry(ahri, ahri.MainRoleIdx(), 0, false)
	strip := stripANSIStr(liveCompactStrip(s, ahri, base, snap, 120))
	if !strings.Contains(strip, "LIVE 9:00") || !strings.Contains(strip, "1,000g") {
		t.Errorf("unexpected live compact strip: %q", strip)
	}
	lux := &ChampEntry{Key: "Lux", Name: "Lux"}
	if other := liveCompactStrip(s, lux, base, snap, 120); other != "" {
		t.Errorf("liveCompactStrip should be empty for non-active champion, got %q", other)
	}

	// Jump to counter build from Live HUD via 'b'.
	app.screen = screenLiveHUD
	var cmd tea.Cmd
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	app = m.(App)
	if cmd == nil || app.screen != screenDetail || app.detail.matchupLoading == "" {
		t.Fatalf("expected 'b' on Live HUD to start Yasuo matchup load, screen=%v loading=%q", app.screen, app.detail.matchupLoading)
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if matchupReq.EnemyKey != "Yasuo" || app.detail.matchupBuild == nil {
		t.Fatalf("expected Yasuo counter build loaded, req=%+v", matchupReq)
	}

	// Game Ended clears liveSnap.
	m, _ = app.Update(monEventMsg{procmon.Event{Type: procmon.Ended, Game: procmon.LOL}})
	app = m.(App)
	if app.liveSnap != nil || app.detail.liveSnap != nil {
		t.Fatal("expected procmon.Ended to clear liveSnap")
	}
}

func TestDeadlockCommunityBuildsTabLazyLoadAndBusyError(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	var calls atomic.Int32
	var returnBusy atomic.Bool
	loader := testLoader(t)
	loader.DeadlockBuildsLoader = func(ctx context.Context, heroID int, search string, limit int) ([]deadlock.CommunityBuild, error) {
		calls.Add(1)
		if returnBusy.Load() {
			return nil, deadlock.ErrAPIBusy
		}
		return []deadlock.CommunityBuild{
			{BuildID: 1, HeroID: heroID, Name: "Bruiser Build", AuthorName: "Pro1", Favorites: 5000, Version: 12,
				Categories: []deadlock.CommunityBuildCategory{{Name: "Core", Mods: []deadlock.CommunityMod{{ItemID: 10, Name: "Close Quarters", Cost: 800}}}}},
			{BuildID: 2, HeroID: heroID, Name: "Spirit Build", AuthorName: "Pro2", Favorites: 2000, Version: 3},
		}, nil
	}

	s := loadOffline(t, model.GameDeadlock)
	s.CommunityBuilds = map[int][]deadlock.CommunityBuild{}
	s.CommunityBuildsLoader = loader.DeadlockBuildsLoader
	abrams := findChampion(t, s, "Abrams")

	app := NewApp(loader)
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameDeadlock, session: s})
	app = m.(App)
	app.openDetailEntry(abrams, 0, 0, false)

	// Press 'b' in Deadlock detail jumps to tab 4 (Community) and triggers lazy load.
	var cmd tea.Cmd
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	app = m.(App)
	if !app.detail.isCommunityTab() || cmd == nil {
		t.Fatalf("expected tab 4 Community + load cmd, tab=%d cmd=%v", app.detail.tab, cmd)
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if calls.Load() != 1 || len(app.detail.commBuilds) != 2 {
		t.Fatalf("expected 1 fetch and 2 builds, calls=%d len=%d", calls.Load(), len(app.detail.commBuilds))
	}

	// Switch builds with 'j'.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	app = m.(App)
	if app.detail.commIdx != 1 {
		t.Fatalf("expected commIdx=1 after 'j', got %d", app.detail.commIdx)
	}
	view := stripANSIStr(app.View())
	if !strings.Contains(view, "Spirit Build") || !strings.Contains(view, "Bruiser Build") {
		t.Errorf("community view missing builds:\n%s", view)
	}
	assertNoSpanishLeaks(t, "communityBuilds EN", view)

	// Leaving & re-entering tab 4 uses cache (no extra fetch).
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	app = m.(App)
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'5'}})
	app = m.(App)
	if calls.Load() != 1 || cmd != nil {
		t.Errorf("expected cached community builds without reload, calls=%d cmd=%v", calls.Load(), cmd)
	}

	// Force reload with 'r' handles ErrAPIBusy gracefully.
	returnBusy.Store(true)
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected force reload cmd on 'r'")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if !strings.Contains(app.detail.commErr, "503/504") {
		t.Errorf("expected friendly 503/504 message, got %q", app.detail.commErr)
	}
}

func TestDeadlockLeaderboardAndPlayerProfileFlows(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	var lastRegion deadlock.LeaderboardRegion
	loader := testLoader(t)
	loader.DeadlockLeaderboardLoader = func(ctx context.Context, region deadlock.LeaderboardRegion, heroID int) ([]deadlock.LeaderboardEntry, error) {
		lastRegion = region
		return []deadlock.LeaderboardEntry{
			{Rank: 1, AccountName: "ClockingIn160", AccountID: 399289886, TopHeroNames: []string{"Abrams"}},
		}, nil
	}
	loader.DeadlockPlayerProfileLoader = func(ctx context.Context, accountID int64) (*deadlock.PlayerProfile, error) {
		return &deadlock.PlayerProfile{
			AccountID:       accountID,
			PersonaName:     "ClockingIn160",
			RankName:        "Eternus VI",
			MatchesLast30d:  42,
			WinStreak:       5,
			HeroStats:       []deadlock.PlayerHeroStat{{HeroID: 6, HeroName: "Abrams", Matches: 20, Wins: 13, WinRate: 0.65, KDA: 4.5}},
			RecentMatches:   []deadlock.PlayerMatch{{MatchID: 1, HeroName: "Abrams", Kills: 10, Deaths: 2, Assists: 8, NetWorth: 30000, DurationS: 1500, Won: true}},
			TopMates:        []deadlock.PlayerRelation{{AccountID: 777, PersonaName: "MateOne", Matches: 5, WinRate: 0.8}},
			PartialWarnings: []string{"Opponents busy (503/504)"},
		}, nil
	}

	s := loadOffline(t, model.GameDeadlock)
	app := NewApp(loader)
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameDeadlock, session: s})
	app = m.(App)

	// Click list-dl-lb pill to open leaderboard.
	_ = app.View()
	if !waitZone("list-dl-lb") {
		t.Fatal("expected list-dl-lb bubblezone")
	}
	z := zoneMgr.Get("list-dl-lb")
	var cmd tea.Cmd
	m, cmd = app.Update(tea.MouseMsg{X: z.StartX, Y: z.StartY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	app = m.(App)
	if app.screen != screenLeaderboard || cmd == nil {
		t.Fatalf("expected screenLeaderboard + load cmd, screen=%v", app.screen)
	}
	m, _ = app.Update(cmd())
	app = m.(App)

	// Switch region with '2' (Europe).
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	app = m.(App)
	if cmd == nil || app.leaderboard.region != deadlock.RegionEurope {
		t.Fatalf("expected Europe region after '2', got %q", app.leaderboard.region)
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if lastRegion != deadlock.RegionEurope || config.Load().DeadlockRegion != "Europe" {
		t.Errorf("expected persisted Europe region, last=%q cfg=%q", lastRegion, config.Load().DeadlockRegion)
	}

	// Press enter to open Player Profile.
	m, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenPlayerProfile || cmd == nil {
		t.Fatalf("expected screenPlayerProfile, got %v", app.screen)
	}
	m, _ = app.Update(cmd())
	app = m.(App)

	profView := stripANSIStr(app.View())
	for _, want := range []string{"ClockingIn160", "Eternus VI", "Abrams", "503/504"} {
		if !strings.Contains(profView, want) {
			t.Errorf("profile view missing %q:\n%s", want, profView)
		}
	}
	assertNoSpanishLeaks(t, "playerProfile EN", profView)

	// Save SteamID with 's'.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = m.(App)
	if config.Load().DeadlockAccountID != 399289886 {
		t.Errorf("expected saved DeadlockAccountID=399289886, got %d", config.Load().DeadlockAccountID)
	}

	// Free typing j/k/v/? inside player search input.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	app = m.(App)
	for _, r := range []rune{'j', 'k', 'v', '?'} {
		m, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		app = m.(App)
	}
	if app.showHelp || app.playerProfile.query != "jkv?" {
		t.Fatalf("player search must accept j/k/v/? freely: showHelp=%v query=%q", app.showHelp, app.playerProfile.query)
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)

	// Enter on Top Hero jumps to Deadlock build detail.
	app.playerProfile.tab = 0
	app.playerProfile.heroCursor = 0
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenDetail || app.detail.champ == nil || app.detail.champ.Key != "Abrams" {
		t.Fatalf("expected jump to Abrams detail, screen=%v champ=%v", app.screen, app.detail.champ)
	}
}

func TestNewScreensShortHelpWidthsAndENNoLeaks(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	screens := []screen{screenLiveHUD, screenLeaderboard, screenPlayerProfile}
	for _, scr := range screens {
		for _, sz := range [][2]int{{80, 24}, {100, 32}, {120, 40}} {
			app := NewApp(testLoader(t))
			app.width, app.height = sz[0], sz[1]
			app.screen = scr
			if scr == screenLiveHUD {
				app.liveSnap = &procmon.LiveSnapshot{
					GameMode:    "CLASSIC",
					GameTime:    600,
					CurrentGold: 1500,
					Active:      procmon.LivePlayer{ChampionKey: "Ahri", ChampionName: "Ahri", Level: 9, Position: "MIDDLE"},
					Enemies:     []procmon.LivePlayer{{ChampionKey: "Yasuo", ChampionName: "Yasuo", Position: "MIDDLE", Level: 9}},
				}
			}
			if scr == screenLeaderboard {
				app.leaderboard = leaderboardView{
					region:  deadlock.RegionNAmerica,
					entries: []deadlock.LeaderboardEntry{{Rank: 1, AccountName: "TopPlayer", AccountID: 123, TopHeroNames: []string{"Abrams"}}},
				}
			}
			if scr == screenPlayerProfile {
				app.playerProfile = playerProfileView{
					profile: &deadlock.PlayerProfile{AccountID: 123, PersonaName: "TopPlayer", RankName: "Eternus VI", HeroStats: []deadlock.PlayerHeroStat{{HeroName: "Abrams", Matches: 10, WinRate: 0.6, KDA: 3.5}}},
				}
			}
			if n := len(app.shortHelp()); n > 5 {
				t.Errorf("screen %v shortHelp has %d bindings (max 5)", scr, n)
			}
			plain := stripANSIStr(app.View())
			assertNoSpanishLeaks(t, "new screen EN", plain)
			for i, line := range strings.Split(plain, "\n") {
				if w := lipgloss.Width(line); w > sz[0] {
					t.Errorf("screen %v %dx%d: line %d width %d > %d: %q", scr, sz[0], sz[1], i, w, sz[0], line)
				}
			}
		}
	}
}
