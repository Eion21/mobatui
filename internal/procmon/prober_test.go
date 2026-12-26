package procmon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func liveTestServer(t *testing.T, activeStatus int, activeBody string, listStatus int, listBody string) *httptest.Server {
	t.Helper()
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/liveclientdata/activeplayername":
			w.WriteHeader(activeStatus)
			fmt.Fprint(w, activeBody)
		case "/liveclientdata/playerlist":
			w.WriteHeader(listStatus)
			fmt.Fprint(w, listBody)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestProberLoLLeeCampeonPorRiotID(t *testing.T) {
	srv := liveTestServer(t,
		http.StatusOK, `"Riot Tuxedo#TXC1"`,
		http.StatusOK, `[
			{"riotId":"OtroJugador#LAN","rawChampionName":"game_character_displayname_Ahri","championName":"Ahri"},
			{"riotId":"Riot Tuxedo#TXC1","rawChampionName":"game_character_displayname_MonkeyKing","championName":"Wukong"}
		]`,
	)
	defer srv.Close()

	p := lolProberAt(srv.URL)
	if got := p(LOL); got != "MonkeyKing" {
		t.Errorf("prober = %q, se esperaba %q", got, "MonkeyKing")
	}
	// Solo LoL se sondea: los otros juegos no tienen API local.
	if got := p(DEADLOCK); got != "" {
		t.Errorf("prober de Deadlock = %q, se esperaba vacío", got)
	}
}

func TestProberLoLMatchGameNameYTagLine(t *testing.T) {
	srv := liveTestServer(t,
		http.StatusOK, `"Eion#CR1"`,
		http.StatusOK, `[
			{"riotIdGameName":"Eion","riotIdTagLine":"CR1","rawChampionName":"game_character_displayname_Ahri","championName":"Ahri"}
		]`,
	)
	defer srv.Close()

	p := lolProberAt(srv.URL)
	if got := p(LOL); got != "Ahri" {
		t.Errorf("prober = %q, se esperaba %q", got, "Ahri")
	}
}

func TestProberLoLLegacySummonerYFallbackChampionName(t *testing.T) {
	srv := liveTestServer(t,
		http.StatusOK, `"InvocadorClasico"`,
		http.StatusOK, `[
			{"summonerName":"InvocadorClasico","rawChampionName":"","championName":"Lee Sin"}
		]`,
	)
	defer srv.Close()

	p := lolProberAt(srv.URL)
	if got := p(LOL); got != "Lee Sin" {
		t.Errorf("prober = %q, se esperaba %q", got, "Lee Sin")
	}
}

func TestProberLoLJugadorAusenteEnPlayerlist(t *testing.T) {
	srv := liveTestServer(t,
		http.StatusOK, `"Fantasma#000"`,
		http.StatusOK, `[{"riotId":"Otro#111","rawChampionName":"game_character_displayname_Lux","championName":"Lux"}]`,
	)
	defer srv.Close()

	p := lolProberAt(srv.URL)
	if got := p(LOL); got != "" {
		t.Errorf("prober con jugador ausente = %q, se esperaba vacío", got)
	}
}

func TestProberSinPartida(t *testing.T) {
	// Puerto cerrado: sin partida, el prober devuelve vacío sin colgarse.
	p := lolProberAt("http://127.0.0.1:1")
	if got := p(LOL); got != "" {
		t.Errorf("prober sin partida = %q, se esperaba vacío", got)
	}
}

func TestProberErroresDeRespuesta(t *testing.T) {
	cases := []struct {
		name         string
		activeStatus int
		activeBody   string
		listStatus   int
		listBody     string
	}{
		{"activeplayername 500", http.StatusInternalServerError, "", http.StatusOK, `[]`},
		{"activeplayername JSON objeto antiguo", http.StatusOK, `{"activePlayerName":"Ahri"}`, http.StatusOK, `[]`},
		{"activeplayername cadena vacia", http.StatusOK, `""`, http.StatusOK, `[]`},
		{"playerlist 500", http.StatusOK, `"A#B"`, http.StatusInternalServerError, ""},
		{"playerlist JSON invalido", http.StatusOK, `"A#B"`, http.StatusOK, `{roto`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := liveTestServer(t, tc.activeStatus, tc.activeBody, tc.listStatus, tc.listBody)
			defer srv.Close()
			if got := lolProberAt(srv.URL)(LOL); got != "" {
				t.Errorf("prober = %q, se esperaba vacío", got)
			}
		})
	}
}
