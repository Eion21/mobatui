package deadlock

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Eion21/mobatui/internal/cache"
)

func TestLoadHeroBuildsFiltersRequests(t *testing.T) {
	var mu sync.Mutex
	var itemQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/assets/client-versions":
			fmt.Fprint(w, `[6512]`)
		case "/v1/assets/heroes":
			fmt.Fprint(w, `[
				{"id":6,"name":"Abrams","player_selectable":true,"description":{"role":"Brawler"}},
				{"id":13,"name":"Haze","player_selectable":true,"description":{"role":"Assassin"}}
			]`)
		case "/v1/assets/items":
			fmt.Fprint(w, `[
				{"id":7409189,"name":"Melee Charge","type":"upgrade","cost":1600},
				{"id":2824119765,"name":"Shoulder Charge","type":"ability","hero":6},
				{"id":715762406,"name":"Infernal Resilience","type":"ability","hero":6},
				{"id":509856396,"name":"Seismic Impact","type":"ability","hero":6},
				{"id":4072270083,"name":"Siphon Life","type":"ability","hero":6}
			]`)
		case "/v1/analytics/hero-stats":
			if r.URL.Query().Get("bucket") == "start_time_month" {
				fmt.Fprint(w, `[]`)
				return
			}
			fmt.Fprint(w, `[{"hero_id":6,"wins":49300,"matches":98400},{"hero_id":13,"wins":51000,"matches":100000}]`)
		case "/v1/analytics/hero-counter-stats", "/v1/analytics/hero-synergy-stats":
			fmt.Fprint(w, `[]`)
		case "/v1/analytics/item-stats":
			hid := r.URL.Query().Get("hero_id")
			mu.Lock()
			itemQueries = append(itemQueries, hid)
			mu.Unlock()
			fmt.Fprint(w, `[{"item_id":7409189,"wins":5300,"matches":10200}]`)
		case "/v1/analytics/ability-order-stats":
			fmt.Fprint(w, `[{"abilities":[4072270083,2824119765,4072270083,509856396,4072270083,715762406,4072270083,2824119765,509856396,2824119765,715762406,2824119765,509856396,509856396,715762406],"wins":2260,"matches":4200}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := cache.New(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(c, filepath.Join("..", "..", "testdata", "deadlock")).WithAPIBase(srv.URL)
	cbs, err := api.LoadHeroBuilds([]int{6})
	if err != nil {
		t.Fatalf("LoadHeroBuilds: %v", err)
	}
	if len(cbs) != 1 || cbs[0].ChampionID != 6 {
		t.Fatalf("unexpected builds: %+v", cbs)
	}
	if strings.Join(itemQueries, ",") != "6" {
		t.Fatalf("expected item-stats only for hero 6, got %v", itemQueries)
	}
}
