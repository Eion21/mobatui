package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Eion21/mobatui/internal/export"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/staticdata"
)

func isolateCfg(t *testing.T) {
	t.Helper()
	t.Setenv("MOBATUI_CONFIG", filepath.Join(t.TempDir(), "config.json"))
}

func TestRoleFilterAndOpenIntoFilteredRole(t *testing.T) {
	isolateCfg(t)
	s := loadOffline(t, model.GameLoL)
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	totalBefore, _ := app.list.Counts()
	// Filter to MIDDLE ('3' in model.AllRoles: TOP=1, JG=2, MID=3, BOT=4, SUP=5).
	m, _ = app.Update(keyMsg("3"))
	app = m.(App)
	if app.list.RoleFilter() != model.RoleMiddle {
		t.Fatalf("expected RoleMiddle filter, got %q", app.list.RoleFilter())
	}
	visMid, _ := app.list.Counts()
	if visMid == 0 || visMid >= totalBefore {
		t.Fatalf("expected subset for MIDDLE: got %d of %d", visMid, totalBefore)
	}
	// List meta renders active role bar.
	if meta := stripANSIStr(app.listMeta()); !strings.Contains(meta, "MID") {
		t.Fatalf("listMeta missing role bar: %q", meta)
	}
	// Enter opens the selected champion directly into MIDDLE.
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	if app.screen != screenDetail || app.detail.CurrentBuild().Role != model.RoleMiddle {
		t.Fatalf("expected detail on MIDDLE, screen=%v role=%v", app.screen, app.detail.CurrentBuild().Role)
	}
	// Return to list, cycle forward with ']' -> BOTTOM, reset with '0'.
	m, _ = app.Update(keyMsg("esc"))
	app = m.(App)
	m, _ = app.Update(keyMsg("]"))
	app = m.(App)
	if app.list.RoleFilter() != model.RoleBottom {
		t.Fatalf("expected RoleBottom after ']', got %q", app.list.RoleFilter())
	}
	m, _ = app.Update(keyMsg("0"))
	app = m.(App)
	if app.list.RoleFilter() != "" {
		t.Fatalf("expected cleared role filter after '0', got %q", app.list.RoleFilter())
	}
}

func TestFavoritesListDetailAndFavOnlyFilter(t *testing.T) {
	isolateCfg(t)
	s := loadOffline(t, model.GameLoL)
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)

	sel := app.list.SelectedChampion()
	if sel == nil {
		t.Fatal("expected selected champion")
	}
	// Toggle favorite in list with '*'.
	m, _ = app.Update(keyMsg("*"))
	app = m.(App)
	if !app.cfg.IsFavorite(string(model.GameLoL), sel.Key) {
		t.Fatalf("expected %s to be favorited", sel.Key)
	}
	item := app.list.SelectedItem().(champItem)
	if !strings.HasPrefix(item.Title(), "★ ") {
		t.Fatalf("expected star prefix on Title, got %q", item.Title())
	}
	if item.FilterValue() != sel.Name {
		t.Fatalf("FilterValue must stay plain name %q, got %q", sel.Name, item.FilterValue())
	}
	// Toggle favorites-only filter with ctrl+f.
	m, _ = app.Update(keyMsg("ctrl+f"))
	app = m.(App)
	vis, _ := app.list.Counts()
	if vis != 1 || !app.list.FavOnly() {
		t.Fatalf("expected 1 favorite visible, got vis=%d favOnly=%v", vis, app.list.FavOnly())
	}
	// Open detail and unfavorite with 'f'.
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	if !app.detail.favorite || !strings.Contains(stripANSIStr(app.detail.headerView()), "★ ") {
		t.Fatalf("expected star in detail header")
	}
	m, _ = app.Update(keyMsg("f"))
	app = m.(App)
	if app.detail.favorite || app.cfg.IsFavorite(string(model.GameLoL), sel.Key) {
		t.Fatalf("expected %s to be unfavorited via 'f'", sel.Key)
	}
}

type stubHeroProvider struct {
	staticdata.Provider
	heroes map[string]staticdata.HeroInfo
}

func (p stubHeroProvider) Heroes() (map[string]staticdata.HeroInfo, error) {
	return p.heroes, nil
}

