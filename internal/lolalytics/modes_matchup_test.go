package lolalytics

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Eion21/mobatui/internal/cache"
	"github.com/Eion21/mobatui/internal/model"
)

func aramTierlistHTML(rows [][2]any) string {
	b := &qwikBuilder{}
	var rowObjs []any
	for _, r := range rows {
		cid := r[0].(int)
		games := r[1].(int)
		gamesRef := b.add(games)
		wrRef := b.add(52.5)
		// Real Lolalytics ARAM tierlist rows omit "lane".
		rowJSON := fmt.Sprintf(`{"wr":%q,"games":%q}`, wrRef, gamesRef)
		rowRef := b.add(rawJSON(rowJSON))
		cidRef := b.add(cid)
		rowObjs = append(rowObjs, rawJSON(fmt.Sprintf(`{"$$nav":"0","cid":%q,"row":%q,"$$fields":"0","placeholder":"x"}`, cidRef, rowRef)))
	}
	paths := map[string]string{"103": "ahri", "157": "yasuo", "64": "leesin"}
	b.add(rawJSON(`{"champPath":` + refMapJSON(b, paths) + `,"patch":"16.24"}`))
	var sb strings.Builder
	sb.WriteString(`<html><script type="qwik/json">{"objs":[`)
	for _, o := range b.objs {
		sb.WriteString(mustJSON(o))
		sb.WriteByte(',')
	}
	for _, o := range rowObjs {
		sb.WriteString(mustJSON(o))
		sb.WriteByte(',')
	}
	sb.WriteString(`"fin"]}</script></html>`)
	return sb.String()
}

func customBuildHTML(games int, wr float64, buildSpells func(*qwikBuilder) []any, headerExtra string) string {
	b := &qwikBuilder{}
	popRows := []any{itemRowAt(b, 6653, 53.5, max(10, games/2), 20)}
	popRef := b.add(popRows)
	itemsRef := b.add([]any{itemRowAt(b, 6653, 53.5, max(10, games/2), 20)})
	bootsRef := b.add([]any{itemRowAt(b, 3020, 52.0, max(10, games/2), 12)})
	emptyRef := b.add([]any{})
	spellsRef := b.add(buildSpells(b))

	hdrJSON := fmt.Sprintf(`{"patch":%q,"wr":%q,"lane":%q%s}`, b.add("16.24"), b.add(wr), b.add("middle"), headerExtra)
	hdrRef := b.add(rawJSON(hdrJSON))
	nRef := b.add(games)
	mainObj := rawJSON(fmt.Sprintf(
		`{"header":%q,"item":%q,"popularItem":%q,"boots":%q,"item1":%q,"item2":%q,"item3":%q,"item4":%q,"item5":%q,"builtBootSet3":%q,"spells":%q,"startItem":%q,"skillOrder":%q,"n":%q}`,
		hdrRef, itemsRef, popRef, bootsRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, spellsRef, emptyRef, emptyRef, nRef,
	))
	b.add(mainObj)
	var sb strings.Builder
	sb.WriteString(`<html><script type="qwik/json">{"objs":[`)
	for _, o := range b.objs {
		sb.WriteString(mustJSON(o))
		sb.WriteByte(',')
	}
	sb.WriteString(`"fin"]}</script></html>`)
	return sb.String()
}

func TestURLBuildersDefaultAndCustom(t *testing.T) {
	base := "https://lolalytics.com"
	if got := tierlistURL(base, "middle", QueryOptions{}); got != base+"/lol/tierlist/?lane=middle" {
		t.Errorf("default tierlist URL = %q", got)
	}
	if got := tierlistURL(base, "middle", QueryOptions{Tier: model.TierEmeraldPlus}); got != base+"/lol/tierlist/?lane=middle" {
		t.Errorf("emerald+ should omit tier param, got %q", got)
	}
	if got := tierlistURL(base, "middle", QueryOptions{Tier: model.TierDiamondPlus}); got != base+"/lol/tierlist/?lane=middle&tier=diamond_plus" {
		t.Errorf("diamond+ tierlist URL = %q", got)
	}
	if got := tierlistURL(base, "middle", QueryOptions{Queue: model.QueueARAM, Tier: model.TierEmeraldPlus}); got != base+"/lol/tierlist/aram/" {
		t.Errorf("ARAM default tierlist URL = %q", got)
	}
	if got := tierlistURL(base, "", QueryOptions{Queue: model.QueueARAM, Tier: model.TierDiamondPlus}); got != base+"/lol/tierlist/aram/?tier=diamond_plus" {
		t.Errorf("ARAM dia+ tierlist URL = %q", got)
	}
	if got := buildPageURL(base, "ahri", "middle", QueryOptions{Queue: model.QueueARAM}); got != base+"/lol/ahri/aram/build/" {
		t.Errorf("ARAM build URL = %q", got)
	}
	if got := matchupPageURL(base, "ahri", "yasuo", "middle", "middle", model.TierDiamondPlus); got != base+"/lol/ahri/vs/yasuo/build/?lane=middle&tier=diamond_plus&vslane=middle" {
		t.Errorf("matchup URL = %q", got)
	}
}

