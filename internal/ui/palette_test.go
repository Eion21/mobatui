package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

func typePaletteText(t *testing.T, app App, s string) App {
	t.Helper()
	for _, r := range s {
		m, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		app = m.(App)
	}
	return app
}

func TestPaletteOpenFilterExecuteAndEsc(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	// Open & close in screenPick.
	app := NewApp(testLoader(t))
	app.width, app.height = 100, 30
	m, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	if !app.palette.open {
		t.Fatal("expected palette to open on ctrl+k in screenPick")
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.palette.open {
		t.Fatal("expected palette to close on esc")
	}

	// Load LoL session into screenList.
	s := loadOffline(t, model.GameLoL)
	m, _ = app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	// Open palette, filter "MID", execute role_mid.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	if !app.palette.open {
		t.Fatal("expected palette to open on ctrl+k in screenList")
	}
	app = typePaletteText(t, app, "mid")
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.palette.open {
		t.Fatal("expected palette to close after enter")
	}
	if app.list.RoleFilter() != model.RoleMiddle {
		t.Fatalf("expected RoleMiddle after role_mid, got %q", app.list.RoleFilter())
	}

	// Execute toggle_fav via palette.
	sel := app.list.SelectedChampion()
	if sel == nil {
		t.Fatal("expected selected champion")
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	app = typePaletteText(t, app, "toggle favorite")
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if !app.cfg.IsFavorite(string(model.GameLoL), sel.Key) {
		t.Fatalf("expected %s to be favorited via palette", sel.Key)
	}

	// Execute compare via palette.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	app = typePaletteText(t, app, "compare")
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenCompare {
		t.Fatalf("expected screenCompare, got %v", app.screen)
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.screen != screenList {
		t.Fatalf("expected return to screenList, got %v", app.screen)
	}

	// Execute item_search via palette.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	app = typePaletteText(t, app, "who builds")
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenItemSearch {
		t.Fatalf("expected screenItemSearch, got %v", app.screen)
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.screen != screenList {
		t.Fatalf("expected return to screenList from item search, got %v", app.screen)
	}

	// Open & close palette in screenDetail.
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	if app.screen != screenDetail {
		t.Fatalf("expected screenDetail, got %v", app.screen)
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	app = m.(App)
	if !app.palette.open {
		t.Fatal("expected palette to open on ctrl+k in screenDetail")
	}
	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = m.(App)
	if app.palette.open {
		t.Fatal("expected palette to close on esc in screenDetail")
	}
}

func TestPaletteAcceptsJKV(t *testing.T) {
	var p paletteModel
	p.openWith([]paletteAction{
		{ID: "a", Category: "NAV", Title: "Jump key value", Shortcut: "x"},
	})
	for _, r := range []rune{'j', 'k', 'v'} {
		picked, closed := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		if picked != nil || closed {
			t.Fatalf("typing %q should not pick or close palette", r)
		}
	}
	if p.query != "jkv" {
		t.Fatalf("expected query %q, got %q", "jkv", p.query)
	}
}

func TestScreenListHeaderAndListMetaSeparateLines(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	for _, sz := range [][2]int{{120, 40}, {100, 32}, {80, 24}} {
		app := NewApp(testLoader(t))
		app.width, app.height = sz[0], sz[1]
		m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
		app = m.(App)

		plain := stripANSIStr(app.View())
		lines := strings.Split(plain, "\n")
		if len(lines) < 3 {
			t.Fatalf("%dx%d: expected >= 3 lines, got %d", sz[0], sz[1], len(lines))
		}
		if !strings.Contains(lines[0], "MOBA TUI") || strings.Contains(lines[0], "Sort:") {
			t.Fatalf("%dx%d: header line malformed or merged with listMeta: %q", sz[0], sz[1], lines[0])
		}
		if !strings.Contains(lines[1], "Sort:") || !strings.Contains(lines[1], "MID") {
			t.Fatalf("%dx%d: listMeta line missing sort/roles: %q", sz[0], sz[1], lines[1])
		}
		lastLine := lines[len(lines)-1]
		if strings.HasPrefix(lastLine, strings.Repeat(" ", 20)) {
			t.Errorf("%dx%d: footer unexpectedly pushed right: %q", sz[0], sz[1], lastLine)
		}
		if sz[0] >= 100 && !strings.Contains(lastLine, "ctrl+k") {
			t.Errorf("%dx%d: footer missing ctrl+k shortcut: %q", sz[0], sz[1], lastLine)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > sz[0] {
				t.Errorf("%dx%d: line %d width %d exceeds %d: %q", sz[0], sz[1], i, w, sz[0], line)
			}
		}
		if len(lines) > sz[1] {
			t.Errorf("%dx%d: view height %d exceeds %d", sz[0], sz[1], len(lines), sz[1])
		}
	}
}

func TestShortHelpRuleOfFive(t *testing.T) {
	isolateCfg(t)
	s := loadOffline(t, model.GameLoL)
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32

	check := func(name string, requirePalette bool) {
		t.Helper()
		bindings := app.shortHelp()
		if len(bindings) > 5 {
			t.Errorf("%s: shortHelp has %d bindings (max 5)", name, len(bindings))
		}
		if requirePalette {
			found := false
			for _, b := range bindings {
				if strings.Contains(b.Help().Key, "ctrl+k") {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: shortHelp missing ctrl+k binding", name)
			}
		}
	}

	app.screen = screenPick
	check("screenPick", false)

	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)
	check("screenList", true)

	m, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = m.(App)
	check("screenDetail(tab0)", true)

	app.detail.tab = 1
	check("screenDetail(tab1)", true)

	app.screen = screenCompare
	app.compare.picking = false
	check("screenCompare", true)

	app.compare.picking = true
	check("screenCompare(picking)", false)

	app.screen = screenItemSearch
	check("screenItemSearch", false)
}

func TestEnglishPaletteAndDeclutteredChrome(t *testing.T) {
	isolateCfg(t)
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	app.detected = model.GameLoL
	app.detectedChamp = "Ahri"
	app.update = &UpdateInfo{Version: "1.2.3", URL: "https://github.com/Eion21/mobatui/releases/tag/v1.2.3"}
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	for _, scr := range []screen{screenPick, screenList, screenDetail, screenCompare, screenItemSearch} {
		app.screen = scr
		app.palette.openWith(app.paletteActions())
		assertNoSpanishLeaks(t, "palette.View", app.palette.View(app.width, app.height))
		app.palette.close()
	}

	app.screen = screenList
	hdr := stripANSIStr(app.header())
	if !strings.Contains(hdr, "League of Legends") || !strings.Contains(hdr, "Ahri") {
		t.Errorf("expected live indicator in header, got: %q", hdr)
	}
	ftr := stripANSIStr(app.footer())
	if strings.Contains(ftr, "Ahri") {
		t.Errorf("footer must not duplicate live indicator from header: %q", ftr)
	}
	app.toast = "Copied"
	ftrToast := stripANSIStr(app.footer())
	if !strings.Contains(ftrToast, "Copied") || strings.Contains(ftrToast, app.status) {
		t.Errorf("footer should replace status with toast, got: %q", ftrToast)
	}
	assertNoSpanishLeaks(t, "helpView", app.helpView())
	assertNoSpanishLeaks(t, "pickView", app.pickView())
	assertNoSpanishLeaks(t, "header", app.header())
	assertNoSpanishLeaks(t, "listMeta", app.listMeta())
	assertNoSpanishLeaks(t, "footer", app.footer())
}
