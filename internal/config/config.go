// Package config persiste las preferencias de la app (último juego,
// héroe, rol y pestaña, modo de retrato, orden de la lista y la pista
// inicial) en un JSON pequeño dentro de os.UserConfigDir().
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Config es el estado que sobrevive entre ejecuciones.
type Config struct {
	LastGame     string `json:"last_game"`     // "lol" | "deadlock"
	LastChampion string `json:"last_champion"` // clave ("Ahri", "Abrams")
	LastRole     string `json:"last_role"`     // rol activo en el detalle
	LastTab      int    `json:"last_tab"`      // pestaña activa
	ArtMode      int    `json:"art_mode"`      // retrato: mini/ascii/mono
	SortMode     int    `json:"sort_mode"`     // lista: WR/partidas/nombre
	SeenHint     bool   `json:"seen_hint"`     // ya vio la pista inicial
	MonitorOff   bool   `json:"monitor_off"`   // detector de juego desactivado
	// UpdateCheckOff desactiva la comprobación de nuevas versiones en
	// GitHub. Por defecto está activa (false).
	UpdateCheckOff bool `json:"update_check_off"`
	// Lang fija el idioma de la interfaz ("en", "es" o "auto").
	Lang string `json:"lang,omitempty"`
	// Favorites stores per-game favorite champion/hero keys.
	Favorites map[string][]string `json:"favorites,omitempty"`
	// LoLQueue persists the active LoL queue ("ranked" | "aram").
	LoLQueue string `json:"lol_queue,omitempty"`
	// LoLTier persists the active LoL Elo bracket (e.g. "diamond_plus").
	LoLTier string `json:"lol_tier,omitempty"`
	// DeadlockAccountID persists the user's saved SteamID3 for Deadlock profile lookup.
	DeadlockAccountID int64 `json:"deadlock_account_id,omitempty"`
	// DeadlockRegion persists the preferred Deadlock leaderboard region (e.g. "NAmerica").
	DeadlockRegion string `json:"deadlock_region,omitempty"`
}

// IsFavorite reports whether key is marked as a favorite for game.
func (c Config) IsFavorite(game, key string) bool {
	if game == "" || key == "" || len(c.Favorites) == 0 {
		return false
	}
	for _, k := range c.Favorites[game] {
		if k == key {
			return true
		}
	}
	return false
}

// FavoritesFor returns a copy of the favorite keys configured for game.
func (c Config) FavoritesFor(game string) []string {
	if game == "" || len(c.Favorites) == 0 {
		return nil
	}
	src := c.Favorites[game]
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// ToggleFavorite adds or removes key from game's favorites, keeping the slice
// sorted and deduplicated. Returns true when key is favorited after the toggle.
func (c *Config) ToggleFavorite(game, key string) bool {
	if game == "" || key == "" {
		return false
	}
	if c.Favorites == nil {
		c.Favorites = map[string][]string{}
	}
	seen := map[string]bool{}
	found := false
	for _, k := range c.Favorites[game] {
		if k == "" {
			continue
		}
		if k == key {
			found = true
			continue
		}
		seen[k] = true
	}
	if !found {
		seen[key] = true
	}
	if len(seen) == 0 {
		delete(c.Favorites, game)
		if len(c.Favorites) == 0 {
			c.Favorites = nil
		}
		return false
	}
	next := make([]string, 0, len(seen))
	for k := range seen {
		next = append(next, k)
	}
	sort.Strings(next)
	c.Favorites[game] = next
	return !found
}

// path devuelve la ruta del archivo de configuración. MOBATUI_CONFIG
// la sustituye; BUILDS_CONFIG se mantiene como respaldo por
// compatibilidad (tests y scripts antiguos).
func path() (string, error) {
	if p := os.Getenv("MOBATUI_CONFIG"); p != "" {
		return p, nil
	}
	if p := os.Getenv("BUILDS_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mobatui", "config.json"), nil
}

// Load lee la configuración; si no existe o está corrupta devuelve
// los ceros sin fallar: las preferencias son optativas.
func Load() Config {
	p, err := path()
	if err != nil {
		return Config{}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Config{}
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}
	}
	return c
}

// Save escribe la configuración de forma atómica (tmp + rename).
func (c Config) Save() error {
	p, err := path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
