package ui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

func TestParseGameAndRoleArgs(t *testing.T) {
	for input, want := range map[string]model.Game{
		"lol":               model.GameLoL,
		"League":            model.GameLoL,
		"league-of-legends": model.GameLoL,
		"deadlock":          model.GameDeadlock,
		"DL":                model.GameDeadlock,
	} {
		got, ok := ParseGameArg(input)
		if !ok || got != want {
			t.Errorf("ParseGameArg(%q) = (%q, %v), want (%q, true)", input, got, ok, want)
		}
	}
	if _, ok := ParseGameArg("dota"); ok {
		t.Error("expected dota to be rejected")
	}

	for input, want := range map[string]model.Role{
		"top":     model.RoleTop,
		"jg":      model.RoleJungle,
		"jungla":  model.RoleJungle,
		"mid":     model.RoleMiddle,
		"medio":   model.RoleMiddle,
		"adc":     model.RoleBottom,
		"bot":     model.RoleBottom,
		"sup":     model.RoleSupport,
		"soporte": model.RoleSupport,
		"all":     model.RoleAll,
	} {
		got, ok := ParseRoleArg(input)
		if !ok || got != want {
			t.Errorf("ParseRoleArg(%q) = (%q, %v), want (%q, true)", input, got, ok, want)
		}
	}
}

func TestResolveQuickTarget(t *testing.T) {
	tests := []struct {
		args      []string
		wantGame  model.Game
		wantChamp string
		wantRole  model.Role
		wantErr   bool
	}{
		{[]string{"lol"}, model.GameLoL, "", "", false},
		{[]string{"lol", "ahri"}, model.GameLoL, "ahri", "", false},
		{[]string{"lol", "lee sin", "jg"}, model.GameLoL, "lee sin", model.RoleJungle, false},
		{[]string{"lol", "lee", "sin", "jungle"}, model.GameLoL, "lee sin", model.RoleJungle, false},
		{[]string{"deadlock", "grey", "talon"}, model.GameDeadlock, "grey talon", "", false},
		{[]string{"dota", "pudge"}, "", "", "", true},
		{nil, "", "", "", true},
	}
	for _, tc := range tests {
		g, c, r, err := ResolveQuickTarget(tc.args)
		if (err != nil) != tc.wantErr {
			t.Errorf("ResolveQuickTarget(%v) err=%v, wantErr=%v", tc.args, err, tc.wantErr)
			continue
		}
		if err == nil && (g != tc.wantGame || c != tc.wantChamp || r != tc.wantRole) {
			t.Errorf("ResolveQuickTarget(%v) = (%q, %q, %q), want (%q, %q, %q)",
				tc.args, g, c, r, tc.wantGame, tc.wantChamp, tc.wantRole)
		}
	}
}

func TestFindChampionAndResolveBuild(t *testing.T) {
	s := loadOffline(t, model.GameLoL)

	// Exact normalized match.
	c, _, err := ResolveQuickBuild(s, "leesin", "")
	if err != nil || c.Key != "LeeSin" {
		t.Fatalf("expected LeeSin, got c=%v err=%v", c, err)
	}

	// Explicit valid role.
	c, b, err := ResolveQuickBuild(s, "ahri", model.RoleSupport)
	if err != nil || c.Key != "Ahri" || b.Role != model.RoleSupport {
		t.Fatalf("expected Ahri SUPPORT, got c=%v b=%v err=%v", c, b, err)
	}

	// Invalid role lists available roles.
	if _, _, err := ResolveQuickBuild(s, "ahri", model.RoleTop); err == nil || !strings.Contains(err.Error(), "MIDDLE") {
		t.Errorf("expected error listing MIDDLE, got: %v", err)
	}

	// Not found.
	if _, _, err := ResolveQuickBuild(s, "nonexistent", ""); err == nil {
		t.Error("expected error for unknown champion")
	}

	// Unique prefix.
	found, matches := FindChampion(s, "ahr")
	if found == nil || found.Key != "Ahri" || len(matches) != 0 {
		t.Errorf("prefix 'ahr' = (%v, %v), want Ahri", found, matches)
	}

	// Ambiguous prefix ("j" matches Jhin and Jinx in fixture).
	found, matches = FindChampion(s, "j")
	if found != nil || len(matches) < 2 {
		t.Errorf("prefix 'j' = (%v, len=%d), expected ambiguous matches", found, len(matches))
	}
	if _, _, err := ResolveQuickBuild(s, "j", ""); err == nil || !strings.Contains(err.Error(), "Jhin") {
		t.Errorf("expected ambiguous error mentioning Jhin, got: %v", err)
	}
}