func TestSpellsTableUnderscoreAndLegacyFormats(t *testing.T) {
	html := customBuildHTML(9000, 52.8, func(b *qwikBuilder) []any {
		return []any{
			rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add("4_32"), b.add(52.5), b.add(55.0), b.add(5000))),
			rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add("4_14"), b.add(54.0), b.add(20.0), b.add(1800))),
			rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add(414), b.add(51.0), b.add(10.0), b.add(900))),
			rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add("114"), b.add(50.0), b.add(5.0), b.add(400))),
		}
	}, "")
	q, err := parseQwik([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	got := q.spellsTable(q.mainData()["spells"])
	want := [][2]int{{4, 32}, {4, 14}, {4, 14}, {1, 14}}
	if len(got) != len(want) {
		t.Fatalf("got %d spell pairs (%+v), want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].IDs != w {
			t.Errorf("spell[%d] = %v, want %v", i, got[i].IDs, w)
		}
	}
}

func TestLoadBuildsARAMSingleTierlistAndSnowball(t *testing.T) {
	var tierCalls, buildCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lol/tierlist/aram/":
			tierCalls.Add(1)
			fmt.Fprint(w, aramTierlistHTML([][2]any{{103, 9200}, {64, 80}})) // 64 below ARAM minGames=100
		case "/lol/ahri/aram/build/":
			buildCalls.Add(1)
			b := &qwikBuilder{}
			spells := []any{rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add("4_32"), b.add(51.5), b.add(55.5), b.add(5126)))}
			// Embed spells cleanly via helper using fresh qwikBuilder:
			_ = b
			_ = spells
			fmt.Fprint(w, buildARAMHTMLWithSpell("4_32"))
		default:
			t.Errorf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, err := cache.New(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	cl := New(c).WithBase(srv.URL).WithDelay(0)
	opts := QueryOptions{Queue: model.QueueARAM, Tier: model.TierEmeraldPlus}
	cbs, err := cl.LoadBuildsWithOptions(map[int]string{103: "Ahri", 64: "LeeSin"}, opts, nil)
	if err != nil {
		t.Fatalf("LoadBuildsWithOptions ARAM: %v", err)
	}
	if tierCalls.Load() != 1 || buildCalls.Load() != 1 {
		t.Fatalf("expected 1 ARAM tierlist + 1 build call, got tier=%d build=%d", tierCalls.Load(), buildCalls.Load())
	}
	if len(cbs) != 1 || cbs[0].Role != model.RoleAll || cbs[0].Queue != model.QueueARAM || cbs[0].Tier != model.TierEmeraldPlus {
		t.Fatalf("unexpected ARAM build metadata: %+v", cbs)
	}
	if len(cbs[0].Spells) != 1 || cbs[0].Spells[0].IDs != [2]int{4, 32} {
		t.Fatalf("expected Flash+Snowball [4 32], got %+v", cbs[0].Spells)
	}
}

