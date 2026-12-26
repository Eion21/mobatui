package deadlock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Eion21/mobatui/internal/i18n"
)

const (
	ttlCommunityBuilds = 30 * time.Minute
	ttlLeaderboard     = 15 * time.Minute
	ttlPlayerProfile   = 10 * time.Minute
	ttlSteamSearch     = 5 * time.Minute

	steamID64Base int64 = 76561197960265728
	maxSteamID3   int64 = 4294967295
)

var (
	// ErrAPIBusy indicates deadlock-api.com returned a transient overload/load-shedding status (429/502/503/504).
	ErrAPIBusy = errors.New("deadlock-api busy")
	// ErrNotFound indicates the requested player, build, or resource does not exist (HTTP 404).
	ErrNotFound = errors.New("deadlock-api not found")
)

var defaultRankNames = map[int]string{
	0:  "Obscurus",
	1:  "Initiate",
	2:  "Seeker",
	3:  "Acolyte",
	4:  "Sentinel",
	5:  "Mystic",
	6:  "Ritualist",
	7:  "Emissary",
	8:  "Oracle",
	9:  "Phantom",
	10: "Ascendant",
	11: "Eternus",
}

// LeaderboardRegion names a Deadlock regional leaderboard.
type LeaderboardRegion string

const (
	RegionNAmerica LeaderboardRegion = "NAmerica"
	RegionEurope   LeaderboardRegion = "Europe"
	RegionAsia     LeaderboardRegion = "Asia"
	RegionSAmerica LeaderboardRegion = "SAmerica"
	RegionOceania  LeaderboardRegion = "Oceania"
)

// AllRegions lists all supported Deadlock leaderboard regions.
var AllRegions = []LeaderboardRegion{
	RegionNAmerica,
	RegionEurope,
	RegionAsia,
	RegionSAmerica,
	RegionOceania,
}

// ShortLabel returns a compact region badge label.
func (r LeaderboardRegion) ShortLabel() string {
	switch r {
	case RegionEurope:
		return "EU"
	case RegionAsia:
		return "Asia"
	case RegionSAmerica:
		return "SA"
	case RegionOceania:
		return "OCE"
	default:
		return "NA"
	}
}

// ParseRegion normalizes a region string (case-insensitive aliases).
func ParseRegion(s string) (LeaderboardRegion, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "na", "namerica", "northamerica", "north_america", "us":
		return RegionNAmerica, true
	case "eu", "europe":
		return RegionEurope, true
	case "asia", "ap":
		return RegionAsia, true
	case "sa", "samerica", "southamerica", "south_america", "latam":
		return RegionSAmerica, true
	case "oce", "oceania", "au":
		return RegionOceania, true
	default:
		return "", false
	}
}

// ParseSteamAccountID parses SteamID3 ("399289886"), "[U:1:399289886]", or
// SteamID64 (>= 76561197960265728) into a validated SteamID3 account_id.
func ParseSteamAccountID(s string) (int64, bool) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, false
	}
	if strings.HasPrefix(strings.ToUpper(raw), "[U:1:") && strings.HasSuffix(raw, "]") {
		raw = raw[5 : len(raw)-1]
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	if n >= steamID64Base {
		n -= steamID64Base
	}
	if n <= 0 || n > maxSteamID3 {
		return 0, false
	}
	return n, true
}

// FormatRankBadge converts a Deadlock badge integer (e.g. 116) into a readable label ("Eternus VI").
func FormatRankBadge(badge int, rankNames map[int]string) string {
	if badge < 0 {
		return ""
	}
	if badge == 0 {
		if n := rankNames[0]; n != "" {
			return n
		}
		return defaultRankNames[0]
	}
	tier := badge / 10
	sub := badge % 10
	name := rankNames[tier]
	if name == "" {
		name = defaultRankNames[tier]
	}
	if name == "" {
		return fmt.Sprintf("Rank %d", badge)
	}
	romans := []string{"", "I", "II", "III", "IV", "V", "VI"}
	if sub >= 1 && sub < len(romans) {
		return name + " " + romans[sub]
	}
	return name
}

// CommunityMod describes an item inside a community build category.
type CommunityMod struct {
	ItemID       int    `json:"item_id"`
	Name         string `json:"name"`
	Cost         int    `json:"cost,omitempty"`
	Tier         int    `json:"tier,omitempty"`
	Category     string `json:"category,omitempty"`
	Annotation   string `json:"annotation,omitempty"`
	SellPriority int    `json:"sell_priority,omitempty"`
}

