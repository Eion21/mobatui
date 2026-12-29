package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolbuild"
	"github.com/Eion21/mobatui/internal/model"
)

func TestBuildLoLItemSetWithPlanAndFallback(t *testing.T) {
	prev := i18n.Current()
	t.Cleanup(func() { i18n.Set(prev) })
	i18n.Set(i18n.EN)

	b := &model.CleanBuild{
		Game:         model.GameLoL,
		ChampionID:   103,
		ChampionKey:  "Ahri",
		ChampionName: "Ahri",
		Role:         model.RoleMiddle,
		Patch:        "16.21",
		StartItems:   []model.ItemStats{{ID: 1056}, {ID: 1056}, {ID: 2003}},
		Wards:        []model.RankedItem{{ItemStats: model.ItemStats{ID: 3340}}},
		Boots:        []model.RankedItem{{ItemStats: model.ItemStats{ID: 3020}}},
		CoreItems: []model.RankedItem{
			{ItemStats: model.ItemStats{ID: 6653}},
			{ItemStats: model.ItemStats{ID: 3157}},
			{ItemStats: model.ItemStats{ID: 3089}},
		},
	}
	plan := &lolbuild.Plan{
		Steps: []lolbuild.Step{{Item: 6653}, {Item: 3020}, {Item: 3157}},
		Alternatives: []lolbuild.CategoryGroup{
			{Category: "burst", Items: []lolbuild.Alternative{{Item: 4645}, {Item: 6653}}},
		},
	}

	raw, err := MarshalLoLItemSet(b, plan)
	if err != nil {
		t.Fatalf("MarshalLoLItemSet: %v", err)
	}
	var got LoLItemSet
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, raw)
	}
	if !reflect.DeepEqual(got.AssociatedMaps, []int{11}) {
		t.Fatalf("associatedMaps = %v, want [11]", got.AssociatedMaps)
	}
	if !reflect.DeepEqual(got.AssociatedChampions, []int{103}) {
		t.Fatalf("associatedChampions = %v, want [103]", got.AssociatedChampions)
	}
	if len(got.Blocks) != 3 {
		t.Fatalf("expected 3 blocks, got %d: %+v", len(got.Blocks), got.Blocks)
	}
	if got.Blocks[0].Type != "Starter & Vision" || len(got.Blocks[0].Items) != 3 {
		t.Fatalf("unexpected block 0 (should dedupe 1056): %+v", got.Blocks[0])
	}
	if got.Blocks[1].Type != "Purchase Route" || got.Blocks[1].Items[0].ID != "6653" {
		t.Fatalf("unexpected block 1: %+v", got.Blocks[1])
	}
	if got.Blocks[2].Type != "Core & Situational" || len(got.Blocks[2].Items) != 2 {
		t.Fatalf("unexpected block 2 (should exclude route items): %+v", got.Blocks[2])
	}

	// Fallback with nil plan and Spanish labels.
	i18n.Set(i18n.ES)
	fb := BuildLoLItemSet(b, nil)
	if fb.Blocks[0].Type != "Iniciales y visión" || fb.Blocks[1].Type != "Ruta de compra" {
		t.Fatalf("unexpected Spanish block labels: %+v", fb.Blocks)
	}
	if fb.Blocks[1].Items[0].ID != "3020" {
		t.Fatalf("expected boots first in nil-plan fallback, got %+v", fb.Blocks[1].Items)
	}
}

func TestWriteAtomicAndSafeFilename(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "out.json")
	if err := WriteAtomic(p, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "{}\n" {
		t.Fatalf("read back = %q, err=%v", data, err)
	}
	if got := SafeFilename("mobatui", "lol", "Lee Sin!", "MIDDLE", "itemset"); got != "mobatui-lol-lee-sin-middle-itemset" {
		t.Fatalf("SafeFilename = %q", got)
	}
}

func TestBuildLoLItemSetARAMAndMatchup(t *testing.T) {
	aram := &model.CleanBuild{
		Game:         model.GameLoL,
		ChampionID:   103,
		ChampionKey:  "Ahri",
		ChampionName: "Ahri",
		Role:         model.RoleAll,
		Queue:        model.QueueARAM,
		Tier:         model.TierDiamondPlus,
		Patch:        "16.24",
		CoreItems:    []model.RankedItem{{ItemStats: model.ItemStats{ID: 6653}}},
	}
	set := BuildLoLItemSet(aram, nil)
	if !reflect.DeepEqual(set.AssociatedMaps, []int{12}) {
		t.Fatalf("ARAM associatedMaps = %v, want [12]", set.AssociatedMaps)
	}
	wantARAMTitle := "MOBA TUI — Ahri (ARAM) [Dia+] 16.24"
	if set.Title != wantARAMTitle {
		t.Fatalf("ARAM title = %q, want %q", set.Title, wantARAMTitle)
	}

	vs := &model.CleanBuild{
		Game:         model.GameLoL,
		ChampionID:   103,
		ChampionKey:  "Ahri",
		ChampionName: "Ahri",
		Role:         model.RoleMiddle,
		Queue:        model.QueueRanked,
		Tier:         model.TierMasterPlus,
		Patch:        "16.24",
		Matchup: &model.MatchupContext{
			EnemyID:   157,
			EnemyKey:  "Yasuo",
			EnemyName: "Yasuo",
		},
		CoreItems: []model.RankedItem{{ItemStats: model.ItemStats{ID: 3157}}},
	}
	vsSet := BuildLoLItemSet(vs, nil)
	if !reflect.DeepEqual(vsSet.AssociatedMaps, []int{11}) {
		t.Fatalf("matchup associatedMaps = %v, want [11]", vsSet.AssociatedMaps)
	}
	wantVSTitle := "MOBA TUI — Ahri (MIDDLE vs Yasuo) [M+] 16.24"
	if vsSet.Title != wantVSTitle {
		t.Fatalf("matchup title = %q, want %q", vsSet.Title, wantVSTitle)
	}

	// Fallback to EnemyKey when EnemyName is empty and omit Emerald+ tier tag.
	vs.Matchup.EnemyName = ""
	vs.Tier = model.TierEmeraldPlus
	vs.Patch = ""
	fbSet := BuildLoLItemSet(vs, nil)
	wantFBTitle := "MOBA TUI — Ahri (MIDDLE vs Yasuo)"
	if fbSet.Title != wantFBTitle {
		t.Fatalf("fallback title = %q, want %q", fbSet.Title, wantFBTitle)
	}
}