func buildARAMHTMLWithSpell(pair string) string {
	b := &qwikBuilder{}
	popRows := []any{itemRowAt(b, 6653, 53.5, 4000, 12)}
	popRef := b.add(popRows)
	itemsRef := b.add([]any{itemRowAt(b, 6653, 53.5, 4000, 12)})
	bootsRef := b.add([]any{itemRowAt(b, 3020, 52.0, 3500, 8)})
	emptyRef := b.add([]any{})
	spellsRef := b.add([]any{rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add(pair), b.add(51.5), b.add(55.5), b.add(5126)))})
	hdrRef := b.add(rawJSON(fmt.Sprintf(`{"patch":%q,"wr":%q,"queue":%q}`, b.add("16.24"), b.add(52.8), b.add(450))))
	mainObj := rawJSON(fmt.Sprintf(
		`{"header":%q,"item":%q,"popularItem":%q,"boots":%q,"item1":%q,"item2":%q,"item3":%q,"item4":%q,"item5":%q,"builtBootSet3":%q,"spells":%q,"startItem":%q,"skillOrder":%q,"n":%q}`,
		hdrRef, itemsRef, popRef, bootsRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, spellsRef, emptyRef, emptyRef, b.add(9235),
	))
	b.add(mainObj)
	var sb strings.Builder
	sb.WriteString(`<html><script type="qwik/json">{"objs":[`)
	for _, o := range b.objs {
		sb.WriteString(mustJSON(o))
		sb.WriteByte(',')
	}
	sb.WriteString(`"fin"]}</script></html>`)
	return sb.String()
}