// CommunityBuildCategory groups mods in a community build (e.g. Early, Mid, Late).
type CommunityBuildCategory struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Mods        []CommunityMod `json:"mods"`
}

// CommunityBuild summarizes a player-created Deadlock build from /v1/builds.
type CommunityBuild struct {
	BuildID         int                      `json:"build_id"`
	HeroID          int                      `json:"hero_id"`
	AuthorID        int64                    `json:"author_id,omitempty"`
	AuthorName      string                   `json:"author_name,omitempty"`
	Name            string                   `json:"name"`
	Description     string                   `json:"description,omitempty"`
	Version         int                      `json:"version,omitempty"`
	Favorites       int                      `json:"favorites"`
	WeeklyFavorites int                      `json:"weekly_favorites,omitempty"`
	LastUpdated     int64                    `json:"last_updated,omitempty"`
	Categories      []CommunityBuildCategory `json:"categories"`
	SkillPriority   []rune                   `json:"skill_priority,omitempty"`
}

// LeaderboardEntry represents a single row on a regional or hero leaderboard.
type LeaderboardEntry struct {
	Rank               int      `json:"rank"`
	AccountName        string   `json:"account_name"`
	AccountID          int64    `json:"account_id,omitempty"`
	PossibleAccountIDs []int64  `json:"possible_account_ids,omitempty"`
	TopHeroIDs         []int    `json:"top_hero_ids,omitempty"`
	TopHeroNames       []string `json:"top_hero_names,omitempty"`
}

// SteamProfile summarizes a Deadlock player's Steam identity and activity.
type SteamProfile struct {
	AccountID        int64  `json:"account_id"`
	PersonaName      string `json:"persona_name"`
	ProfileURL       string `json:"profile_url,omitempty"`
	MatchesLast30d   int    `json:"matches_last_30d,omitempty"`
	LastTeamAvgBadge int    `json:"last_team_avg_badge,omitempty"`
	RankName         string `json:"rank_name,omitempty"`
}

// PlayerHeroStat holds aggregated per-hero performance for a Deadlock player.
type PlayerHeroStat struct {
	HeroID         int     `json:"hero_id"`
	HeroName       string  `json:"hero_name"`
	Matches        int     `json:"matches"`
	Wins           int     `json:"wins"`
	WinRate        float64 `json:"win_rate"`
	Kills          int     `json:"kills"`
	Deaths         int     `json:"deaths"`
	Assists        int     `json:"assists"`
	KDA            float64 `json:"kda"`
	NetworthPerMin float64 `json:"networth_per_min,omitempty"`
	DamagePerMin   float64 `json:"damage_per_min,omitempty"`
	LastPlayed     int64   `json:"last_played,omitempty"`
}

// PlayerMatch summarizes a recent match from match-history.
type PlayerMatch struct {
	MatchID     int64  `json:"match_id"`
	HeroID      int    `json:"hero_id"`
	HeroName    string `json:"hero_name"`
	StartTime   int64  `json:"start_time"`
	DurationS   int    `json:"duration_s"`
	Kills       int    `json:"kills"`
	Deaths      int    `json:"deaths"`
	Assists     int    `json:"assists"`
	NetWorth    int    `json:"net_worth"`
	LastHits    int    `json:"last_hits"`
	Denies      int    `json:"denies"`
	Won         bool   `json:"won"`
	Badge       int    `json:"badge,omitempty"`
	RankName    string `json:"rank_name,omitempty"`
	RankedDelta int    `json:"ranked_delta,omitempty"`
}

// PlayerRelation summarizes frequent teammates or opponents.
type PlayerRelation struct {
	AccountID   int64   `json:"account_id"`
	PersonaName string  `json:"persona_name"`
	Matches     int     `json:"matches"`
	Wins        int     `json:"wins"`
	WinRate     float64 `json:"win_rate"`
}

// PlayerProfile aggregates Deadlock profile endpoints for one Steam account.
type PlayerProfile struct {
	AccountID       int64            `json:"account_id"`
	PersonaName     string           `json:"persona_name"`
	ProfileURL      string           `json:"profile_url,omitempty"`
	MatchesLast30d  int              `json:"matches_last_30d,omitempty"`
	Badge           int              `json:"badge,omitempty"`
	RankName        string           `json:"rank_name,omitempty"`
	WinStreak       int              `json:"win_streak,omitempty"`
	LastRankDelta   int              `json:"last_rank_delta,omitempty"`
	HeroStats       []PlayerHeroStat `json:"hero_stats,omitempty"`
	RecentMatches   []PlayerMatch    `json:"recent_matches,omitempty"`
	TopMates        []PlayerRelation `json:"top_mates,omitempty"`
	TopEnemies      []PlayerRelation `json:"top_enemies,omitempty"`
	PartialWarnings []string         `json:"partial_warnings,omitempty"`
}

