package procmon

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/model"
)

const maxAllGameDataSize = 2 << 20 // 2 MiB

// LiveScore holds a player's K/D/A, creep score, and vision score in a live LoL match.
type LiveScore struct {
	Kills      int     `json:"kills"`
	Deaths     int     `json:"deaths"`
	Assists    int     `json:"assists"`
	CreepScore int     `json:"creep_score"`
	WardScore  float64 `json:"ward_score"`
}

// LiveItem describes an item slot returned by Riot's Live Client Data API.
type LiveItem struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
	Price      int    `json:"price"`
	Slot       int    `json:"slot"`
	Consumable bool   `json:"consumable"`
}

// LivePlayer represents a participant in a live League of Legends match.
type LivePlayer struct {
	ChampionKey  string     `json:"champion_key"`
	ChampionName string     `json:"champion_name"`
	RiotID       string     `json:"riot_id,omitempty"`
	Team         string     `json:"team"`
	Position     string     `json:"position,omitempty"`
	Level        int        `json:"level"`
	IsDead       bool       `json:"is_dead,omitempty"`
	Scores       LiveScore  `json:"scores"`
	Items        []LiveItem `json:"items,omitempty"`
}

// LiveSnapshot captures public match state from /liveclientdata/allgamedata.
type LiveSnapshot struct {
	GameMode    string       `json:"game_mode"`
	GameTime    float64      `json:"game_time"`
	MapNumber   int          `json:"map_number"`
	Active      LivePlayer   `json:"active"`
	CurrentGold float64      `json:"current_gold"`
	Allies      []LivePlayer `json:"allies,omitempty"`
	Enemies     []LivePlayer `json:"enemies,omitempty"`
	FetchedAt   time.Time    `json:"fetched_at"`
}

// IsARAM reports whether the active match is played on Howling Abyss / ARAM.
func (s *LiveSnapshot) IsARAM() bool {
	if s == nil {
		return false
	}
	return strings.EqualFold(s.GameMode, "ARAM") ||
		strings.EqualFold(s.GameMode, "KIWI") ||
		s.MapNumber == 12
}

// ActiveRole normalizes the active player's Riot position into a model.Role.
func (s *LiveSnapshot) ActiveRole() model.Role {
	if s == nil {
		return ""
	}
	return normalizeLivePosition(s.Active.Position)
}

// EnemyForRole returns the first opposing player whose position matches r, or nil.
func (s *LiveSnapshot) EnemyForRole(r model.Role) *LivePlayer {
	if s == nil || r == "" {
		return nil
	}
	for i := range s.Enemies {
		if normalizeLivePosition(s.Enemies[i].Position) == r {
			return &s.Enemies[i]
		}
	}
	return nil
}

// OwnedItemIDs returns a multiset of non-consumable item IDs currently held by
// the active player. Counts <= 0 default to 1.
func (s *LiveSnapshot) OwnedItemIDs() map[int]int {
	out := make(map[int]int)
	if s == nil {
		return out
	}
	for _, it := range s.Active.Items {
		if it.ID <= 0 || it.Consumable {
			continue
		}
		cnt := it.Count
		if cnt <= 0 {
			cnt = 1
		}
		out[it.ID] += cnt
	}
	return out
}

func normalizeLivePosition(pos string) model.Role {
	switch strings.ToUpper(strings.TrimSpace(pos)) {
	case "TOP":
		return model.RoleTop
	case "JUNGLE":
		return model.RoleJungle
	case "MIDDLE", "MID":
		return model.RoleMiddle
	case "BOTTOM", "BOT":
		return model.RoleBottom
	case "UTILITY", "SUPPORT":
		return model.RoleSupport
	default:
		return ""
	}
}

// LiveClient fetches live match snapshots from Riot's local Live Client Data API.
type LiveClient struct {
	base string
	http *http.Client
}

// NewLiveClient targets the official loopback Live Client Data API on port 2999.
func NewLiveClient() *LiveClient {
	return NewLiveClientAt(lolLiveURL)
}

