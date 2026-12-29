package deadlock

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Eion21/mobatui/internal/cache"
)

func TestCommunityParsersAndRankFormat(t *testing.T) {
	idTests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"399289886", 399289886, true},
		{"[U:1:399289886]", 399289886, true},
		{"76561198359555614", 399289886, true},
		{"0", 0, false},
		{"-5", 0, false},
		{"notanid", 0, false},
		{"9999999999", 0, false},
	}
	for _, tc := range idTests {
		got, ok := ParseSteamAccountID(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseSteamAccountID(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	regTests := map[string]LeaderboardRegion{
		"na":       RegionNAmerica,
		"NAmerica": RegionNAmerica,
		"eu":       RegionEurope,
		"asia":     RegionAsia,
		"latam":    RegionSAmerica,
		"oce":      RegionOceania,
	}
	for in, want := range regTests {
		got, ok := ParseRegion(in)
		if !ok || got != want {
			t.Errorf("ParseRegion(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}
	if _, ok := ParseRegion("mars"); ok {
		t.Error("expected unknown region to fail")
	}

	if got := FormatRankBadge(116, nil); got != "Eternus VI" {
		t.Errorf("FormatRankBadge(116) = %q, want Eternus VI", got)
	}
	if got := FormatRankBadge(0, nil); got != "Obscurus" {
		t.Errorf("FormatRankBadge(0) = %q, want Obscurus", got)
	}
}

func TestFetchCommunityBuildsLeaderboardAndProfile(t *testing.T) {
	prevBase := retryBaseline
	retryBaseline = time.Millisecond
	t.Cleanup(func() { retryBaseline = prevBase })

	var mate503 atomic.Bool
	var lbHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/assets/heroes":
			fmt.Fprint(w, `[{"id":6,"name":"Abrams","player_selectable":true,"items":{"signature1":"ab1","signature2":"ab2"}}]`)
		case "/v1/assets/items":
			fmt.Fprint(w, `[
				{"id":1001,"name":"Close Quarters","type":"upgrade","cost":800,"item_slot_type":"weapon","item_tier":1},
				{"id":2001,"name":"Siphon Life","type":"ability","class_name":"ab1"},
				{"id":2002,"name":"Shoulder Charge","type":"ability","class_name":"ab2"}
			]`)
		case "/v1/assets/ranks":
			fmt.Fprint(w, `[{"tier":11,"name":"Eternus"}]`)
		case "/v1/builds":
			fmt.Fprint(w, `[{
				"num_favorites": 1234,
				"num_weekly_favorites": null,
				"hero_build": {
					"hero_id": 6,
					"hero_build_id": 999,
					"author_account_id": 399289886,
					"name": "Bruiser Abrams",
					"description": "Punch everything\r -Smoke",
					"version": 12,
					"last_updated_timestamp": 1700000000,
					"details": {
						"mod_categories": [
							{"name":"Core","description":"Buy\r\nfirst","mods":[{"ability_id":1001,"annotation":"Must\rbuy","sell_priority":null}]},
							{"name":"#Citadel_HeroBuilds_LateGame","description":"","mods":[{"ability_id":1001,"annotation":"","sell_priority":null}]}
						],
						"ability_order": {"currency_changes":[{"ability_id":2002,"currency_type":1,"delta":-1},{"ability_id":2001,"currency_type":1,"delta":-1}]}
					}
				}
			}]`)
		case "/v1/leaderboard/NAmerica":
			if lbHits.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `{"entries":[
				{"rank":1,"account_name":"SoloID","possible_account_ids":[399289886],"top_hero_ids":[6]},
				{"rank":2,"account_name":"Ambiguous","possible_account_ids":[11,22],"top_hero_ids":[]}
			]}`)
		case "/v1/players/steam":
			ids := r.URL.Query().Get("account_ids")
			if strings.Contains(ids, "777") {
				fmt.Fprint(w, `[{"account_id":777,"personaname":"BestMate"}]`)
				return
			}
			fmt.Fprint(w, `[{"account_id":399289886,"personaname":"ClockingIn160","profileurl":"https://example.com","matches_played_last_30d":42,"last_team_avg_badge":113}]`)
		case "/v1/players/steam-search":
			fmt.Fprint(w, `[{"account_id":399289886,"personaname":"ClockingIn160","matches_played_last_30d":42,"last_team_avg_badge":113}]`)
		case "/v1/players/399289886/rank":
			fmt.Fprint(w, `{"badge":116,"last_match":{"player_rank_initial_win_streak":4,"player_rank_desired_progress_change":480}}`)
		case "/v1/players/hero-stats":
			fmt.Fprint(w, `[{"hero_id":6,"matches_played":20,"wins":13,"kills":100,"deaths":50,"assists":150,"networth_per_min":1200,"damage_per_min":900}]`)
		case "/v1/players/399289886/match-history":
			fmt.Fprint(w, `[{"match_id":555,"hero_id":6,"start_time":1700001000,"match_duration_s":1500,"player_kills":10,"player_deaths":2,"player_assists":12,"net_worth":32000,"player_team":1,"match_result":0,"player_match_outcome":1,"ranked_display_badge":116,"ranked_delta":480}]`)
		case "/v1/players/399289886/mate-stats":
			if mate503.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `[{"mate_id":777,"matches_played":10,"wins":7}]`)
		case "/v1/players/399289886/enemy-stats":
			fmt.Fprint(w, `[{"enemy_id":888,"matches_played":5,"wins":2}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(c, "testdata/deadlock").WithAPIBase(srv.URL)
	ctx := context.Background()

	// Community builds.
	builds, err := api.FetchCommunityBuilds(ctx, 6, "", 5)
	if err != nil {
		t.Fatalf("FetchCommunityBuilds: %v", err)
	}
	if len(builds) != 1 || builds[0].Favorites != 1234 || builds[0].AuthorName != "ClockingIn160" {
		t.Fatalf("unexpected builds: %+v", builds)
	}
	if strings.Contains(builds[0].Description, "\r") || builds[0].Description != "Punch everything\n -Smoke" {
		t.Fatalf("expected CR stripped from description, got %q", builds[0].Description)
	}
	if strings.Contains(builds[0].Categories[0].Description, "\r") || strings.Contains(builds[0].Categories[0].Mods[0].Annotation, "\r") {
		t.Fatalf("expected CR stripped from category/mod text: %+v", builds[0].Categories[0])
	}
	if len(builds[0].Categories) != 2 || builds[0].Categories[1].Name != "Late Game" {
		t.Fatalf("expected humanized Citadel category token, got %+v", builds[0].Categories)
	}
	if builds[0].Categories[0].Mods[0].Name != "Close Quarters" || builds[0].Categories[0].Mods[0].Cost != 800 {
		t.Fatalf("mod metadata missing: %+v", builds[0].Categories[0].Mods[0])
	}
	if len(builds[0].SkillPriority) != 2 || builds[0].SkillPriority[0] != '2' {
		t.Fatalf("unexpected skill priority: %+v", builds[0].SkillPriority)
	}

	// Leaderboard retries once on 503 and succeeds.
	lb, err := api.FetchLeaderboard(ctx, RegionNAmerica, 0)
	if err != nil {
		t.Fatalf("FetchLeaderboard: %v", err)
	}
	if lbHits.Load() != 2 || len(lb) != 2 {
		t.Fatalf("expected 1 retry (2 hits) and 2 rows, got hits=%d rows=%d", lbHits.Load(), len(lb))
	}
	if lb[0].AccountID != 399289886 || lb[0].TopHeroNames[0] != "Abrams" || lb[1].AccountID != 0 {
		t.Fatalf("unexpected leaderboard entries: %+v", lb)
	}

	// SearchPlayers.
	sr, err := api.SearchPlayers(ctx, "ClockingIn160", 5)
	if err != nil || len(sr) != 1 || sr[0].RankName != "Eternus III" {
		t.Fatalf("SearchPlayers = (%+v, %v)", sr, err)
	}

	// PlayerProfile full load.
	prof, err := api.FetchPlayerProfile(ctx, 399289886)
	if err != nil {
		t.Fatalf("FetchPlayerProfile: %v", err)
	}
	if prof.PersonaName != "ClockingIn160" || prof.RankName != "Eternus VI" || prof.WinStreak != 4 {
		t.Fatalf("unexpected profile header: %+v", prof)
	}
	if len(prof.HeroStats) != 1 || prof.HeroStats[0].HeroName != "Abrams" || prof.HeroStats[0].KDA != 5 {
		t.Fatalf("unexpected hero stats: %+v", prof.HeroStats)
	}
	if len(prof.RecentMatches) != 1 || !prof.RecentMatches[0].Won {
		t.Fatalf("unexpected recent matches: %+v", prof.RecentMatches)
	}
	if len(prof.TopMates) != 1 || prof.TopMates[0].PersonaName != "BestMate" {
		t.Fatalf("unexpected mates: %+v", prof.TopMates)
	}

	// Partial 503 degradation with fresh cache instance.
	c2, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mate503.Store(true)
	api2 := NewAPI(c2, "testdata/deadlock").WithAPIBase(srv.URL)
	prof2, err := api2.FetchPlayerProfile(ctx, 399289886)
	if err != nil {
		t.Fatalf("partial 503 should still succeed: %v", err)
	}
	if len(prof2.PartialWarnings) == 0 {
		t.Errorf("expected PartialWarnings when mate-stats returns 503")
	}

	// ErrAPIBusy sentinel on persistent 503.
	busySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer busySrv.Close()
	c3, _ := cache.New(t.TempDir())
	api3 := NewAPI(c3, "testdata/deadlock").WithAPIBase(busySrv.URL)
	if _, err := api3.FetchLeaderboard(ctx, RegionEurope, 0); !errors.Is(err, ErrAPIBusy) {
		t.Fatalf("expected ErrAPIBusy on persistent 503, got %v", err)
	}
}

func TestBuildCategoryNameAndSanitization(t *testing.T) {
	cases := map[string]string{
		"#Citadel_HeroBuilds_EarlyGame":   "Early Game",
		"#citadel_herobuilds_midgame":     "Mid Game",
		"#Citadel_HeroBuilds_LateGame":    "Late Game",
		"#Citadel_HeroBuilds_Situational": "Situational",
		"#Citadel_HeroBuilds_Luxury":      "Luxury",
		"#Citadel_HeroBuilds_Optional":    "Optional",
		"#Citadel_HeroBuilds_CoreItems":   "Core Items",
		"#Citadel_Custom_BuildGroup":      "Custom Build Group",
		"Early / Core":                    "Early / Core",
		"  BEEF\r\n ":                     "BEEF",
	}
	for in, want := range cases {
		if got := formatBuildCategoryName(in); got != want {
			t.Errorf("formatBuildCategoryName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cleanCommunityText("  line1\r\nline2\rline3  "); got != "line1\nline2\nline3" {
		t.Errorf("cleanCommunityText = %q, want line1\\nline2\\nline3", got)
	}
}