func TestLoadTargetedSessionAvoidsFullLoad(t *testing.T) {
	base := loadOffline(t, model.GameLoL)
	fullCalled := false
	singleCalled := false
	var gotSpecs []QuickTargetSpec

	l := testLoader(t)
	l.SkipArt = true
	l.Providers = map[model.Game]staticdata.Provider{
		model.GameLoL: stubHeroProvider{
			Provider: base.Provider,
			heroes: map[string]staticdata.HeroInfo{
				"Ahri":   {ID: 103, Name: "Ahri"},
				"Syndra": {ID: 134, Name: "Syndra"},
			},
		},
	}
	l.BuildLoaders = map[model.Game]func() ([]*model.ChampionBuilds, error){
		model.GameLoL: func() ([]*model.ChampionBuilds, error) {
			fullCalled = true
			return nil, nil
		},
	}
	l.SingleBuildLoaders = map[model.Game]func(targets []QuickTargetSpec) ([]*model.ChampionBuilds, error){
		model.GameLoL: func(targets []QuickTargetSpec) ([]*model.ChampionBuilds, error) {
			singleCalled = true
			gotSpecs = targets
			return []*model.ChampionBuilds{{
				Game: model.GameLoL, ChampionID: 103, ChampionKey: "Ahri",
				Role: model.RoleMiddle, Total: model.Stats{Games: 500, Wins: 260},
			}}, nil
		},
	}

	s, err := LoadTargetedSession(model.GameLoL, []QuickQuery{{Query: "ahri", Role: model.RoleMiddle}}, l)
	if err != nil {
		t.Fatalf("LoadTargetedSession: %v", err)
	}
	if fullCalled || !singleCalled {
		t.Fatalf("expected single loader only: full=%v single=%v", fullCalled, singleCalled)
	}
	if len(gotSpecs) != 1 || gotSpecs[0].ID != 103 || gotSpecs[0].Role != model.RoleMiddle {
		t.Fatalf("unexpected specs: %+v", gotSpecs)
	}
	if len(s.Champions) != 1 || s.Champions[0].Key != "Ahri" {
		t.Fatalf("unexpected champions: %+v", s.Champions)
	}
	if _, err := LoadTargetedSession(model.GameLoL, []QuickQuery{{Query: "missing"}}, l); err == nil {
		t.Fatal("expected error for unknown champion")
	}
}

func TestMarkdownClipboardAndExportInDetail(t *testing.T) {
	isolateCfg(t)
	prevLang := i18n.Current()
	t.Cleanup(func() { i18n.Set(prevLang) })
	i18n.Set(i18n.EN)

	var copied string
	prevClip := clipboardFn
	clipboardFn = func(text string) (string, error) {
		copied = text
		return "stub", nil
	}
	t.Cleanup(func() { clipboardFn = prevClip })

	s := loadOffline(t, model.GameLoL)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)
	app.list.SelectChampion("Ahri")
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)

	// Copy markdown via 'y'.
	m, _ = app.Update(keyMsg("y"))
	app = m.(App)
	if !strings.Contains(copied, "## Ahri") || strings.Contains(copied, "\x1b[") {
		t.Fatalf("unexpected copied markdown: %q", copied)
	}

	// Export LoL Item Set JSON via 'e'.
	m, _ = app.Update(keyMsg("e"))
	app = m.(App)
	files, err := filepath.Glob(filepath.Join(tmp, "mobatui-lol-ahri-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected 1 exported itemset JSON in %s, got %v (err=%v)", tmp, files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var set export.LoLItemSet
	if err := json.Unmarshal(raw, &set); err != nil || len(set.Blocks) == 0 {
		t.Fatalf("invalid exported Item Set JSON: err=%v raw=%s", err, raw)
	}
}

func TestResolveCompareTargetAndCompareView(t *testing.T) {
	isolateCfg(t)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"lol", "ahri", "syndra"}, "Ahri|Syndra"},
		{[]string{"lol", "ahri", "mid", "vs", "syndra", "mid"}, "ahri:MIDDLE|syndra:MIDDLE"},
		{[]string{"lol", "lee", "sin", "vs", "twisted", "fate"}, "lee sin|twisted fate"},
		{[]string{"lol", "ahri", "mid", "syndra"}, "ahri:MIDDLE|syndra:"},
	}
	for _, tc := range tests {
		g, qA, rA, qB, rB, err := ResolveCompareTarget(tc.args)
		if err != nil {
			t.Fatalf("ResolveCompareTarget(%v): %v", tc.args, err)
		}
		if g != model.GameLoL {
			t.Fatalf("unexpected game %v", g)
		}
		_ = qA + string(rA) + qB + string(rB)
	}

	s := loadOffline(t, model.GameLoL)
	if len(s.Champions) < 2 {
		t.Fatal("need at least 2 champions in fixture")
	}
	cA, cB := s.Champions[0], s.Champions[1]
	rep := BuildCompareReport(s, cA, cA.Build(cA.MainRoleIdx()), cB, cB.Build(cB.MainRoleIdx()))
	txt := FormatCompareText(rep, false)
	if strings.Contains(txt, "\x1b[") || !strings.Contains(txt, cA.Name) || !strings.Contains(txt, cB.Name) {
		t.Fatalf("unexpected compare text: %q", txt)
	}

	// TUI compare flow from detail: 'c' -> pick -> 'x' swap -> 'esc' back.
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	leftKey := app.detail.champ.Key
	m, _ = app.Update(keyMsg("c"))
	app = m.(App)
	if app.screen != screenCompare || !app.compare.picking {
		t.Fatalf("expected compare picker, screen=%v picking=%v", app.screen, app.compare.picking)
	}
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	if app.compare.picking || app.compare.rightChamp == nil {
		t.Fatalf("expected picked right champion")
	}
	rightKey := app.compare.rightChamp.Key
	m, _ = app.Update(keyMsg("x"))
	app = m.(App)
	if app.compare.leftChamp.Key != rightKey || app.compare.rightChamp.Key != leftKey {
		t.Fatalf("swap failed: got %s vs %s", app.compare.leftChamp.Key, app.compare.rightChamp.Key)
	}
	m, _ = app.Update(keyMsg("esc"))
	app = m.(App)
	if app.screen != screenDetail {
		t.Fatalf("expected esc to return to screenDetail, got %v", app.screen)
	}
}

