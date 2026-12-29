package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Eion21/mobatui/internal/export"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

// FormatQuickBuildMarkdown formats a build as clean Markdown without ANSI codes,
// suitable for Discord, notes, or clipboard sharing.
func FormatQuickBuildMarkdown(s *Session, champ *ChampEntry, b *model.CleanBuild) string {
	return FormatQuickBuildMarkdownWithDiff(s, champ, b, nil)
}

// FormatQuickBuildMarkdownWithDiff formats a build as Markdown, including a
// counter-build adjustment summary when b is a matchup build and base is non-nil.
func FormatQuickBuildMarkdownWithDiff(s *Session, champ *ChampEntry, b, base *model.CleanBuild) string {
	rep := BuildQuickReportWithDiff(s, champ, b, base)
	var out strings.Builder

	title := formatBuildTitle(s.Game, champ.Name, b)
	fmt.Fprintf(&out, "## %s — %s\n", title, s.Game.DisplayName())

	var meta []string
	if rep.Tier != "" && model.Tier(rep.Tier).Effective() != model.TierEmeraldPlus {
		meta = append(meta, model.Tier(rep.Tier).ShortLabel())
	}
	if rep.Patch != "" {
		meta = append(meta, i18n.Pick("Parche ", "Patch ")+rep.Patch)
	} else if rep.CatalogPatch != "" {
		meta = append(meta, i18n.Pick("Catálogo ", "Catalog ")+rep.CatalogPatch)
	}
	if rep.Source != "" {
		meta = append(meta, rep.Source)
	}
	meta = append(meta,
		"**WR "+pct(rep.WinRate)+"**",
		fmt.Sprintf("%s %s", nThousand(rep.Games), i18n.Pick("partidas", "games")),
		fmt.Sprintf("Wilson 95%%: %s–%s", pct(rep.WilsonLower), pct(rep.WilsonUpper)),
	)
	if b.Matchup != nil && (b.Matchup.Delta1 != 0 || b.Matchup.EnemyWinRate > 0) {
		delta := fmt.Sprintf("Δ %+.1f%%", b.Matchup.Delta1)
		if b.Matchup.EnemyWinRate > 0 {
			meta = append(meta, fmt.Sprintf("vs %s %s (%s)", matchupEnemyLabel(b.Matchup), pct(b.Matchup.EnemyWinRate), delta))
		} else {
			meta = append(meta, delta)
		}
	}
	out.WriteString(strings.Join(meta, " · ") + "\n")

	if rep.CounterDiff != nil {
		out.WriteString("\n> " + rep.CounterDiff.SummaryLine(matchupEnemyLabel(b.Matchup)) + "\n")
	}

	if rep.Route != nil && len(rep.Route.Steps) > 0 {
		out.WriteString("\n### " + i18n.Pick("Ruta de compra", "Purchase route") + "\n")
		for _, st := range rep.Route.Steps {
			extra := ""
			if st.Quest {
				extra = i18n.Pick(" (misión)", " (quest)")
			} else if st.BuyMinute > 0 {
				extra = fmt.Sprintf(" (~%d min)", st.BuyMinute)
			}
			fmt.Fprintf(&out, "%d. **%s**%s\n", st.Order, st.Name, extra)
		}
		out.WriteString("_" + rep.Route.Note + "_\n")
	}

	if len(rep.CoreItems) > 0 {
		out.WriteString("\n### " + i18n.Pick("Ítems principales", "Core items") + "\n")
		for _, it := range rep.CoreItems {
			extra := ""
			if it.AvgBuyMin > 0 {
				extra += fmt.Sprintf(" · ~%.0f min", it.AvgBuyMin)
			}
			if it.Cost > 0 && s.Game == model.GameDeadlock {
				extra += fmt.Sprintf(" · %d %s", it.Cost, i18n.Pick("almas", "souls"))
			}
			fmt.Fprintf(&out, "- **%s** — WR %s · pick %s%s\n", it.Name, pct(it.WinRate), pct(it.PickRate), extra)
		}
	}

	if len(rep.Boots) > 0 {
		bt := rep.Boots[0]
		out.WriteString("\n### " + i18n.Pick("Botas", "Boots") + "\n")
		fmt.Fprintf(&out, "- **%s** — WR %s · pick %s\n", bt.Name, pct(bt.WinRate), pct(bt.PickRate))
	}

	if rep.Runes != nil {
		out.WriteString("\n### " + i18n.Pick("Runas", "Runes") + "\n")
		fmt.Fprintf(&out, "- **%s** · %s / %s — WR %s\n",
			rep.Runes.Keystone, rep.Runes.PrimaryTree, rep.Runes.SecondaryTree, pct(rep.Runes.WinRate))
		if len(rep.Runes.Primary) > 0 {
			out.WriteString("  - " + i18n.Pick("Primario: ", "Primary: ") + strings.Join(rep.Runes.Primary, ", ") + "\n")
		}
		if len(rep.Runes.Secondary) > 0 {
			out.WriteString("  - " + i18n.Pick("Secundario: ", "Secondary: ") + strings.Join(rep.Runes.Secondary, ", ") + "\n")
		}
		if len(rep.Runes.Shards) > 0 {
			out.WriteString("  - " + i18n.Pick("Fragmentos: ", "Shards: ") + strings.Join(rep.Runes.Shards, ", ") + "\n")
		}
	}

	if rep.Spells != nil {
		out.WriteString("\n### " + i18n.Pick("Hechizos", "Spells") + "\n")
		fmt.Fprintf(&out, "- **%s** — WR %s\n", rep.Spells.Names, pct(rep.Spells.WinRate))
	}

	if rep.Skills != nil {
		out.WriteString("\n### " + i18n.Pick("Habilidades", "Skills") + "\n")
		if len(rep.Skills.Priority) > 0 {
			out.WriteString("- max **" + strings.Join(rep.Skills.Priority, " > ") + "**\n")
		}
		if rep.Skills.Sequence != "" {
			out.WriteString("- `" + rep.Skills.Sequence + "`\n")
		}
	}

	if len(rep.WorstMatchups) > 0 || len(rep.BestMatchups) > 0 {
		out.WriteString("\n### Matchups\n")
		if len(rep.WorstMatchups) > 0 {
			parts := make([]string, 0, len(rep.WorstMatchups))
			for _, m := range rep.WorstMatchups {
				parts = append(parts, fmt.Sprintf("%s %s", m.Name, pct(m.WinRate)))
			}
			out.WriteString("- " + i18n.Pick("Difíciles: ", "Hard: ") + strings.Join(parts, " · ") + "\n")
		}
		if len(rep.BestMatchups) > 0 {
			parts := make([]string, 0, len(rep.BestMatchups))
			for _, m := range rep.BestMatchups {
				parts = append(parts, fmt.Sprintf("%s %s", m.Name, pct(m.WinRate)))
			}
			out.WriteString("- " + i18n.Pick("Favorables: ", "Easy: ") + strings.Join(parts, " · ") + "\n")
		}
	}

	return out.String()
}

