package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolitems"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/staticdata"
)

func assertNoSpanishLeaks(t *testing.T, label, text string) {
	t.Helper()
	plain := stripANSIStr(text)
	leaks := []string{
		"partidas", "confianza", "almas", "botas", "fragmentos",
		"Tendencia", "Anticuración", "Habilidades", "Resumen",
		"Nueva versión", "AYUDA", "Misión", "misión",
		"DIFÍCILES", "FÁCILES", "SINERGIAS", "SITUACIONALES",
		"AMPLIACIONES", "ORDEN DE COMPRA", "HECHIZOS",
		"RUTA SUGERIDA", "INVENTARIO FINAL", "ALTERNATIVAS POR FUNCIÓN",
		"Build híbrida", "Ruta observada", "esc cierra",
	}
	for _, bad := range leaks {
		if strings.Contains(plain, bad) {
			t.Errorf("%s leaked Spanish %q:\n%s", label, bad, plain)
		}
	}
}

func TestEnglishAppChrome(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	s.DataKind = "caducado"
	s.DataAge = 3 * time.Hour
	s.Omitted = 2

	app := NewApp(testLoader(t))
	app.width, app.height = 120, 40
	app.update = &UpdateInfo{Version: "9.9.9", URL: "https://github.com/Eion21/mobatui/releases/tag/v9.9.9"}
	app.status = statusLine(s)
	app.session = s
	app.list.LoadSession(s, 1)
	app.screen = screenList

	for name, out := range map[string]string{
		"pickView":    app.pickView(),
		"loadingView": app.loadingView(),
		"helpView":    app.helpView(),
		"header":      app.header(),
		"listMeta":    app.listMeta(),
		"list.View":   app.list.View(),
		"footer":      app.footer(),
		"statusLine":  app.status,
	} {
		assertNoSpanishLeaks(t, name, out)
	}

	if got := stripANSIStr(app.pickView()); !strings.Contains(got, "builds and stats in your terminal") || !strings.Contains(got, "monitor:") {
		t.Errorf("pickView EN unexpected:\n%s", got)
	}
	if got := stripANSIStr(app.helpView()); !strings.Contains(got, "HELP") || !strings.Contains(got, "press any key to close") {
		t.Errorf("helpView EN unexpected:\n%s", got)
	}
	if got := stripANSIStr(app.listMeta()); !strings.Contains(got, "of ") || !strings.Contains(got, "Sort: Games") {
		t.Errorf("listMeta EN unexpected:\n%s", got)
	}
	if got := stripANSIStr(app.footer()); !strings.Contains(got, "New version: v9.9.9") || !strings.Contains(got, "v open") || !strings.Contains(got, "V dismiss") {
		t.Errorf("footer EN unexpected:\n%s", got)
	}
	if got := app.status; !strings.Contains(got, "champions") || !strings.Contains(got, "omitted") || !strings.Contains(got, "stale data from") {
		t.Errorf("statusLine EN unexpected:\n%s", got)
	}
}

