package procmon

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Eion21/mobatui/internal/model"
)

func liveAllGameServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/liveclientdata/allgamedata" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
}

func TestLiveClientFetchSnapshotClassic(t *testing.T) {
	payload := `{
		"activePlayer": {
			"currentGold": 1250.5,
			"level": 11,
			"riotId": "Eion#CR1",
			"riotIdGameName": "Eion",
			"riotIdTagLine": "CR1"
		},
		"allPlayers": [
			{
				"championName": "Wukong",
				"rawChampionName": "game_character_displayname_MonkeyKing",
				"riotId": "Eion#CR1",
				"team": "ORDER",
				"position": "UTILITY",
				"level": 10,
				"isDead": false,
				"scores": {"kills": 4, "deaths": 1, "assists": 7, "creepScore": 112, "wardScore": 24.5},
				"items": [
					{"itemID": 3802, "displayName": "Lost Chapter", "count": 0, "price": 1200, "slot": 0, "consumable": false},
					{"itemID": 2003, "displayName": "Health Potion", "count": 2, "price": 50, "slot": 1, "consumable": true},
					{"itemID": 1052, "displayName": "Amplifying Tome", "count": 2, "price": 400, "slot": 2, "consumable": false}
				]
			},
			{
				"championName": "Ahri",
				"rawChampionName": "game_character_displayname_Ahri",
				"riotId": "Ally#001",
				"team": "ORDER",
				"position": "MIDDLE",
				"level": 11,
				"scores": {"kills": 3, "deaths": 2, "assists": 3, "creepScore": 130}
			},
			{
				"championName": "Lux",
				"rawChampionName": "game_character_displayname_Lux",
				"riotId": "Enemy#002",
				"team": "CHAOS",
				"position": "SUPPORT",
				"level": 9,
				"isDead": true,
				"scores": {"kills": 1, "deaths": 4, "assists": 2, "creepScore": 28}
			}
		],
		"gameData": {"gameMode": "CLASSIC", "gameTime": 872.4, "mapNumber": 11}
	}`
	srv := liveAllGameServer(t, http.StatusOK, payload)
	defer srv.Close()

	snap, err := NewLiveClientAt(srv.URL).FetchSnapshot(context.Background())
	if err != nil {
		t.Fatalf("FetchSnapshot: %v", err)
	}
	if snap.IsARAM() {
		t.Fatal("CLASSIC SR match must not report IsARAM() == true")
	}
	if snap.Active.ChampionKey != "MonkeyKing" || snap.Active.ChampionName != "Wukong" {
		t.Fatalf("unexpected active champ: key=%q name=%q", snap.Active.ChampionKey, snap.Active.ChampionName)
	}
	if snap.Active.Level != 11 || snap.CurrentGold != 1250.5 {
		t.Fatalf("unexpected active level/gold: lv=%d gold=%v", snap.Active.Level, snap.CurrentGold)
	}
	if snap.ActiveRole() != model.RoleSupport {
		t.Fatalf("UTILITY should map to SUPPORT, got %q", snap.ActiveRole())
	}
	if snap.Active.Scores.Kills != 4 || snap.Active.Scores.CreepScore != 112 {
		t.Fatalf("unexpected scores: %+v", snap.Active.Scores)
	}
	if len(snap.Allies) != 1 || len(snap.Enemies) != 1 {
		t.Fatalf("expected 1 ally and 1 enemy, got allies=%d enemies=%d", len(snap.Allies), len(snap.Enemies))
	}
	enemySup := snap.EnemyForRole(model.RoleSupport)
	if enemySup == nil || enemySup.ChampionKey != "Lux" || !enemySup.IsDead {
		t.Fatalf("unexpected enemy support: %+v", enemySup)
	}
	owned := snap.OwnedItemIDs()
	if owned[3802] != 1 || owned[1052] != 2 || owned[2003] != 0 {
		t.Fatalf("unexpected owned item multiset: %+v", owned)
	}
}

func TestLiveClientFetchSnapshotARAMAndErrors(t *testing.T) {
	aramPayload := `{
		"activePlayer": {"currentGold": 1400, "level": 3, "riotIdGameName": "Player", "riotIdTagLine": "NA1"},
		"allPlayers": [
			{"championName": "Ahri", "rawChampionName": "game_character_displayname_Ahri", "riotIdGameName": "Player", "riotIdTagLine": "NA1", "team": "ORDER", "position": "", "level": 3}
		],
		"gameData": {"gameMode": "ARAM", "gameTime": 42, "mapNumber": 12}
	}`
	srv := liveAllGameServer(t, http.StatusOK, aramPayload)
	defer srv.Close()

	snap, err := NewLiveClientAt(srv.URL).FetchSnapshot(context.Background())
	if err != nil {
		t.Fatalf("ARAM FetchSnapshot: %v", err)
	}
	if !snap.IsARAM() || snap.ActiveRole() != "" {
		t.Fatalf("expected ARAM with empty role, isARAM=%v role=%q", snap.IsARAM(), snap.ActiveRole())
	}

	// Closed port fails cleanly without hanging.
	if _, err := NewLiveClientAt("http://127.0.0.1:1").FetchSnapshot(context.Background()); err == nil {
		t.Error("expected error on closed port")
	}

	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"http 500", http.StatusInternalServerError, ""},
		{"invalid json", http.StatusOK, "{broken"},
		{"empty active player", http.StatusOK, `{"activePlayer":{},"allPlayers":[]}`},
		{"active player missing", http.StatusOK, `{"activePlayer":{"riotId":"Ghost#0"},"allPlayers":[{"riotId":"Other#1"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			es := liveAllGameServer(t, tc.status, tc.body)
			defer es.Close()
			if _, err := NewLiveClientAt(es.URL).FetchSnapshot(context.Background()); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}