// NewLiveClientAt targets a custom base URL (used in unit tests).
func NewLiveClientAt(base string) *LiveClient {
	return &LiveClient{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{
			Timeout: 2 * time.Second,
			// Riot serves HTTPS on loopback with a self-signed certificate.
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

type rawAllGameData struct {
	ActivePlayer struct {
		CurrentGold    float64 `json:"currentGold"`
		Level          int     `json:"level"`
		RiotID         string  `json:"riotId"`
		RiotIDGameName string  `json:"riotIdGameName"`
		RiotIDTagLine  string  `json:"riotIdTagLine"`
		SummonerName   string  `json:"summonerName"`
	} `json:"activePlayer"`
	AllPlayers []rawLiveAllPlayer `json:"allPlayers"`
	GameData   struct {
		GameMode  string  `json:"gameMode"`
		GameTime  float64 `json:"gameTime"`
		MapNumber int     `json:"mapNumber"`
	} `json:"gameData"`
}

type rawLiveAllPlayer struct {
	ChampionName    string `json:"championName"`
	RawChampionName string `json:"rawChampionName"`
	RiotID          string `json:"riotId"`
	RiotIDGameName  string `json:"riotIdGameName"`
	RiotIDTagLine   string `json:"riotIdTagLine"`
	SummonerName    string `json:"summonerName"`
	Team            string `json:"team"`
	Position        string `json:"position"`
	Level           int    `json:"level"`
	IsDead          bool   `json:"isDead"`
	Scores          struct {
		Kills      int     `json:"kills"`
		Deaths     int     `json:"deaths"`
		Assists    int     `json:"assists"`
		CreepScore int     `json:"creepScore"`
		WardScore  float64 `json:"wardScore"`
	} `json:"scores"`
	Items []struct {
		ItemID      int    `json:"itemID"`
		DisplayName string `json:"displayName"`
		Count       int    `json:"count"`
		Price       int    `json:"price"`
		Slot        int    `json:"slot"`
		Consumable  bool   `json:"consumable"`
	} `json:"items"`
}

// FetchSnapshot queries /liveclientdata/allgamedata and returns the active match snapshot.
func (c *LiveClient) FetchSnapshot(ctx context.Context) (*LiveSnapshot, error) {
	if c == nil || c.http == nil {
		return nil, fmt.Errorf("%s", i18n.Pick("cliente en vivo no inicializado", "live client not initialized"))
	}
	if ctx == nil {
		ctx = context.Background()
	}
	url := c.base + "/liveclientdata/allgamedata"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s", i18n.Pick(
			"sin partida activa de LoL en 127.0.0.1:2999",
			"no active LoL match detected on 127.0.0.1:2999",
		))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", i18n.Pickf(
			"la Live Client Data API respondió HTTP %d",
			"Live Client Data API returned HTTP %d",
			resp.StatusCode,
		))
	}
	var raw rawAllGameData
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAllGameDataSize)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.Pick(
			"respuesta inválida de Live Client Data API",
			"invalid Live Client Data API response",
		), err)
	}

	activeName := strings.TrimSpace(raw.ActivePlayer.RiotID)
	if activeName == "" {
		gn := strings.TrimSpace(raw.ActivePlayer.RiotIDGameName)
		tl := strings.TrimSpace(raw.ActivePlayer.RiotIDTagLine)
		if gn != "" && tl != "" {
			activeName = gn + "#" + tl
		} else if sn := strings.TrimSpace(raw.ActivePlayer.SummonerName); sn != "" {
			activeName = sn
		} else {
			activeName = gn
		}
	}
	if activeName == "" {
		return nil, fmt.Errorf("%s", i18n.Pick(
			"jugador activo no disponible (¿modo espectador o pantalla de carga?)",
			"active player unavailable (spectator mode or loading screen?)",
		))
	}

	activeIdx := -1
	for i, rp := range raw.AllPlayers {
		lp := livePlayer{
			ChampionName:    rp.ChampionName,
			RawChampionName: rp.RawChampionName,
			RiotID:          rp.RiotID,
			RiotIDGameName:  rp.RiotIDGameName,
			RiotIDTagLine:   rp.RiotIDTagLine,
			SummonerName:    rp.SummonerName,
		}
		if matchesActivePlayer(activeName, lp) {
			activeIdx = i
			break
		}
	}
	if activeIdx < 0 {
		return nil, fmt.Errorf("%s", i18n.Pick(
			"no se encontró al jugador activo en la lista de la partida",
			"active player not found in match player list",
		))
	}

	toPlayer := func(rp rawLiveAllPlayer) LivePlayer {
		key := championFromPlayer(livePlayer{
			ChampionName:    rp.ChampionName,
			RawChampionName: rp.RawChampionName,
		})
		name := strings.TrimSpace(rp.ChampionName)
		if name == "" {
			name = key
		}
		riotID := strings.TrimSpace(rp.RiotID)
		if riotID == "" {
			gn := strings.TrimSpace(rp.RiotIDGameName)
			tl := strings.TrimSpace(rp.RiotIDTagLine)
			if gn != "" && tl != "" {
				riotID = gn + "#" + tl
			} else {
				riotID = strings.TrimSpace(rp.SummonerName)
			}
		}
		items := make([]LiveItem, 0, len(rp.Items))
		for _, it := range rp.Items {
			items = append(items, LiveItem{
				ID:         it.ItemID,
				Name:       it.DisplayName,
				Count:      it.Count,
				Price:      it.Price,
				Slot:       it.Slot,
				Consumable: it.Consumable,
			})
		}
		return LivePlayer{
			ChampionKey:  key,
			ChampionName: name,
			RiotID:       riotID,
			Team:         strings.TrimSpace(rp.Team),
			Position:     strings.TrimSpace(rp.Position),
			Level:        rp.Level,
			IsDead:       rp.IsDead,
			Scores: LiveScore{
				Kills:      rp.Scores.Kills,
				Deaths:     rp.Scores.Deaths,
				Assists:    rp.Scores.Assists,
				CreepScore: rp.Scores.CreepScore,
				WardScore:  rp.Scores.WardScore,
			},
			Items: items,
		}
	}

	active := toPlayer(raw.AllPlayers[activeIdx])
	if raw.ActivePlayer.Level > active.Level {
		active.Level = raw.ActivePlayer.Level
	}
	snap := &LiveSnapshot{
		GameMode:    strings.TrimSpace(raw.GameData.GameMode),
		GameTime:    raw.GameData.GameTime,
		MapNumber:   raw.GameData.MapNumber,
		Active:      active,
		CurrentGold: raw.ActivePlayer.CurrentGold,
		FetchedAt:   time.Now(),
	}
	for i, rp := range raw.AllPlayers {
		if i == activeIdx {
			continue
		}
		p := toPlayer(rp)
		if active.Team != "" && strings.EqualFold(p.Team, active.Team) {
			snap.Allies = append(snap.Allies, p)
		} else {
			snap.Enemies = append(snap.Enemies, p)
		}
	}
	return snap, nil
}