func TestEnglishLoLDetailAllTabs(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameLoL)
	champ := findChampion(t, s, "Ahri")
	d := newDetailView(champ, s)
	d.width, d.height = 80, 40

	tabs := d.tabs()
	wantTabs := []string{"Items", "Route", "Alt.", "Summary", "Runes", "Skills", "Match."}
	if strings.Join(tabs, ",") != strings.Join(wantTabs, ",") {
		t.Fatalf("LoL tabs EN = %v, want %v", tabs, wantTabs)
	}
	if w := lipgloss.Width(stripANSIStr(d.tabsView())); w > 80 {
		t.Errorf("English LoL tabs bar width %d exceeds 80 cols", w)
	}

	d.width, d.height = 120, 44
	for i, name := range tabs {
		d.tab = i
		d.sync()
		out := d.View()
		assertNoSpanishLeaks(t, "LoL tab "+name, out)
	}

	// Route tab with BOT mission hint.
	var botChamp *ChampEntry
	for _, c := range s.Champions {
		if _, ok := c.ByRole[model.RoleBottom]; ok {
			botChamp = c
			break
		}
	}
	if botChamp != nil {
		bd := newDetailView(botChamp, s)
		bd.width, bd.height = 120, 44
		for i, r := range botChamp.Roles {
			if r == model.RoleBottom {
				bd.roleIdx = i
			}
		}
		bd.tab = 1
		if hint := bd.missionHint(); !strings.Contains(hint, "pre-quest") {
			t.Errorf("missionHint EN unexpected: %q", hint)
		}
		assertNoSpanishLeaks(t, "LoL BOT routeTabView", bd.routeTabView())
	}

	// Item popup in English.
	d.tab = 0
	d.itemIdx = 0
	d.showItem = true
	popup := d.itemPopup()
	assertNoSpanishLeaks(t, "LoL itemPopup", popup)
	if !strings.Contains(stripANSIStr(popup), "esc to close") || !strings.Contains(stripANSIStr(popup), "sample") {
		t.Errorf("LoL itemPopup EN missing expected labels:\n%s", stripANSIStr(popup))
	}

	// English category label smoke check.
	if got := altCategoryLabel(lolitems.CatAntiHeal); got != "ANTI-HEAL" {
		t.Errorf("altCategoryLabel(CatAntiHeal) = %q", got)
	}
}

func TestEnglishDeadlockDetailAndHybrid(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	s := loadOffline(t, model.GameDeadlock)
	champ := findChampion(t, s, "Abrams")
	b := champ.Build(0)
	b.WRTrend = []model.WRTrendPoint{
		{Time: 1704067200, WR: 0.51, Games: 1000},
		{Time: 1706745600, WR: 0.53, Games: 1200},
	}
	if len(b.CoreItems) < 3 {
		t.Fatalf("Abrams fixture needs at least 3 CoreItems, got %d", len(b.CoreItems))
	}
	id0, id1, id2 := b.CoreItems[0].ID, b.CoreItems[1].ID, b.CoreItems[2].ID
	if s.ItemMeta == nil {
		s.ItemMeta = map[int]staticdata.ItemInfo{}
	}
	s.ItemMeta[id0] = staticdata.ItemInfo{Name: "Test Gun", Cost: 800, Category: "weapon", Tier: 1}
	s.ItemMeta[id1] = staticdata.ItemInfo{Name: "Test Armor", Cost: 1600, Category: "vitality", Tier: 2}
	s.ItemMeta[id2] = staticdata.ItemInfo{Name: "Test Healbane", Cost: 1250, Category: "vitality", Tier: 2}
	s.Names.Items[id0] = "Test Gun"
	s.Names.Items[id1] = "Test Armor"
	s.Names.Items[id2] = "Test Healbane"

	view := &HybridBuildView{
		Key:        s.HybridKey,
		Confidence: 0.80,
		FinalItems: 2,
		Spent:      2400,
		Standard: []HybridStep{
			{Item: id0, Name: "Test Gun", Phase: 0, Minute: 4, Confidence: 0.82, Share: 0.72, Origin: []string{"observed"}, Reason: "share 72% · confianza alta (0.82) · cadena de 2"},
		},
		Extensions: []HybridStep{
			{Item: id1, Name: "Test Armor", Phase: 2, Minute: 24, Confidence: 0.55, Share: 0.40, Origin: []string{"statistical"}, Reason: "paso hacia Upgraded Armor"},
		},
		Situationals: []HybridStep{
			{Item: id2, Name: "Test Healbane", Phase: 1, Minute: 12, Confidence: 0.60, Share: 0.35, Origin: []string{"statistical"}, Reason: "Anticuración"},
		},
	}
	s.HybridLoader = hybridStub{build: view}
	s.Hybrids = map[string]*HybridBuildView{"Abrams": view}

	d := newDetailView(champ, s)
	d.width, d.height = 120, 64
	for i, name := range d.tabs() {
		d.tab = i
		d.sync()
		out := d.View()
		assertNoSpanishLeaks(t, "Deadlock tab "+name, out)
	}

	d.tab = 0
	d.sync()
	itemsPlain := stripANSIStr(d.View())
	for _, want := range []string{"Hybrid build", "confidence high", "EXTENSIONS", "SITUATIONAL · Anti-heal", "souls", "Trend ", "Jan 24"} {
		if !strings.Contains(itemsPlain, want) {
			t.Errorf("Deadlock EN Items tab missing %q:\n%s", want, itemsPlain)
		}
	}

	// Standard hybrid popup reason translation.
	d.itemIdx = 0
	d.showItem = true
	popup0 := stripANSIStr(d.itemPopup())
	assertNoSpanishLeaks(t, "Deadlock hybrid popup[0]", popup0)
	if flat := collapsePlain(popup0); !strings.Contains(flat, "high confidence (0.82)") || !strings.Contains(flat, "2-item chain") {
		t.Errorf("Deadlock popup[0] reason not translated:\n%s", popup0)
	}

	// Extension popup reason translation.
	d.itemIdx = 1
	popup1 := stripANSIStr(d.itemPopup())
	assertNoSpanishLeaks(t, "Deadlock hybrid popup[1]", popup1)
	if flat := collapsePlain(popup1); !strings.Contains(flat, "builds into Upgraded Armor") {
		t.Errorf("Deadlock popup[1] reason not translated:\n%s", popup1)
	}

	// Situational popup role translation.
	d.itemIdx = 2
	popup2 := stripANSIStr(d.itemPopup())
	assertNoSpanishLeaks(t, "Deadlock hybrid popup[2]", popup2)
	if flat := collapsePlain(popup2); !strings.Contains(flat, "role: Anti-heal") {
		t.Errorf("Deadlock popup[2] role not translated:\n%s", popup2)
	}
}