func TestFormatQuickBuildPlainAndColor(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	prevProfile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // 0 == termenv.TrueColor (non-TTY go test defaults to Ascii)
	t.Cleanup(func() { lipgloss.SetColorProfile(prevProfile) })

	for _, lang := range []i18n.Lang{i18n.ES, i18n.EN} {
		i18n.Set(lang)
		for _, tc := range []struct {
			game model.Game
			key  string
		}{
			{model.GameLoL, "Ahri"},
			{model.GameDeadlock, "Abrams"},
		} {
			s := loadOffline(t, tc.game)
			champ := findChampion(t, s, tc.key)
			b := champ.Build(champ.MainRoleIdx())

			plain := FormatQuickBuild(s, champ, b, false)
			if strings.Contains(plain, "\x1b[") {
				t.Errorf("color=false leaked ANSI escapes (%s/%s):\n%q", lang, tc.key, plain)
			}
			for _, want := range []string{champ.Name, "Wilson 95%", "WR "} {
				if !strings.Contains(plain, want) {
					t.Errorf("plain (%s/%s) missing %q:\n%s", lang, tc.key, want, plain)
				}
			}
			if lang == i18n.EN {
				assertNoSpanishLeaks(t, "FormatQuickBuild EN "+tc.key, plain)
				if !strings.Contains(plain, "CORE ITEMS") {
					t.Errorf("EN output missing CORE ITEMS:\n%s", plain)
				}
			} else if !strings.Contains(plain, "ÍTEMS PRINCIPALES") {
				t.Errorf("ES output missing ÍTEMS PRINCIPALES:\n%s", plain)
			}

			colored := FormatQuickBuild(s, champ, b, true)
			if !strings.Contains(colored, "\x1b[") {
				t.Errorf("expected ANSI color codes when color=true (%s/%s)", lang, tc.key)
			}
		}
	}
}

func TestQuickReportsJSON(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	for _, tc := range []struct {
		game model.Game
		key  string
	}{
		{model.GameLoL, "Ahri"},
		{model.GameDeadlock, "Abrams"},
	} {
		s := loadOffline(t, tc.game)
		champ := findChampion(t, s, tc.key)
		b := champ.Build(champ.MainRoleIdx())
		rep := BuildQuickReport(s, champ, b)

		raw, err := json.Marshal(rep)
		if err != nil {
			t.Fatalf("marshal QuickBuildReport: %v", err)
		}
		var roundtrip QuickBuildReport
		if err := json.Unmarshal(raw, &roundtrip); err != nil {
			t.Fatalf("unmarshal QuickBuildReport: %v", err)
		}
		if roundtrip.Key != tc.key || len(roundtrip.CoreItems) == 0 || roundtrip.Games <= 0 {
			t.Errorf("unexpected report for %s: %+v", tc.key, roundtrip)
		}

		listRep := BuildQuickListReport(s)
		if listRep.Count != len(s.Champions) || len(listRep.Entries) != len(s.Champions) {
			t.Errorf("list report count mismatch: got %d / %d, want %d", listRep.Count, len(listRep.Entries), len(s.Champions))
		}
		for i := 1; i < len(listRep.Entries); i++ {
			if listRep.Entries[i].WilsonLower > listRep.Entries[i-1].WilsonLower {
				t.Errorf("list report not sorted by WilsonLower descending at %d", i)
				break
			}
		}
	}
}