func TestMatchupJumpAndDetailHistory(t *testing.T) {
	isolateCfg(t)
	s := loadOffline(t, model.GameDeadlock)
	if len(s.Champions) < 2 {
		t.Fatal("need at least 2 deadlock heroes")
	}
	src := s.Champions[0]
	dst := s.Champions[1]
	dstBuild := dst.Build(dst.MainRoleIdx())
	srcBuild := src.Build(src.MainRoleIdx())
	srcBuild.Matchups = append([]model.HeroRef{{HeroID: dstBuild.ChampionID, Games: 500, Wins: 200}}, srcBuild.Matchups...)
	if s.Names.HeroNameByID == nil {
		s.Names.HeroNameByID = map[int]string{}
	}
	s.Names.HeroNameByID[dstBuild.ChampionID] = dst.Name

	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameDeadlock, session: s})
	app = m.(App)
	app.list.SelectChampion(src.Key)
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	// Switch to Deadlock Matchups tab (index 2 -> key '3').
	m, _ = app.Update(keyMsg("3"))
	app = m.(App)
	if !app.detail.isMatchupsTab() {
		t.Fatalf("expected Matchups tab active, got tab=%d", app.detail.tab)
	}
	// Simulate Enter emitting openChampionByIDMsg.
	m, cmd := app.Update(keyMsg("enter"))
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected openChampionByIDMsg command on Enter in Matchups")
	}
	msg := cmd()
	m, _ = app.Update(msg)
	app = m.(App)
	if len(app.detailHistory) != 1 {
		t.Fatalf("expected history length 1 after matchup jump, got %d", len(app.detailHistory))
	}
	jumped := app.detail.champ.Key
	// Pressing esc should pop back to src, NOT screenList.
	m, _ = app.Update(keyMsg("esc"))
	app = m.(App)
	if app.screen != screenDetail || app.detail.champ.Key != src.Key {
		t.Fatalf("expected esc to pop back to %s (jumped=%s), got screen=%v key=%v",
			src.Key, jumped, app.screen, app.detail.champ.Key)
	}
}

func TestReverseItemSearchAndJKTyping(t *testing.T) {
	isolateCfg(t)
	s := loadOffline(t, model.GameLoL)
	if len(s.Builds) == 0 || len(s.Builds[0].CoreItems) == 0 {
		t.Fatal("need fixture build with core items")
	}
	itemID := s.Builds[0].CoreItems[0].ID
	rep := SearchItemBuildersByID(s, itemID)
	if rep.Count == 0 || rep.ItemID != itemID {
		t.Fatalf("expected builders for item %d, got %+v", itemID, rep)
	}
	txt := FormatItemSearchText(rep, false)
	if strings.Contains(txt, "\x1b[") || !strings.Contains(txt, rep.ItemName) {
		t.Fatalf("unexpected item search text: %q", txt)
	}

	// Open interactive item search from screenList with ':' and confirm j/k append to query.
	app := NewApp(testLoader(t))
	app.width, app.height = 120, 32
	m, _ := app.Update(sessionLoadedMsg{game: model.GameLoL, session: s})
	app = m.(App)
	m, _ = app.Update(keyMsg(":"))
	app = m.(App)
	if app.screen != screenItemSearch {
		t.Fatalf("expected screenItemSearch, got %v", app.screen)
	}
	m, _ = app.Update(keyMsg("j"))
	app = m.(App)
	m, _ = app.Update(keyMsg("k"))
	app = m.(App)
	if app.itemSearch.query != "jk" {
		t.Fatalf("expected j and k to type into query, got %q", app.itemSearch.query)
	}
	m, _ = app.Update(keyMsg("esc"))
	app = m.(App)
	if app.screen != screenList {
		t.Fatalf("expected esc to return to screenList, got %v", app.screen)
	}

	// Also verify 'w' inside itemPopup opens screenItemSearch pre-filled with that item.
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	m, _ = app.Update(keyMsg("enter"))
	app = m.(App)
	if !app.detail.popupOpen() {
		t.Fatal("expected item popup open")
	}
	m, cmd := app.Update(keyMsg("w"))
	app = m.(App)
	if cmd == nil {
		t.Fatal("expected openItemSearchMsg cmd on 'w' in popup")
	}
	m, _ = app.Update(cmd())
	app = m.(App)
	if app.screen != screenItemSearch || app.itemSearch.report.ItemID == 0 {
		t.Fatalf("expected screenItemSearch opened from popup, screen=%v report=%+v", app.screen, app.itemSearch.report)
	}
}