func exportDetailBuild(s *Session, champ *ChampEntry, b *model.CleanBuild, dir string) (string, error) {
	if s == nil || champ == nil || b == nil {
		return "", fmt.Errorf("%s", i18n.Pick("sin build activa para exportar", "no active build to export"))
	}
	var (
		name string
		data []byte
		err  error
	)
	if s.Game == model.GameLoL {
		plan := s.LolPlan(b, champ.Key, b.Role, s.MissionStateFor(b.Role))
		data, err = export.MarshalLoLItemSet(b, plan)
		parts := []string{"mobatui", "lol", champ.Key}
		if b.Queue == model.QueueARAM {
			parts = append(parts, "aram")
		} else {
			if b.Role != "" {
				parts = append(parts, b.Role.String())
			}
			if b.Matchup != nil {
				enemy := b.Matchup.EnemyKey
				if enemy == "" {
					enemy = b.Matchup.EnemyName
				}
				if enemy != "" {
					parts = append(parts, "vs", enemy)
				}
			}
		}
		if b.Tier != "" && b.Tier.Effective() != model.TierEmeraldPlus {
			parts = append(parts, string(b.Tier.Effective()))
		}
		parts = append(parts, "itemset")
		name = export.SafeFilename(parts...) + ".json"
	} else {
		rep := BuildQuickReport(s, champ, b)
		data, err = json.MarshalIndent(rep, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
		name = export.SafeFilename("mobatui", "deadlock", champ.Key) + ".json"
	}
	if err != nil {
		return "", err
	}
	full := filepath.Join(dir, name)
	if err := export.WriteAtomic(full, data); err != nil {
		return "", err
	}
	return name, nil
}
