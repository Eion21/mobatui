package lolalytics

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Eion21/mobatui/internal/cache"
	"github.com/Eion21/mobatui/internal/model"
)

func TestLoadChampionBuildsMinimalRequests(t *testing.T) {
	var tierCalls, buildCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lol/tierlist/":
			tierCalls.Add(1)
			fmt.Fprint(w, tierlistHTML("middle", [][3]any{{103, "ahri", 12000}, {64, "leesin", 9000}}))
		case "/lol/ahri/build/":
			if got := r.URL.Query().Get("lane"); got != "middle" {
				t.Errorf("unexpected lane query %q", got)
			}
			buildCalls.Add(1)
			fmt.Fprint(w, buildPageHTML())
		default:
			t.Errorf("unexpected request path %s?%s", r.URL.Path, r.URL.RawQuery)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := cache.New(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	cl := New(c).WithBase(srv.URL).WithDelay(0)
	cbs, err := cl.LoadChampionBuilds(103, "Ahri", model.RoleMiddle, nil)
	if err != nil {
		t.Fatalf("LoadChampionBuilds: %v", err)
	}
	if len(cbs) != 1 || cbs[0].ChampionKey != "Ahri" || cbs[0].Role != model.RoleMiddle {
		t.Fatalf("unexpected builds: %+v", cbs)
	}
	if tierCalls.Load() != 1 || buildCalls.Load() != 1 {
		t.Fatalf("expected 1 tierlist + 1 build request, got tier=%d build=%d",
			tierCalls.Load(), buildCalls.Load())
	}
}
