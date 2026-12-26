package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

func TestListPaneWidths(t *testing.T) {
	for _, w := range []int{0, 60, 80, 99} {
		lw, pw := listPaneWidths(w)
		if lw != w || pw != 0 {
			t.Errorf("width=%d: got (%d, %d), want (%d, 0)", w, lw, pw, w)
		}
	}
	for _, w := range []int{100, 120, 160} {
		lw, pw := listPaneWidths(w)
		if pw <= 0 {
			t.Fatalf("width=%d: expected previewW > 0, got %d", w, pw)
		}
		if total := lw + listPreviewGap + pw; total > w {
			t.Errorf("width=%d: listW(%d)+gap(%d)+previewW(%d)=%d exceeds width", w, lw, listPreviewGap, pw, total)
		}
	}
}

func TestListPreviewWideAndNarrow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		game  model.Game
		wants []string
	}{
		{
			name:  "LoL",
			game:  model.GameLoL,
			wants: []string{"Wilson 95%", "ÍTEMS PRINCIPALES", "BOTAS", "RUNAS", "HABILIDADES", "enter abrir · ctrl+k acciones"},
		},
		{
			name:  "Deadlock",
			game:  model.GameDeadlock,
			wants: []string{"Wilson 95%", "ÍTEMS PRINCIPALES", "HABILIDADES", "enter abrir · ctrl+k acciones"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := loadOffline(t, tc.game)
			app := NewApp(testLoader(t))
			app.width, app.height = 80, 30
			m, _ := app.Update(sessionLoadedMsg{game: tc.game, session: s})
			app = m.(App)

			narrow := stripANSIStr(app.View())
			if strings.Contains(narrow, "enter abrir · ctrl+k acciones") {
				t.Errorf("narrow width (80) should not show preview CTA:\n%s", narrow)
			}

			app.width, app.height = 120, 40
			app.resizeList()
			wide := app.View()
			plain := stripANSIStr(wide)
			for _, want := range tc.wants {
				if !strings.Contains(plain, want) {
					t.Errorf("wide view missing %q:\n%s", want, plain)
				}
			}
			for i, line := range strings.Split(plain, "\n") {
				if lw := lipgloss.Width(line); lw > 120 {
					t.Errorf("line %d exceeds 120 cols (%d): %q", i, lw, line)
				}
			}
		})
	}
}

func TestListPreviewUpdatesOnSelection(t *testing.T) {
	s := loadOffline(t, model.GameLoL)
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 40
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	for _, ch := range "ahri" {
		m, _ = app.Update(keyMsg(string(ch)))
		app = m.(App)
	}
	previewAhri := stripANSIStr(app.listPreviewView(60, 35))
	if !strings.Contains(previewAhri, "Ahri") {
		t.Errorf("expected Ahri in preview after filtering:\n%s", previewAhri)
	}

	m, _ = app.Update(keyMsg("esc"))
	app = m.(App)
	for _, ch := range "zzzzzz" {
		m, _ = app.Update(keyMsg(string(ch)))
		app = m.(App)
	}
	previewEmpty := stripANSIStr(app.listPreviewView(60, 35))
	if !strings.Contains(previewEmpty, "Sin coincidencias") {
		t.Errorf("expected empty filter state in preview:\n%s", previewEmpty)
	}
}

func TestListPreviewEnglishNoLeaks(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	for _, g := range []model.Game{model.GameLoL, model.GameDeadlock} {
		s := loadOffline(t, g)
		app := NewApp(testLoader(t))
		app.width, app.height = 120, 40
		m, _ := app.Update(sessionLoadedMsg{game: g, session: s})
		app = m.(App)

		out := app.View()
		assertNoSpanishLeaks(t, "list preview EN "+string(g), out)
		plain := stripANSIStr(out)
		if !strings.Contains(plain, "CORE ITEMS") || !strings.Contains(plain, "enter open · ctrl+k actions") {
			t.Errorf("expected English preview headings for %s:\n%s", g, plain)
		}
	}
}
