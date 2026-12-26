package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRoundtrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("MOBATUI_CONFIG", p)
	if c := Load(); c.LastGame != "" || c.SeenHint {
		t.Fatalf("config inexistente debía dar ceros: %+v", c)
	}
	want := Config{
		LastGame: "deadlock", LastChampion: "Abrams", LastRole: "ALL",
		LastTab: 1, ArtMode: 2, SortMode: 1, SeenHint: true, Lang: "en",
		Favorites:         map[string][]string{"lol": {"Ahri", "Syndra"}},
		LoLQueue:          "aram",
		LoLTier:           "diamond_plus",
		DeadlockAccountID: 399289886,
		DeadlockRegion:    "NAmerica",
	}
	if err := want.Save(); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("roundtrip:\n got %+v\nwant %+v", got, want)
	}
}

func TestFavoritesToggleAndPersistence(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("MOBATUI_CONFIG", p)

	var c Config
	// Pre-populate with duplicate to verify deduplication and sorting.
	c.Favorites = map[string][]string{"lol": {"Syndra", "Ahri", "Syndra"}}
	if !c.IsFavorite("lol", "Ahri") {
		t.Fatal("expected Ahri to be favorite")
	}
	if c.IsFavorite("deadlock", "Ahri") {
		t.Fatal("favorites must be scoped per game")
	}
	if added := c.ToggleFavorite("lol", "Lux"); !added {
		t.Fatal("expected Lux toggle to return true")
	}
	favs := c.FavoritesFor("lol")
	if !reflect.DeepEqual(favs, []string{"Ahri", "Lux", "Syndra"}) {
		t.Fatalf("unexpected sorted favorites: %v", favs)
	}
	// Mutating returned slice must not mutate Config.
	favs[0] = "Mutated"
	if !c.IsFavorite("lol", "Ahri") {
		t.Fatal("FavoritesFor must return a defensive copy")
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded := Load()
	if !reflect.DeepEqual(reloaded.FavoritesFor("lol"), []string{"Ahri", "Lux", "Syndra"}) {
		t.Fatalf("reloaded favorites mismatch: %v", reloaded.FavoritesFor("lol"))
	}
	// Removing all entries deletes map key and nils empty map.
	for _, k := range []string{"Ahri", "Lux", "Syndra"} {
		if added := reloaded.ToggleFavorite("lol", k); added {
			t.Fatalf("expected removal of %s to return false", k)
		}
	}
	if reloaded.Favorites != nil {
		t.Fatalf("expected nil Favorites map after removing all, got %#v", reloaded.Favorites)
	}
}

func TestLegacyConfigWithoutFavorites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("MOBATUI_CONFIG", p)
	if err := os.WriteFile(p, []byte(`{"last_game":"lol","last_champion":"Ahri","lang":"en"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if got.LastGame != "lol" || got.LastChampion != "Ahri" || got.Lang != "en" || got.Favorites != nil {
		t.Fatalf("unexpected legacy config load: %+v", got)
	}
}

func TestCorruptaDaCeros(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("MOBATUI_CONFIG", p)
	if err := os.WriteFile(p, []byte("{no json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c := Load(); c.LastGame != "" {
		t.Fatalf("config corrupta debía dar ceros: %+v", c)
	}
}

func TestConfigEnvFallback(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "legacy.json")
	current := filepath.Join(dir, "current.json")

	t.Setenv("MOBATUI_CONFIG", "")
	t.Setenv("BUILDS_CONFIG", legacy)
	got, err := path()
	if err != nil {
		t.Fatal(err)
	}
	if got != legacy {
		t.Fatalf("fallback BUILDS_CONFIG = %q, se esperaba %q", got, legacy)
	}

	t.Setenv("MOBATUI_CONFIG", current)
	got, err = path()
	if err != nil {
		t.Fatal(err)
	}
	if got != current {
		t.Fatalf("precedencia MOBATUI_CONFIG = %q, se esperaba %q", got, current)
	}
}