func TestAppWithStartTarget(t *testing.T) {
	t.Setenv("MOBATUI_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	lol := loadOffline(t, model.GameLoL)
	dl := loadOffline(t, model.GameDeadlock)

	// Jump straight to LoL Ahri detail.
	app := NewApp(testLoader(t)).WithStartTarget(model.GameLoL, "ahri", "")
	if app.screen != screenLoading {
		t.Fatalf("expected screenLoading, got %v", app.screen)
	}
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: lol})
	app = m.(App)
	if app.screen != screenDetail || app.detail.champ.Key != "Ahri" {
		t.Fatalf("expected Ahri detail, got screen=%v champ=%v", app.screen, app.detail.champ)
	}

	// Jump straight to LoL Ahri SUPPORT role.
	app = NewApp(testLoader(t)).WithStartTarget(model.GameLoL, "ahri", model.RoleSupport)
	m, _ = app.Update(sessionLoadedMsg{game: model.GameLoL, session: lol})
	app = m.(App)
	if app.screen != screenDetail || app.detail.CurrentBuild().Role != model.RoleSupport {
		t.Fatalf("expected Ahri SUPPORT, got screen=%v role=%v", app.screen, app.detail.CurrentBuild().Role)
	}

	// Jump straight to Deadlock Abrams.
	app = NewApp(testLoader(t)).WithStartTarget(model.GameDeadlock, "abrams", "")
	m, _ = app.Update(sessionLoadedMsg{game: model.GameDeadlock, session: dl})
	app = m.(App)
	if app.screen != screenDetail || app.detail.champ.Key != "Abrams" {
		t.Fatalf("expected Abrams detail, got screen=%v champ=%v", app.screen, app.detail.champ)
	}

	// Unknown champion lands on screenList with filter prefilled and toast.
	app = NewApp(testLoader(t)).WithStartTarget(model.GameLoL, "nope", "")
	m, cmd := app.Update(sessionLoadedMsg{game: model.GameLoL, session: lol})
	app = m.(App)
	if app.screen != screenList || !app.list.FilterActive() || app.list.filterBuf != "nope" {
		t.Fatalf("expected filtered list for 'nope', got screen=%v active=%v buf=%q",
			app.screen, app.list.FilterActive(), app.list.filterBuf)
	}
	if cmd == nil {
		t.Error("expected toast command when target champion is missing")
	}
}

func TestLoadSessionSkipArt(t *testing.T) {
	l := testLoader(t)
	l.SkipArt = true
	s, err := LoadSession(model.GameLoL, l)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.ChampionArt) != 0 || len(s.ItemArt) != 0 {
		t.Errorf("SkipArt=true should leave art maps empty, got champs=%d items=%d", len(s.ChampionArt), len(s.ItemArt))
	}
	if len(s.Champions) == 0 || len(s.Names.Items) == 0 {
		t.Error("SkipArt=true should still load champions and item names")
	}
}

func TestResolveQuickMatchupTarget(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	tests := []struct {
		args      []string
		wantGame  model.Game
		wantChamp string
		wantRole  model.Role
		wantEnemy string
		wantERole model.Role
		wantVS    bool
		wantErr   bool
	}{
		{[]string{"lol", "ahri"}, model.GameLoL, "ahri", "", "", "", false, false},
		{[]string{"lol", "ahri", "vs", "yasuo"}, model.GameLoL, "ahri", "", "yasuo", "", true, false},
		{[]string{"lol", "ahri", "mid", "vs", "yasuo"}, model.GameLoL, "ahri", model.RoleMiddle, "yasuo", "", true, false},
		{[]string{"lol", "lee", "sin", "jg", "vs", "jarvan", "iv", "jungle"}, model.GameLoL, "lee sin", model.RoleJungle, "jarvan iv", model.RoleJungle, true, false},
		{[]string{"lol", "vs", "yasuo"}, "", "", "", "", "", true, true},
		{[]string{"lol", "ahri", "vs"}, "", "", "", "", "", true, true},
	}
	for _, tc := range tests {
		g, c, r, e, er, isVS, err := ResolveQuickMatchupTarget(tc.args)
		if (err != nil) != tc.wantErr {
			t.Errorf("ResolveQuickMatchupTarget(%v) err=%v, wantErr=%v", tc.args, err, tc.wantErr)
			continue
		}
		if err == nil && (g != tc.wantGame || c != tc.wantChamp || r != tc.wantRole || e != tc.wantEnemy || er != tc.wantERole || isVS != tc.wantVS) {
			t.Errorf("ResolveQuickMatchupTarget(%v) = (%q,%q,%q,%q,%q,%v), want (%q,%q,%q,%q,%q,%v)",
				tc.args, g, c, r, e, er, isVS, tc.wantGame, tc.wantChamp, tc.wantRole, tc.wantEnemy, tc.wantERole, tc.wantVS)
		}
	}
}

