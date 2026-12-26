package completion

import (
	"strings"
	"testing"
)

func TestGenerateAllShells(t *testing.T) {
	cases := []struct {
		shell  string
		marker string
	}{
		{"bash", "complete -F _mobatui_completions mobatui"},
		{"zsh", "#compdef mobatui"},
		{"fish", "complete -c mobatui"},
		{"powershell", "Register-ArgumentCompleter"},
		{"pwsh", "Register-ArgumentCompleter"},
	}
	for _, tc := range cases {
		script, err := Generate(tc.shell)
		if err != nil {
			t.Fatalf("Generate(%q): %v", tc.shell, err)
		}
		if !strings.Contains(script, tc.marker) {
			t.Errorf("script for %q missing marker %q", tc.shell, tc.marker)
		}
		if !strings.Contains(script, "__complete") {
			t.Errorf("script for %q missing __complete hook", tc.shell)
		}
		if !strings.Contains(script, "compare") || !strings.Contains(script, "itemset") {
			t.Errorf("script for %q missing new subcommands/flags", tc.shell)
		}
		for _, flag := range []string{"aram", "tier", "diamond+", "vs", "live", "builds", "leaderboard", "player", "limit", "search"} {
			if !strings.Contains(script, flag) {
				t.Errorf("script for %q missing %q completion", tc.shell, flag)
			}
		}
	}
	if _, err := Generate("csh"); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}
