package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Eion21/mobatui/internal/ui"
)

func TestReorderArgs(t *testing.T) {
	tests := []struct {
		in   []string
		want []string
	}{
		{
			in:   []string{"lol", "ahri", "--json", "--lang", "en"},
			want: []string{"--json", "--lang", "en", "lol", "ahri"},
		},
		{
			in:   []string{"lol", "lee", "sin", "jungle", "-offline", "-lang=es"},
			want: []string{"-offline", "-lang=es", "lol", "lee", "sin", "jungle"},
		},
		{
			in:   []string{"--data", "/tmp/c", "deadlock", "abrams", "--", "--not-a-flag"},
			want: []string{"--data", "/tmp/c", "deadlock", "abrams", "--", "--not-a-flag"},
		},
		{
			in:   []string{"dota", "pudge", "--unknown"},
			want: []string{"--unknown", "dota", "pudge"},
		},
		{
			in:   []string{"lol", "ahri", "mid", "--aram", "--tier", "diamond+", "--vs", "yasuo"},
			want: []string{"--aram", "--tier", "diamond+", "--vs", "yasuo", "lol", "ahri", "mid"},
		},
		{
			in:   []string{"deadlock", "builds", "abrams", "--limit", "5", "--search", "bruiser"},
			want: []string{"--limit", "5", "--search", "bruiser", "deadlock", "builds", "abrams"},
		},
	}
	for _, tc := range tests {
		got := reorderArgs(tc.in)
		if !slices.Equal(got, tc.want) {
			t.Errorf("reorderArgs(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestQuickCLIBinaryOffline(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles binary: skipped under -short")
	}
	exe := buildMobatui(t)
	run := func(args ...string) (string, error) {
		t.Helper()
		home := t.TempDir()
		cmd := exec.Command(exe, append(args, "--data", filepath.Join(home, "cache"))...)
		cmd.Env = []string{
			"HOME=" + home,
			"PATH=" + os.Getenv("PATH"),
			"HTTP_PROXY=http://127.0.0.1:9",
			"HTTPS_PROXY=http://127.0.0.1:9",
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// English plain-text LoL lookup (piped stdout => zero ANSI escapes).
	out, err := run("lol", "ahri", "--offline", "--lang", "en")
	if err != nil {
		t.Fatalf("lol ahri EN failed: %v\n%s", err, out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("expected no ANSI codes on non-TTY stdout:\n%q", out)
	}
	for _, want := range []string{"Ahri", "MIDDLE", "Wilson 95%", "CORE ITEMS"} {
		if !strings.Contains(out, want) {
			t.Errorf("lol ahri EN missing %q:\n%s", want, out)
		}
	}

	// Spanish multi-word unquoted LoL lookup with role.
	out, err = run("lol", "lee", "sin", "jungle", "--offline", "--lang", "es")
	if err != nil {
		t.Fatalf("lol lee sin jungle ES failed: %v\n%s", err, out)
	}
	for _, want := range []string{"Lee Sin", "JUNGLE", "ÍTEMS PRINCIPALES"} {
		if !strings.Contains(out, want) {
			t.Errorf("lol lee sin jungle ES missing %q:\n%s", want, out)
		}
	}

	// English Deadlock lookup.
	out, err = run("deadlock", "abrams", "--offline", "--lang", "en")
	if err != nil {
		t.Fatalf("deadlock abrams EN failed: %v\n%s", err, out)
	}
	for _, want := range []string{"Abrams", "Deadlock", "CORE ITEMS"} {
		if !strings.Contains(out, want) {
			t.Errorf("deadlock abrams EN missing %q:\n%s", want, out)
		}
	}

	// Single-build JSON output.
	out, err = run("lol", "ahri", "--offline", "--json", "--lang", "en")
	if err != nil {
		t.Fatalf("lol ahri --json failed: %v\n%s", err, out)
	}
	var buildRep ui.QuickBuildReport
	if err := json.Unmarshal([]byte(out), &buildRep); err != nil {
		t.Fatalf("invalid build JSON: %v\n%s", err, out)
	}
	if buildRep.Key != "Ahri" || buildRep.Role != "MIDDLE" || len(buildRep.CoreItems) == 0 {
		t.Errorf("unexpected JSON build report: %+v", buildRep)
	}

	// Roster JSON output.
	out, err = run("lol", "--offline", "--json")
	if err != nil {
		t.Fatalf("lol --json failed: %v\n%s", err, out)
	}
	var listRep ui.QuickListReport
	if err := json.Unmarshal([]byte(out), &listRep); err != nil {
		t.Fatalf("invalid list JSON: %v\n%s", err, out)
	}
	if listRep.Count != 14 || len(listRep.Entries) != 14 {
		t.Errorf("expected 14 entries in lol --json, got %d (%d)", listRep.Count, len(listRep.Entries))
	}

	// Error cases must exit non-zero with clear stderr message.
	for _, args := range [][]string{
		{"dota", "pudge", "--offline"},
		{"lol", "nope", "--offline"},
		{"lol", "ahri", "top", "--offline"},
		{"--json", "--offline"},
		{"lol", "ahri", "--json", "--tui", "--offline"},
		{"lol", "ahri", "--aram", "--offline", "--lang", "en"},
		{"lol", "ahri", "mid", "--aram", "--offline"},
		{"lol", "ahri", "--tier", "diamond+", "--offline", "--lang", "en"},
		{"lol", "ahri", "--tier", "bronze_fake", "--offline"},
		{"lol", "ahri", "vs", "yasuo", "--aram", "--offline"},
		{"lol", "ahri", "vs", "yasuo", "--vs", "zed", "--offline"},
		{"deadlock", "abrams", "--aram", "--offline"},
		{"deadlock", "abrams", "--tier", "gold+", "--offline"},
		{"deadlock", "abrams", "vs", "bebop", "--offline"},
		{"--vs", "yasuo", "--offline"},
		{"lol", "live", "--offline", "--lang", "en"},
		{"deadlock", "builds", "abrams", "--offline", "--lang", "en"},
		{"deadlock", "leaderboard", "na", "--offline", "--lang", "en"},
		{"deadlock", "leaderboard", "mars", "abrams", "--offline", "--lang", "en"},
		{"deadlock", "player", "399289886", "--offline", "--lang", "en"},
	} {
		out, err := run(args...)
		if err == nil {
			t.Errorf("expected non-zero exit for %v, got:\n%s", args, out)
		}
		if !strings.Contains(out, "mobatui:") {
			t.Errorf("expected mobatui: error prefix for %v, got:\n%s", args, out)
		}
	}
}