func TestLoadMatchupSessionAndWithDiffFormatters(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	baseSess := loadOffline(t, model.GameLoL)
	ahri := findChampion(t, baseSess, "Ahri")
	baseRaw := ahri.Build(ahri.MainRoleIdx())

	l := testLoader(t)
	l.LoLSingleBuildLoader = func(targets []QuickTargetSpec, opts LoLQueryOptions) ([]*model.ChampionBuilds, error) {
		return []*model.ChampionBuilds{
			{
				Game:        model.GameLoL,
				ChampionID:  baseRaw.ChampionID,
				ChampionKey: "Ahri",
				Role:        model.RoleMiddle,
				Queue:       opts.Queue,
				Tier:        opts.Tier,
				Patch:       "16.24",
				Source:      "lolalytics.com",
				Total:       model.Stats{Games: 5000, Wins: 2550},
				Items:       []model.ItemStats{{ID: 6655, Stats: model.Stats{Games: 3000, Wins: 1550}}},
				Boots:       []model.ItemStats{{ID: 3020, Stats: model.Stats{Games: 3000, Wins: 1550}}},
				RunePages:   []model.RunePageStats{{PrimaryTree: 8100, SecondaryTree: 8200, KeystoneID: 8112, Stats: model.Stats{Games: 2000, Wins: 1030}}},
				Spells:      []model.SummonerStats{{IDs: [2]int{4, 14}, Stats: model.Stats{Games: 2500, Wins: 1300}}},
			},
		}, nil
	}
	l.LoLMatchupLoader = func(req MatchupRequest) (*model.ChampionBuilds, error) {
		return &model.ChampionBuilds{
			Game:        model.GameLoL,
			ChampionID:  req.ChampID,
			ChampionKey: req.ChampKey,
			Role:        req.Role,
			Queue:       model.QueueRanked,
			Tier:        req.Tier,
			Patch:       "16.24",
			Source:      "lolalytics.com",
			Total:       model.Stats{Games: 1200, Wins: 640},
			Items:       []model.ItemStats{{ID: 3157, Stats: model.Stats{Games: 900, Wins: 500}}},
			Boots:       []model.ItemStats{{ID: 3047, Stats: model.Stats{Games: 800, Wins: 440}}},
			RunePages:   []model.RunePageStats{{PrimaryTree: 8200, SecondaryTree: 8100, KeystoneID: 8214, Stats: model.Stats{Games: 900, Wins: 490}}},
			Spells:      []model.SummonerStats{{IDs: [2]int{4, 3}, Stats: model.Stats{Games: 700, Wins: 380}}},
			Matchup: &model.MatchupContext{
				EnemyID:      req.EnemyID,
				EnemyKey:     req.EnemyKey,
				EnemyRole:    model.RoleMiddle,
				UsualWinRate: 0.51,
				EnemyWinRate: 0.50,
				Delta1:       2.1,
			},
		}, nil
	}

	s, champ, base, vs, err := LoadMatchupSession("ahri", model.RoleMiddle, "yasuo", model.RoleMiddle, model.TierDiamondPlus, l)
	if err != nil {
		t.Fatalf("LoadMatchupSession: %v", err)
	}
	if vs.Matchup == nil || vs.Matchup.EnemyName == "" {
		t.Fatalf("expected EnemyName populated, got %+v", vs.Matchup)
	}

	rep := BuildQuickReportWithDiff(s, champ, vs, base)
	if rep.Queue != "ranked" || rep.Tier != "diamond_plus" || rep.CounterDiff == nil || rep.CounterDiff.Empty() {
		t.Fatalf("unexpected matchup report: queue=%q tier=%q diff=%+v", rep.Queue, rep.Tier, rep.CounterDiff)
	}

	txt := FormatQuickBuildWithDiff(s, champ, vs, base, false)
	for _, want := range []string{"MIDDLE vs Yasuo", "Dia+", "VS Yasuo", "Counter vs Yasuo"} {
		if !strings.Contains(txt, want) {
			t.Errorf("text missing %q:\n%s", want, txt)
		}
	}
	assertNoSpanishLeaks(t, "FormatQuickBuildWithDiff EN", txt)

	md := FormatQuickBuildMarkdownWithDiff(s, champ, vs, base)
	for _, want := range []string{"## Ahri (MIDDLE vs Yasuo)", "Dia+", "> ⚡ Counter vs Yasuo:"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	assertNoSpanishLeaks(t, "FormatQuickBuildMarkdownWithDiff EN", md)

	// Same champion error check.
	if _, _, _, _, err := LoadMatchupSession("ahri", "", "ahri", "", model.TierEmeraldPlus, l); err == nil {
		t.Fatal("expected error for Ahri vs Ahri")
	}
}
