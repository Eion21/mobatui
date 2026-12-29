// Package export builds portable export formats from normalized mobatui builds.
package export

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolbuild"
	"github.com/Eion21/mobatui/internal/model"
)

// LoLItemSet matches Riot's official League of Legends Item Set import schema.
type LoLItemSet struct {
	Title               string            `json:"title"`
	AssociatedMaps      []int             `json:"associatedMaps"`
	AssociatedChampions []int             `json:"associatedChampions"`
	Blocks              []LoLItemSetBlock `json:"blocks"`
}

// LoLItemSetBlock is a labeled group of items inside a LoL Item Set.
type LoLItemSetBlock struct {
	Type  string            `json:"type"`
	Items []LoLItemSetEntry `json:"items"`
}

// LoLItemSetEntry encodes an item ID (as string per Riot spec) and count.
type LoLItemSetEntry struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
}

// BuildLoLItemSet creates an importable LoL Item Set JSON struct for
// Summoner's Rift (map 11) or Howling Abyss / ARAM (map 12).
func BuildLoLItemSet(b *model.CleanBuild, plan *lolbuild.Plan) LoLItemSet {
	name := b.ChampionName
	if name == "" {
		name = b.ChampionKey
	}
	var label string
	switch {
	case b.Queue == model.QueueARAM:
		label = "ARAM"
	case b.Matchup != nil:
		enemy := b.Matchup.EnemyName
		if enemy == "" {
			enemy = b.Matchup.EnemyKey
		}
		if b.Role != "" {
			label = fmt.Sprintf("%s vs %s", b.Role, enemy)
		} else {
			label = "vs " + enemy
		}
	default:
		label = string(b.Role)
	}
	title := fmt.Sprintf("MOBA TUI — %s (%s)", name, label)
	if b.Tier != "" && b.Tier.Effective() != model.TierEmeraldPlus {
		title += " [" + b.Tier.ShortLabel() + "]"
	}
	if b.Patch != "" {
		title += " " + b.Patch
	}
	champs := []int{}
	if b.ChampionID > 0 {
		champs = []int{b.ChampionID}
	}
	maps := []int{11} // Summoner's Rift
	if b.Queue == model.QueueARAM {
		maps = []int{12} // Howling Abyss
	}

	set := LoLItemSet{
		Title:               title,
		AssociatedMaps:      maps,
		AssociatedChampions: champs,
	}

	// Block 1: Starter & Vision
	var starterIDs []int
	for _, it := range b.StartItems[:min(3, len(b.StartItems))] {
		starterIDs = append(starterIDs, it.ID)
	}
	for _, it := range b.Wards[:min(2, len(b.Wards))] {
		starterIDs = append(starterIDs, it.ID)
	}
	if block := makeBlock(i18n.Pick("Iniciales y visión", "Starter & Vision"), starterIDs); len(block.Items) > 0 {
		set.Blocks = append(set.Blocks, block)
	}

	// Block 2: Purchase Route (or Boots + Core fallback when plan is nil)
	var routeIDs []int
	if plan != nil && len(plan.Steps) > 0 {
		for _, st := range plan.Steps {
			routeIDs = append(routeIDs, st.Item)
		}
	} else {
		if len(b.Boots) > 0 {
			routeIDs = append(routeIDs, b.Boots[0].ID)
		}
		for _, it := range b.CoreItems[:min(5, len(b.CoreItems))] {
			routeIDs = append(routeIDs, it.ID)
		}
	}
	routeSeen := map[int]bool{}
	for _, id := range routeIDs {
		if id > 0 {
			routeSeen[id] = true
		}
	}
	if block := makeBlock(i18n.Pick("Ruta de compra", "Purchase Route"), routeIDs); len(block.Items) > 0 {
		set.Blocks = append(set.Blocks, block)
	}

	// Block 3: Core & Situational items not already listed in Block 2.
	var sitIDs []int
	for _, it := range b.CoreItems {
		if !routeSeen[it.ID] {
			sitIDs = append(sitIDs, it.ID)
		}
	}
	if plan != nil {
		for _, grp := range plan.Alternatives {
			for _, it := range grp.Items {
				if !routeSeen[it.Item] {
					sitIDs = append(sitIDs, it.Item)
				}
			}
		}
	}
	if len(sitIDs) > 10 {
		sitIDs = sitIDs[:10]
	}
	if block := makeBlock(i18n.Pick("Core y situacionales", "Core & Situational"), sitIDs); len(block.Items) > 0 {
		set.Blocks = append(set.Blocks, block)
	}

	return set
}

func makeBlock(label string, ids []int) LoLItemSetBlock {
	seen := map[int]bool{}
	var items []LoLItemSetEntry
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, LoLItemSetEntry{ID: strconv.Itoa(id), Count: 1})
	}
	return LoLItemSetBlock{Type: label, Items: items}
}

// MarshalLoLItemSet renders a build as 2-space indented official Item Set JSON.
func MarshalLoLItemSet(b *model.CleanBuild, plan *lolbuild.Plan) ([]byte, error) {
	data, err := json.MarshalIndent(BuildLoLItemSet(b, plan), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// WriteAtomic writes data to path via a sibling temp file + rename.
func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SafeFilename builds a sanitized lowercase ASCII filename slug from parts.
func SafeFilename(parts ...string) string {
	var out []string
	for _, p := range parts {
		var b strings.Builder
		lastDash := false
		for _, r := range strings.ToLower(strings.TrimSpace(p)) {
			if unicode.IsLetter(r) && r < 128 || unicode.IsDigit(r) && r < 128 {
				b.WriteRune(r)
				lastDash = false
			} else if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if s := strings.Trim(b.String(), "-"); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return "mobatui-export"
	}
	return strings.Join(out, "-")
}
