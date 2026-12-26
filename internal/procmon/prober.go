// Prober real del personaje: LoL expone la Live Client Data API en
// https://127.0.0.1:2999 mientras hay una partida en curso; fuera de
// partida el puerto está cerrado y la consulta falla al instante.
//
// Contrato real de la API de Riot (dos consultas):
//  1. GET /liveclientdata/activeplayername devuelve una cadena JSON con
//     el Riot ID del jugador activo (p. ej. "Riot Tuxedo#TXC1"), o el
//     nombre heredado en clientes antiguos.
//  2. GET /liveclientdata/playerlist devuelve el listado de jugadores
//     con rawChampionName ("game_character_displayname_MonkeyKing"),
//     championName, riotId, riotIdGameName, riotIdTagLine y summonerName.
//
// Deadlock no ofrece API local del héroe activo: no hay detección.
package procmon

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	lolLiveURL         = "https://127.0.0.1:2999"
	rawChampionPrefix  = "game_character_displayname_"
	maxLivePayloadSize = 1 << 20 // 1 MiB
)

type livePlayer struct {
	ChampionName    string `json:"championName"`
	RawChampionName string `json:"rawChampionName"`
	RiotID          string `json:"riotId"`
	RiotIDGameName  string `json:"riotIdGameName"`
	RiotIDTagLine   string `json:"riotIdTagLine"`
	SummonerName    string `json:"summonerName"`
}

// NewCharacterProber devuelve el prober real por juego. Para LoL
// consulta /liveclientdata/activeplayername y cruza el Riot ID con
// /liveclientdata/playerlist para obtener el campeón del jugador activo.
func NewCharacterProber() CharacterProber {
	return lolProberAt(lolLiveURL)
}

func lolProberAt(base string) CharacterProber {
	client := &http.Client{
		Timeout: 2 * time.Second,
		// La partida sirve HTTPS con un certificado propio de Riot;
		// como el puerto solo escucha en loopback, el riesgo es nulo y
		// la validación se salta.
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	return func(g Game) string {
		if g != LOL {
			return ""
		}
		var activeName string
		if !fetchJSON(client, base+"/liveclientdata/activeplayername", &activeName) {
			return "" // sin partida o respuesta inválida
		}
		activeName = strings.TrimSpace(activeName)
		if activeName == "" {
			return ""
		}
		var players []livePlayer
		if !fetchJSON(client, base+"/liveclientdata/playerlist", &players) {
			return ""
		}
		for _, p := range players {
			if matchesActivePlayer(activeName, p) {
				return championFromPlayer(p)
			}
		}
		return ""
	}
}

func fetchJSON(client *http.Client, url string, dst any) bool {
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxLivePayloadSize)).Decode(dst) == nil
}

func matchesActivePlayer(activeName string, p livePlayer) bool {
	if strings.TrimSpace(p.RiotID) == activeName {
		return true
	}
	if strings.TrimSpace(p.SummonerName) == activeName {
		return true
	}
	gameName := strings.TrimSpace(p.RiotIDGameName)
	tagLine := strings.TrimSpace(p.RiotIDTagLine)
	if gameName != "" && tagLine != "" && gameName+"#"+tagLine == activeName {
		return true
	}
	return gameName != "" && gameName == activeName
}

func championFromPlayer(p livePlayer) string {
	raw := strings.TrimSpace(p.RawChampionName)
	if len(raw) >= len(rawChampionPrefix) && strings.EqualFold(raw[:len(rawChampionPrefix)], rawChampionPrefix) {
		if champ := strings.TrimSpace(raw[len(rawChampionPrefix):]); champ != "" {
			return champ
		}
	}
	return strings.TrimSpace(p.ChampionName)
}