// getOnDemand fetches path through disk cache (with stale-if-error), bounded
// HTTP timeout, and at most one transient retry on 429/502/503/504 load shedding.
func (a *APIClient) getOnDemand(ctx context.Context, path string, ttl time.Duration) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	fullURL := a.apiBase + path
	res, err := a.c.Get(fullURL, ttl, func() ([]byte, error) {
		var lastErr error
		for attempt := 0; attempt < 2; attempt++ {
			reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fullURL, nil)
			if err != nil {
				cancel()
				return nil, err
			}
			req.Header.Set("User-Agent", userAgent)
			resp, err := a.http.Do(req)
			if err != nil {
				cancel()
				lastErr = err
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if attempt == 0 {
					d, ok := retryDelay(err, attempt)
					if ok && d <= 3*time.Second && hasBudget(ctx, d+200*time.Millisecond) {
						if serr := retrySleep(ctx, d); serr == nil {
							continue
						}
					}
				}
				return nil, err
			}
			body, rerr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
			resp.Body.Close()
			cancel()

			if resp.StatusCode == http.StatusOK {
				if rerr != nil {
					return nil, rerr
				}
				return body, nil
			}
			if resp.StatusCode == http.StatusNotFound {
				return nil, fmt.Errorf("%w: %s", ErrNotFound, path)
			}
			if transientStatus(resp.StatusCode) {
				ra, hasRA := parseRetryAfter(resp.Header)
				he := &httpError{code: resp.StatusCode, path: path, retryAfter: ra, hasAfter: hasRA}
				lastErr = fmt.Errorf("%w: HTTP %d (%s)", ErrAPIBusy, resp.StatusCode, path)
				if attempt == 0 && !a.c.Offline {
					d, ok := retryDelay(he, attempt)
					if ok && d <= 3*time.Second && hasBudget(ctx, d+200*time.Millisecond) {
						if serr := retrySleep(ctx, d); serr == nil {
							continue
						}
					}
				}
				return nil, lastErr
			}
			return nil, fmt.Errorf("deadlock-api: %s → HTTP %d", path, resp.StatusCode)
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, ErrAPIBusy
	})
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

func (a *APIClient) rankNames(ctx context.Context) map[int]string {
	out := make(map[int]string, len(defaultRankNames))
	for k, v := range defaultRankNames {
		out[k] = v
	}
	body, err := a.getOnDemand(ctx, "/v1/assets/ranks", ttlAssets)
	if err != nil {
		return out
	}
	var rows []struct {
		Tier int    `json:"tier"`
		Name string `json:"name"`
	}
	if json.Unmarshal(body, &rows) == nil {
		for _, r := range rows {
			if r.Name != "" {
				out[r.Tier] = r.Name
			}
		}
	}
	return out
}

func (a *APIClient) resolveSteamProfilesBatch(ctx context.Context, ids []int64) map[int64]SteamProfile {
	out := make(map[int64]SteamProfile, len(ids))
	seen := make(map[int64]bool, len(ids))
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || id > maxSteamID3 || seen[id] {
			continue
		}
		seen[id] = true
		parts = append(parts, strconv.FormatInt(id, 10))
		if len(parts) >= 100 {
			break
		}
	}
	if len(parts) == 0 {
		return out
	}
	body, err := a.getOnDemand(ctx, "/v1/players/steam?account_ids="+strings.Join(parts, ","), ttlPlayerProfile)
	if err != nil {
		return out
	}
	var rows []rawSteamProfile
	if json.Unmarshal(body, &rows) != nil {
		return out
	}
	ranks := a.rankNames(ctx)
	for _, r := range rows {
		out[r.AccountID] = r.toPublic(ranks)
	}
	return out
}

type rawSteamProfile struct {
	AccountID        int64  `json:"account_id"`
	PersonaName      string `json:"personaname"`
	ProfileURL       string `json:"profileurl"`
	MatchesLast30d   *int   `json:"matches_played_last_30d"`
	LastTeamAvgBadge *int   `json:"last_team_avg_badge"`
}