func TestEnglishHelpers(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.ES) })
	i18n.Set(i18n.EN)

	if ConfidenceWord(0.8) != "high" || ConfidenceWord(0.5) != "moderate" || ConfidenceWord(0.2) != "low" {
		t.Error("ConfidenceWord EN mismatch")
	}
	prov := patchProvenance{StatsPatch: "16.22", CatalogPatch: "16.23.1"}
	if got := headerPatchLabel(prov, true); !strings.Contains(got, "Data 16.22") || !strings.Contains(got, "different patches") {
		t.Errorf("headerPatchLabel EN = %q", got)
	}
	if got := footerPatchLabel(patchProvenance{}, true); got != "Unversioned catalog" {
		t.Errorf("footerPatchLabel EN = %q", got)
	}
	lines := provenanceLines(prov, "MIDDLE", "lolalytics.com", "Ahri")
	if !strings.Contains(lines[0], "source lolalytics.com") || !strings.Contains(lines[1], "patches: data 16.22 · catalog 16.23.1") {
		t.Errorf("provenanceLines EN = %v", lines)
	}
	if sampleLabel(50) != "insufficient sample" || sampleLabel(200) != "limited sample" {
		t.Error("sampleLabel EN mismatch")
	}
	if evidenceWord(0) != "no sample" || evidenceWord(50) != "insufficient" || evidenceWord(200) != "limited" || evidenceWord(1000) != "solid" {
		t.Error("evidenceWord EN mismatch")
	}
	if !strings.Contains(uncertaintyExplanation(50), "Under 100 games") {
		t.Errorf("uncertaintyExplanation EN = %q", uncertaintyExplanation(50))
	}
	if !strings.Contains(biasWarning(deltaAviso), "possible selection bias") {
		t.Errorf("biasWarning EN = %q", biasWarning(deltaAviso))
	}
	if !strings.Contains(biasExplanation(), "win probability") {
		t.Errorf("biasExplanation EN = %q", biasExplanation())
	}
	if classifyRunsError(errors.New("unknown hero: Foo")) != routeReasonUnknown {
		t.Error("classifyRunsError should detect English unknown hero error")
	}
	if got := routeReasonUnknown.short(); got != "hero not in catalog" {
		t.Errorf("routeReasonUnknown.short() EN = %q", got)
	}
	if got := localizeHybridReason("cadena incompleta: falta 101 en el catálogo"); got != "incomplete chain: missing 101 in catalog" {
		t.Errorf("localizeHybridReason EN = %q", got)
	}
}