func TestTierChallengerThresholdAndNoFallbackGuard(t *testing.T) {
	var seenTier string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lol/tierlist/":
			seenTier = r.URL.Query().Get("tier")
			fmt.Fprint(w, tierlistHTML("middle", [][3]any{{103, "ahri", 80}})) // >=50 for challenger
		case "/lol/ahri/build/":
			if r.URL.Query().Get("tier") != "challenger" {
				t.Errorf("expected tier=challenger on build page, got %q", r.URL.RawQuery)
			}
			fmt.Fprint(w, buildARAMHTMLWithSpell("4_14"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, _ := cache.New(filepath.Join(t.TempDir(), "cache"))
	cl := New(c).WithBase(srv.URL).WithDelay(0)
	opts := QueryOptions{Queue: model.QueueRanked, Tier: model.TierChallenger}
	cbs, err := cl.LoadChampionsBuildsWithOptions([]ChampionTarget{{ID: 103, Key: "Ahri"}}, opts, func() ([]*model.ChampionBuilds, error) {
		t.Fatal("must not call fallback for non-default tier")
		return nil, nil
	})
	if err != nil {
		t.Fatalf("challenger load: %v", err)
	}
	if seenTier != "challenger" || len(cbs) != 1 || cbs[0].Tier != model.TierChallenger {
		t.Fatalf("unexpected challenger result: tier=%q builds=%+v", seenTier, cbs)
	}

	// Offline/error must NOT invoke fallback for ARAM or Diamond+.
	cOff, _ := cache.New(filepath.Join(t.TempDir(), "empty"))
	cOff.Offline = true
	clOff := New(cOff).WithBase(srv.URL).WithDelay(0)
	for _, nonDef := range []QueryOptions{
		{Queue: model.QueueARAM, Tier: model.TierEmeraldPlus},
		{Queue: model.QueueRanked, Tier: model.TierDiamondPlus},
	} {
		called := false
		_, err := clOff.LoadBuildsWithOptions(map[int]string{103: "Ahri"}, nonDef, func() ([]*model.ChampionBuilds, error) {
			called = true
			return []*model.ChampionBuilds{{ChampionKey: "FakeSR"}}, nil
		})
		if called {
			t.Errorf("%+v must never fall back to u.gg SR fixtures", nonDef)
		}
		if err == nil {
			t.Errorf("%+v expected explicit offline error", nonDef)
		}
	}
}

func TestLoadMatchupBuildSameLaneAndLowSampleRetry(t *testing.T) {
	var seenQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lol/tierlist/":
			fmt.Fprint(w, tierlistHTML("middle", [][3]any{{103, "ahri", 12000}}))
		case "/lol/ahri/vs/yasuo/build/":
			seenQueries = append(seenQueries, r.URL.RawQuery)
			fmt.Fprint(w, matchupHTML(157, "middle", 3926, 52.65, 53.55, 52.16, 4.81, 1.26))
		case "/lol/ahri/vs/leesin/build/":
			seenQueries = append(seenQueries, r.URL.RawQuery)
			if r.URL.Query().Get("vslane") == "middle" {
				// Simulate tiny cross-role sample (< 30) triggering retry without vslane.
				fmt.Fprint(w, matchupHTML(64, "middle", 12, 41.0, 53.0, 51.0, -2.0, -1.0))
				return
			}
			fmt.Fprint(w, matchupHTML(64, "jungle", 450, 51.8, 53.0, 50.5, 1.2, 0.5))
		default:
			t.Errorf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c, _ := cache.New(filepath.Join(t.TempDir(), "cache"))
	cl := New(c).WithBase(srv.URL).WithDelay(0)

	// ARAM matchup must be rejected.
	if _, err := cl.LoadMatchupBuild(103, "Ahri", model.RoleMiddle, 157, "Yasuo", "", QueryOptions{Queue: model.QueueARAM}); err == nil {
		t.Fatal("expected ARAM matchup build to fail")
	}

	// Same-lane default (enemyRole == "") -> tries vslane=middle first and accepts.
	cb, err := cl.LoadMatchupBuild(103, "Ahri", model.RoleMiddle, 157, "Yasuo", "", QueryOptions{Tier: model.TierDiamondPlus})
	if err != nil {
		t.Fatalf("LoadMatchupBuild yasuo: %v", err)
	}
	if cb.Matchup == nil || cb.Matchup.EnemyID != 157 || cb.Matchup.EnemyKey != "Yasuo" || cb.Matchup.EnemyRole != model.RoleMiddle {
		t.Fatalf("unexpected matchup context: %+v", cb.Matchup)
	}
	if math.Abs(cb.Matchup.UsualWinRate-0.5355) > 0.0001 || math.Abs(cb.Matchup.EnemyWinRate-0.5216) > 0.0001 {
		t.Errorf("unexpected matchup WR baselines: %+v", cb.Matchup)
	}
	if cb.Matchup.Delta1 != 4.81 || cb.Matchup.Delta2 != 1.26 || cb.Tier != model.TierDiamondPlus {
		t.Errorf("unexpected matchup deltas/tier: %+v tier=%v", cb.Matchup, cb.Tier)
	}

	// Low sample (< 30) triggers retry without vslane.
	cb2, err := cl.LoadMatchupBuild(103, "Ahri", model.RoleMiddle, 64, "LeeSin", "", QueryOptions{})
	if err != nil {
		t.Fatalf("LoadMatchupBuild leesin retry: %v", err)
	}
	if cb2.Total.Games != 450 || cb2.Matchup == nil || cb2.Matchup.EnemyRole != model.RoleJungle {
		t.Fatalf("expected retry to pick jungle matchup (450 games), got games=%d mc=%+v", cb2.Total.Games, cb2.Matchup)
	}
	if len(seenQueries) < 3 {
		t.Fatalf("expected >= 3 matchup requests including retry, got %v", seenQueries)
	}
}

func matchupHTML(vsID int, vsLane string, games int, wr, usualWR, enemyWR, d1, d2 float64) string {
	b := &qwikBuilder{}
	popRows := []any{itemRowAt(b, 3157, 54.0, max(5, games/2), 18)}
	popRef := b.add(popRows)
	itemsRef := b.add([]any{itemRowAt(b, 3157, 54.0, max(5, games/2), 18)})
	bootsRef := b.add([]any{itemRowAt(b, 3047, 53.0, max(5, games/2), 11)})
	emptyRef := b.add([]any{})
	spellsRef := b.add([]any{rawJSON(fmt.Sprintf(`[%q,%q,%q,%q]`, b.add("4_14"), b.add(52.0), b.add(70.0), b.add(max(5, games/2))))})
	hdrRef := b.add(rawJSON(fmt.Sprintf(
		`{"patch":%q,"wr":%q,"lane":%q,"vs":%q,"vsLane":%q,"usualWinRate":%q,"vsWinRate":%q,"delta1":%q,"delta2":%q}`,
		b.add("16.24"), b.add(wr), b.add("middle"), b.add(vsID), b.add(vsLane), b.add(usualWR), b.add(enemyWR), b.add(d1), b.add(d2),
	)))
	mainObj := rawJSON(fmt.Sprintf(
		`{"header":%q,"item":%q,"popularItem":%q,"boots":%q,"item1":%q,"item2":%q,"item3":%q,"item4":%q,"item5":%q,"builtBootSet3":%q,"spells":%q,"startItem":%q,"skillOrder":%q,"n":%q}`,
		hdrRef, itemsRef, popRef, bootsRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, emptyRef, spellsRef, emptyRef, emptyRef, b.add(games),
	))
	b.add(mainObj)
	var sb strings.Builder
	sb.WriteString(`<html><script type="qwik/json">{"objs":[`)
	for _, o := range b.objs {
		sb.WriteString(mustJSON(o))
		sb.WriteByte(',')
	}
	sb.WriteString(`"fin"]}</script></html>`)
	return sb.String()
}