func (r rawSteamProfile) toPublic(ranks map[int]string) SteamProfile {
	p := SteamProfile{
		AccountID:   r.AccountID,
		PersonaName: r.PersonaName,
		ProfileURL:  r.ProfileURL,
	}
	if r.MatchesLast30d != nil {
		p.MatchesLast30d = *r.MatchesLast30d
	}
	if r.LastTeamAvgBadge != nil {
		p.LastTeamAvgBadge = *r.LastTeamAvgBadge
		p.RankName = FormatRankBadge(*r.LastTeamAvgBadge, ranks)
	}
	return p
}

// FetchCommunityBuilds retrieves popular community builds for heroID from /v1/builds.
func (a *APIClient) FetchCommunityBuilds(ctx context.Context, heroID int, search string, limit int) ([]CommunityBuild, error) {
	if heroID <= 0 {
		return nil, fmt.Errorf("%s", i18n.Pick("hero_id inválido", "invalid hero_id"))
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 25 {
		limit = 25
	}
	q := url.Values{}
	q.Set("hero_id", strconv.Itoa(heroID))
	q.Set("only_latest", "true")
	q.Set("sort_by", "favorites")
	q.Set("sort_direction", "desc")
	q.Set("limit", strconv.Itoa(limit))
	if s := strings.TrimSpace(search); s != "" {
		q.Set("search_name", s)
	}
	body, err := a.getOnDemand(ctx, "/v1/builds?"+q.Encode(), ttlCommunityBuilds)
	if err != nil {
		return nil, err
	}

	var raw []struct {
		NumFavorites       *int `json:"num_favorites"`
		NumWeeklyFavorites *int `json:"num_weekly_favorites"`
		HeroBuild          struct {
			HeroID          int    `json:"hero_id"`
			HeroBuildID     int    `json:"hero_build_id"`
			AuthorAccountID int64  `json:"author_account_id"`
			Name            string `json:"name"`
			Description     string `json:"description"`
			Version         int    `json:"version"`
			LastUpdated     int64  `json:"last_updated_timestamp"`
			Details         struct {
				ModCategories []struct {
					Name        string `json:"name"`
					Description string `json:"description"`
					Mods        []struct {
						AbilityID    int64  `json:"ability_id"`
						Annotation   string `json:"annotation"`
						SellPriority *int   `json:"sell_priority"`
					} `json:"mods"`
				} `json:"mod_categories"`
				AbilityOrder struct {
					CurrencyChanges []struct {
						AbilityID    int64 `json:"ability_id"`
						CurrencyType int   `json:"currency_type"`
						Delta        int   `json:"delta"`
					} `json:"currency_changes"`
				} `json:"ability_order"`
			} `json:"details"`
		} `json:"hero_build"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("deadlock-api: /v1/builds inválido: %w", err)
	}

	details, _ := a.ItemDetails()
	slotByAbility := a.heroSignatureSlotByID(heroID)
	authorIDs := make([]int64, 0, len(raw))
	for _, r := range raw {
		if r.HeroBuild.AuthorAccountID > 0 {
			authorIDs = append(authorIDs, r.HeroBuild.AuthorAccountID)
		}
	}
	authors := a.resolveSteamProfilesBatch(ctx, authorIDs)

	out := make([]CommunityBuild, 0, len(raw))
	for _, r := range raw {
		hb := r.HeroBuild
		b := CommunityBuild{
			BuildID:     hb.HeroBuildID,
			HeroID:      hb.HeroID,
			AuthorID:    hb.AuthorAccountID,
			Name:        cleanCommunityText(hb.Name),
			Description: cleanCommunityText(hb.Description),
			Version:     hb.Version,
			LastUpdated: hb.LastUpdated,
		}
		if r.NumFavorites != nil {
			b.Favorites = *r.NumFavorites
		}
		if r.NumWeeklyFavorites != nil {
			b.WeeklyFavorites = *r.NumWeeklyFavorites
		}
		if prof, ok := authors[hb.AuthorAccountID]; ok && prof.PersonaName != "" {
			b.AuthorName = prof.PersonaName
		}
		for _, cat := range hb.Details.ModCategories {
			cc := CommunityBuildCategory{
				Name:        formatBuildCategoryName(cat.Name),
				Description: cleanCommunityText(cat.Description),
				Mods:        make([]CommunityMod, 0, len(cat.Mods)),
			}
			for _, m := range cat.Mods {
				id := int(m.AbilityID)
				mod := CommunityMod{
					ItemID:     id,
					Annotation: cleanCommunityText(m.Annotation),
				}
				if m.SellPriority != nil {
					mod.SellPriority = *m.SellPriority
				}
				if info, ok := details[id]; ok {
					mod.Name = info.Name
					mod.Cost = info.Cost
					mod.Tier = info.Tier
					mod.Category = info.Category
				}
				if mod.Name == "" {
					mod.Name = fmt.Sprintf("#%d", id)
				}
				cc.Mods = append(cc.Mods, mod)
			}
			b.Categories = append(b.Categories, cc)
		}
		if len(slotByAbility) > 0 {
			seenSlot := map[rune]bool{}
			for _, ch := range hb.Details.AbilityOrder.CurrencyChanges {
				if ch.CurrencyType != 1 {
					continue
				}
				if slot, ok := slotByAbility[int(ch.AbilityID)]; ok && !seenSlot[slot] {
					seenSlot[slot] = true
					b.SkillPriority = append(b.SkillPriority, slot)
				}
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func cleanCommunityText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

func formatBuildCategoryName(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\r", ""))
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	switch lower {
	case "#citadel_herobuilds_earlygame":
		return "Early Game"
	case "#citadel_herobuilds_midgame":
		return "Mid Game"
	case "#citadel_herobuilds_lategame":
		return "Late Game"
	case "#citadel_herobuilds_situational":
		return "Situational"
	case "#citadel_herobuilds_luxury":
		return "Luxury"
	case "#citadel_herobuilds_optional":
		return "Optional"
	}
	var suffix string
	switch {
	case strings.HasPrefix(lower, "#citadel_herobuilds_"):
		suffix = s[len("#citadel_herobuilds_"):]
	case strings.HasPrefix(lower, "#citadel_"):
		suffix = s[len("#citadel_"):]
	default:
		return s
	}
	suffix = strings.ReplaceAll(suffix, "_", " ")
	runes := []rune(suffix)
	var out strings.Builder
	out.Grow(len(suffix) + 4)
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) && unicode.IsLower(runes[i-1]) {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
	}
	return strings.TrimSpace(strings.Join(strings.Fields(out.String()), " "))
}

func (a *APIClient) heroSignatureSlotByID(heroID int) map[int]rune {
	hs, err := a.heroes()
	if err != nil {
		return nil
	}
	_, _, abClass, err := a.shopItemsFull()
	if err != nil || len(abClass) == 0 {
		return nil
	}
	var target *apiHero
	for i := range hs {
		if hs[i].ID == heroID {
			target = &hs[i]
			break
		}
	}
	if target == nil {
		return nil
	}
	out := make(map[int]rune, 4)
	for idx, key := range []string{"signature1", "signature2", "signature3", "signature4"} {
		if cls := target.Items[key]; cls != "" {
			if id := abClass[cls]; id > 0 {
				out[id] = rune('1' + idx)
			}
		}
	}
	return out
}

// FetchLeaderboard retrieves regional leaderboard entries, optionally filtered by heroID.
func (a *APIClient) FetchLeaderboard(ctx context.Context, region LeaderboardRegion, heroID int) ([]LeaderboardEntry, error) {
	if region == "" {
		region = RegionNAmerica
	}
	path := fmt.Sprintf("/v1/leaderboard/%s", url.PathEscape(string(region)))
	if heroID > 0 {
		path = fmt.Sprintf("/v1/leaderboard/%s/%d", url.PathEscape(string(region)), heroID)
	}
	body, err := a.getOnDemand(ctx, path, ttlLeaderboard)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Entries []struct {
			AccountName        *string `json:"account_name"`
			PossibleAccountIDs []int64 `json:"possible_account_ids"`
			Rank               *int    `json:"rank"`
			TopHeroIDs         []int   `json:"top_hero_ids"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("deadlock-api: leaderboard inválido: %w", err)
	}

	_, _ = a.heroes()
	heroNames := a.HeroNamesByID()
	out := make([]LeaderboardEntry, 0, len(raw.Entries))
	for i, e := range raw.Entries {
		entry := LeaderboardEntry{
			Rank:               i + 1,
			PossibleAccountIDs: e.PossibleAccountIDs,
			TopHeroIDs:         e.TopHeroIDs,
		}
		if e.Rank != nil && *e.Rank > 0 {
			entry.Rank = *e.Rank
		}
		if e.AccountName != nil {
			entry.AccountName = strings.TrimSpace(*e.AccountName)
		}
		if entry.AccountName == "" {
			entry.AccountName = fmt.Sprintf("#%d", entry.Rank)
		}
		if len(e.PossibleAccountIDs) == 1 && e.PossibleAccountIDs[0] > 0 {
			entry.AccountID = e.PossibleAccountIDs[0]
		}
		for _, hid := range e.TopHeroIDs {
			name := heroNames[hid]
			if name == "" {
				name = fmt.Sprintf("#%d", hid)
			}
			entry.TopHeroNames = append(entry.TopHeroNames, name)
		}
		out = append(out, entry)
	}
	return out, nil
}

// SearchPlayers searches Steam profiles active in Deadlock.
func (a *APIClient) SearchPlayers(ctx context.Context, query string, limit int) ([]SteamProfile, error) {
	qStr := strings.TrimSpace(query)
	if qStr == "" {
		return nil, fmt.Errorf("%s", i18n.Pick("escribe un nombre o SteamID", "enter a player name or SteamID"))
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	q := url.Values{}
	q.Set("search_query", qStr)
	q.Set("limit", strconv.Itoa(limit))
	body, err := a.getOnDemand(ctx, "/v1/players/steam-search?"+q.Encode(), ttlSteamSearch)
	if err != nil {
		return nil, err
	}
	var rows []rawSteamProfile
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("deadlock-api: steam-search inválido: %w", err)
	}
	ranks := a.rankNames(ctx)
	out := make([]SteamProfile, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toPublic(ranks))
	}
	return out, nil
}

