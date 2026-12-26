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
