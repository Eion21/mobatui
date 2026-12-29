package deadlock

import (
	"os"
	"reflect"
	"testing"

	"github.com/Eion21/mobatui/internal/cache"
)

func TestDecodeHeroesResponseCatalogShapes(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []apiHero
	}{
		{
			name: "endpoint array",
			body: `[{"id":6,"name":"Abrams","player_selectable":true,"description":{"role":"Brawler"}}]`,
			want: []apiHero{{
				ID:               6,
				Name:             "Abrams",
				PlayerSelectable: true,
				Description: struct {
					Role string `json:"role"`
				}{Role: "Brawler"},
			}},
		},
		{
			name: "fixture data object with string ids",
			body: `{"data":{"GreyTalon":{"id":"4","name":"Grey Talon","title":"Marksman"},"Abrams":{"id":"1","name":"Abrams","title":""}}}`,
			want: []apiHero{
				{
					ID:               1,
					Name:             "Abrams",
					PlayerSelectable: true,
					fixtureKey:       "Abrams",
				},
				{
					ID:               4,
					Name:             "Grey Talon",
					PlayerSelectable: true,
					Description: struct {
						Role string `json:"role"`
					}{Role: "Marksman"},
					fixtureKey: "GreyTalon",
				},
			},
		},
		{
			name: "fixture data object with numeric id and default name",
			body: `{"data":{"Bebop":{"id":2}}}`,
			want: []apiHero{
				{
					ID:               2,
					Name:             "Bebop",
					PlayerSelectable: true,
					fixtureKey:       "Bebop",
				},
			},
		},
		{
			name: "data object respects explicit player_selectable",
			body: `{"data":{"A":{"id":"1","name":"A","player_selectable":true},"B":{"id":"2","name":"B","player_selectable":false}}}`,
			want: []apiHero{
				{ID: 1, Name: "A", PlayerSelectable: true, fixtureKey: "A"},
				{ID: 2, Name: "B", PlayerSelectable: false, fixtureKey: "B"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []apiHero
			if err := decodeHeroesResponse([]byte(tt.body), &got); err != nil {
				t.Fatalf("decodeHeroesResponse: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("heroes =\n got=%#v\nwant=%#v", got, tt.want)
			}
		})
	}
}

func TestDecodeHeroesResponseRejectsDegenerateBodies(t *testing.T) {
	invalid := map[string]string{
		"null":           `null`,
		"string":         `"texto"`,
		"number":         `0`,
		"object no data": `{"unexpected":true}`,
		"data null":      `{"data":null}`,
		"truncated":      `[{"id":1`,
		"duplicate ids":  `{"data":{"A":{"id":"1","name":"A"},"B":{"id":1,"name":"B"}}}`,
		"non-numeric id": `{"data":{"A":{"id":"abc","name":"A"}}}`,
		"zero id":        `{"data":{"A":{"id":"0","name":"A"}}}`,
		"negative id":    `{"data":{"A":{"id":-3,"name":"A"}}}`,
		"missing id":     `{"data":{"A":{"name":"A"}}}`,
	}
	for name, body := range invalid {
		t.Run("rejects "+name, func(t *testing.T) {
			var heroes []apiHero
			if err := decodeHeroesResponse([]byte(body), &heroes); err == nil {
				t.Fatalf("%q should fail, got %#v", body, heroes)
			}
		})
	}

	for _, body := range []string{`[]`, " [ ]\n", `{"data":{}}`} {
		var heroes []apiHero
		if err := decodeHeroesResponse([]byte(body), &heroes); err != nil {
			t.Fatalf("%q is a valid empty hero catalog: %v", body, err)
		}
		if len(heroes) != 0 {
			t.Fatalf("%q expected 0 heroes, got %d", body, len(heroes))
		}
	}
}

func TestDecodeHeroesResponseLocalFixture(t *testing.T) {
	body, err := os.ReadFile("../../testdata/deadlock/heroes.json")
	if err != nil {
		t.Fatal(err)
	}
	var heroes []apiHero
	if err := decodeHeroesResponse(body, &heroes); err != nil {
		t.Fatalf("local fixture: %v", err)
	}
	if len(heroes) != 14 {
		t.Fatalf("heroes = %d, want 14", len(heroes))
	}
	if heroes[0].ID != 1 || heroes[len(heroes)-1].ID != 14 {
		t.Fatalf("ids = %d..%d, want 1..14", heroes[0].ID, heroes[len(heroes)-1].ID)
	}
	var foundGrey bool
	for _, h := range heroes {
		if !h.PlayerSelectable {
			t.Fatalf("hero %#v should default to PlayerSelectable=true", h)
		}
		if h.fixtureKey == "GreyTalon" {
			foundGrey = true
			if h.Name != "Grey Talon" {
				t.Fatalf("GreyTalon name = %q, want Grey Talon", h.Name)
			}
		}
	}
	if !foundGrey {
		t.Fatal("GreyTalon not found in local fixture")
	}
}

func TestAPIClientOfflineHeroesAndIconFallback(t *testing.T) {
	c, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.Offline = true
	api := NewAPI(c, "../../testdata/deadlock")

	heroes, err := api.Heroes()
	if err != nil {
		t.Fatalf("Heroes offline: %v", err)
	}
	if len(heroes) != 14 {
		t.Fatalf("len(Heroes()) = %d, want 14", len(heroes))
	}
	grey, ok := heroes["GreyTalon"]
	if !ok || grey.Name != "Grey Talon" || grey.ID != 4 {
		t.Fatalf("heroes[GreyTalon] = (%#v, %v)", grey, ok)
	}

	byID := api.HeroNamesByID()
	if len(byID) != 14 || byID[4] != "Grey Talon" {
		t.Fatalf("HeroNamesByID() unexpected: len=%d id4=%q", len(byID), byID[4])
	}

	for _, name := range []string{"GreyTalon", "Grey Talon"} {
		data, err := api.ChampionIcon(name)
		if err != nil || len(data) == 0 {
			t.Fatalf("ChampionIcon(%q) = (len=%d, err=%v), want PNG bytes", name, len(data), err)
		}
	}
}