// FetchPlayerProfile loads a player's Deadlock profile using bounded concurrency
// (max 3 simultaneous requests) and graceful partial degradation on 503/504.
func (a *APIClient) FetchPlayerProfile(ctx context.Context, accountID int64) (*PlayerProfile, error) {
	if accountID <= 0 || accountID > maxSteamID3 {
		return nil, fmt.Errorf("%s", i18n.Pick("Steam Account ID inválido", "invalid Steam Account ID"))
	}
	if ctx == nil {
		ctx = context.Background()
	}

	_, _ = a.heroes()
	heroNames := a.HeroNamesByID()
	ranks := a.rankNames(ctx)

	prof := &PlayerProfile{
		AccountID:   accountID,
		PersonaName: strconv.FormatInt(accountID, 10),
	}

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		sem        = make(chan struct{}, 3)
		steamErr   error
		heroErr    error
		historyErr error
		warn       = func(label string, err error) {
			if err == nil {
				return
			}
			mu.Lock()
			if errors.Is(err, ErrAPIBusy) {
				prof.PartialWarnings = append(prof.PartialWarnings, i18n.Pickf("%s ocupado (503/504)", "%s busy (503/504)", label))
			} else {
				prof.PartialWarnings = append(prof.PartialWarnings, i18n.Pickf("%s no disponible", "%s unavailable", label))
			}
			mu.Unlock()
		}
		run = func(fn func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}
				fn()
			}()
		}
	)

	// 1. Steam profile
	run(func() {
		path := fmt.Sprintf("/v1/players/steam?account_ids=%d", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			mu.Lock()
			steamErr = err
			mu.Unlock()
			warn("Steam", err)
			return
		}
		var rows []rawSteamProfile
		if err := json.Unmarshal(body, &rows); err != nil || len(rows) == 0 {
			if err == nil {
				err = ErrNotFound
			}
			mu.Lock()
			steamErr = err
			mu.Unlock()
			warn("Steam", err)
			return
		}
		sp := rows[0].toPublic(ranks)
		mu.Lock()
		if sp.PersonaName != "" {
			prof.PersonaName = sp.PersonaName
		}
		prof.ProfileURL = sp.ProfileURL
		prof.MatchesLast30d = sp.MatchesLast30d
		if prof.Badge == 0 && sp.LastTeamAvgBadge > 0 {
			prof.Badge = sp.LastTeamAvgBadge
			prof.RankName = sp.RankName
		}
		mu.Unlock()
	})

	// 2. Rank
	run(func() {
		path := fmt.Sprintf("/v1/players/%d/rank", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			warn(i18n.Pick("Rango", "Rank"), err)
			return
		}
		var rr struct {
			Badge     *int `json:"badge"`
			LastMatch *struct {
				WinStreak *int `json:"player_rank_initial_win_streak"`
				Delta     *int `json:"player_rank_desired_progress_change"`
			} `json:"last_match"`
		}
		if json.Unmarshal(body, &rr) != nil {
			return
		}
		mu.Lock()
		if rr.Badge != nil && *rr.Badge >= 0 {
			prof.Badge = *rr.Badge
			prof.RankName = FormatRankBadge(*rr.Badge, ranks)
		}
		if rr.LastMatch != nil {
			if rr.LastMatch.WinStreak != nil {
				prof.WinStreak = *rr.LastMatch.WinStreak
			}
			if rr.LastMatch.Delta != nil {
				prof.LastRankDelta = *rr.LastMatch.Delta
			}
		}
		mu.Unlock()
	})

	// 3. Hero stats
	run(func() {
		path := fmt.Sprintf("/v1/players/hero-stats?account_ids=%d", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			mu.Lock()
			heroErr = err
			mu.Unlock()
			warn(i18n.Pick("Stats de héroes", "Hero stats"), err)
			return
		}
		var rows []struct {
			HeroID         int     `json:"hero_id"`
			MatchesPlayed  int     `json:"matches_played"`
			Wins           int     `json:"wins"`
			Kills          int     `json:"kills"`
			Deaths         int     `json:"deaths"`
			Assists        int     `json:"assists"`
			NetworthPerMin float64 `json:"networth_per_min"`
			DamagePerMin   float64 `json:"damage_per_min"`
			LastPlayed     int64   `json:"last_played"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			mu.Lock()
			heroErr = err
			mu.Unlock()
			warn(i18n.Pick("Stats de héroes", "Hero stats"), err)
			return
		}
		stats := make([]PlayerHeroStat, 0, len(rows))
		for _, r := range rows {
			if r.MatchesPlayed <= 0 {
				continue
			}
			name := heroNames[r.HeroID]
			if name == "" {
				name = fmt.Sprintf("#%d", r.HeroID)
			}
			denom := float64(max(1, r.Deaths))
			stats = append(stats, PlayerHeroStat{
				HeroID:         r.HeroID,
				HeroName:       name,
				Matches:        r.MatchesPlayed,
				Wins:           r.Wins,
				WinRate:        float64(r.Wins) / float64(r.MatchesPlayed),
				Kills:          r.Kills,
				Deaths:         r.Deaths,
				Assists:        r.Assists,
				KDA:            float64(r.Kills+r.Assists) / denom,
				NetworthPerMin: r.NetworthPerMin,
				DamagePerMin:   r.DamagePerMin,
				LastPlayed:     r.LastPlayed,
			})
		}
		sort.SliceStable(stats, func(i, j int) bool {
			if stats[i].Matches != stats[j].Matches {
				return stats[i].Matches > stats[j].Matches
			}
			return stats[i].WinRate > stats[j].WinRate
		})
		mu.Lock()
		prof.HeroStats = stats
		mu.Unlock()
	})

	// 4. Match history
	run(func() {
		path := fmt.Sprintf("/v1/players/%d/match-history", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			mu.Lock()
			historyErr = err
			mu.Unlock()
			warn(i18n.Pick("Historial", "Match history"), err)
			return
		}
		var rows []struct {
			MatchID            int64 `json:"match_id"`
			HeroID             int   `json:"hero_id"`
			StartTime          int64 `json:"start_time"`
			MatchDurationS     int   `json:"match_duration_s"`
			PlayerKills        int   `json:"player_kills"`
			PlayerDeaths       int   `json:"player_deaths"`
			PlayerAssists      int   `json:"player_assists"`
			NetWorth           int   `json:"net_worth"`
			LastHits           int   `json:"last_hits"`
			Denies             int   `json:"denies"`
			PlayerTeam         int   `json:"player_team"`
			MatchResult        int   `json:"match_result"`
			PlayerMatchOutcome *int  `json:"player_match_outcome"`
			RankedDisplayBadge *int  `json:"ranked_display_badge"`
			RankedDelta        *int  `json:"ranked_delta"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			mu.Lock()
			historyErr = err
			mu.Unlock()
			warn(i18n.Pick("Historial", "Match history"), err)
			return
		}
		matches := make([]PlayerMatch, 0, len(rows))
		for _, r := range rows {
			name := heroNames[r.HeroID]
			if name == "" {
				name = fmt.Sprintf("#%d", r.HeroID)
			}
			won := r.MatchResult == r.PlayerTeam
			if r.PlayerMatchOutcome != nil {
				won = *r.PlayerMatchOutcome == 1
			}
			pm := PlayerMatch{
				MatchID:   r.MatchID,
				HeroID:    r.HeroID,
				HeroName:  name,
				StartTime: r.StartTime,
				DurationS: r.MatchDurationS,
				Kills:     r.PlayerKills,
				Deaths:    r.PlayerDeaths,
				Assists:   r.PlayerAssists,
				NetWorth:  r.NetWorth,
				LastHits:  r.LastHits,
				Denies:    r.Denies,
				Won:       won,
			}
			if r.RankedDisplayBadge != nil && *r.RankedDisplayBadge > 0 {
				pm.Badge = *r.RankedDisplayBadge
				pm.RankName = FormatRankBadge(*r.RankedDisplayBadge, ranks)
			}
			if r.RankedDelta != nil {
				pm.RankedDelta = *r.RankedDelta
			}
			matches = append(matches, pm)
		}
		sort.SliceStable(matches, func(i, j int) bool {
			return matches[i].StartTime > matches[j].StartTime
		})
		if len(matches) > 15 {
			matches = matches[:15]
		}
		mu.Lock()
		prof.RecentMatches = matches
		mu.Unlock()
	})

	// 5. Mate stats
	run(func() {
		path := fmt.Sprintf("/v1/players/%d/mate-stats?min_matches_played=2", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			warn(i18n.Pick("Aliados", "Teammates"), err)
			return
		}
		var rows []struct {
			MateID        int64 `json:"mate_id"`
			Wins          int   `json:"wins"`
			MatchesPlayed int   `json:"matches_played"`
		}
		if json.Unmarshal(body, &rows) != nil {
			return
		}
		rels := buildRelations(rows, func(i int) (int64, int, int) {
			return rows[i].MateID, rows[i].MatchesPlayed, rows[i].Wins
		})
		mu.Lock()
		prof.TopMates = rels
		mu.Unlock()
	})

	// 6. Enemy stats
	run(func() {
		path := fmt.Sprintf("/v1/players/%d/enemy-stats?min_matches_played=2", accountID)
		body, err := a.getOnDemand(ctx, path, ttlPlayerProfile)
		if err != nil {
			warn(i18n.Pick("Rivales", "Opponents"), err)
			return
		}
		var rows []struct {
			EnemyID       int64 `json:"enemy_id"`
			Wins          int   `json:"wins"`
			MatchesPlayed int   `json:"matches_played"`
		}
		if json.Unmarshal(body, &rows) != nil {
			return
		}
		rels := buildRelations(rows, func(i int) (int64, int, int) {
			return rows[i].EnemyID, rows[i].MatchesPlayed, rows[i].Wins
		})
		mu.Lock()
		prof.TopEnemies = rels
		mu.Unlock()
	})

	wg.Wait()

	if steamErr != nil && heroErr != nil && historyErr != nil {
		return nil, heroErr
	}

	// Single batched Steam name lookup for mates + enemies.
	var relIDs []int64
	for _, r := range prof.TopMates {
		relIDs = append(relIDs, r.AccountID)
	}
	for _, r := range prof.TopEnemies {
		relIDs = append(relIDs, r.AccountID)
	}
	if len(relIDs) > 0 {
		resolved := a.resolveSteamProfilesBatch(ctx, relIDs)
		for i := range prof.TopMates {
			if sp, ok := resolved[prof.TopMates[i].AccountID]; ok && sp.PersonaName != "" {
				prof.TopMates[i].PersonaName = sp.PersonaName
			}
		}
		for i := range prof.TopEnemies {
			if sp, ok := resolved[prof.TopEnemies[i].AccountID]; ok && sp.PersonaName != "" {
				prof.TopEnemies[i].PersonaName = sp.PersonaName
			}
		}
	}
	return prof, nil
}

func buildRelations[T any](rows []T, extract func(i int) (id int64, matches, wins int)) []PlayerRelation {
	out := make([]PlayerRelation, 0, len(rows))
	for i := range rows {
		id, m, w := extract(i)
		if id <= 0 || m <= 0 {
			continue
		}
		out = append(out, PlayerRelation{
			AccountID:   id,
			PersonaName: strconv.FormatInt(id, 10),
			Matches:     m,
			Wins:        w,
			WinRate:     float64(w) / float64(m),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Matches != out[j].Matches {
			return out[i].Matches > out[j].Matches
		}
		return out[i].WinRate > out[j].WinRate
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}
