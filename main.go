// mobatui es una TUI de builds de MOBAs: League of Legends (vía
// lolalytics.com, con respaldo en u.gg) y Deadlock (vía
// deadlock-api.com). Depura los datos por score de Wilson, resuelve
// los IDs a nombres reales con proveedores estáticos (Data Dragon con
// caché / copia local) y lo presenta con iconos y retratos en terminal.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Eion21/mobatui/internal/cache"
	"github.com/Eion21/mobatui/internal/config"
	"github.com/Eion21/mobatui/internal/ddragon"
	"github.com/Eion21/mobatui/internal/deadlock"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolalytics"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/staticdata"
	"github.com/Eion21/mobatui/internal/ugg"
	"github.com/Eion21/mobatui/internal/ui"
	"github.com/Eion21/mobatui/internal/updatecheck"
	"github.com/Eion21/mobatui/internal/version"
)

// peekLangFlag extracts -lang / --lang before flag.Parse so flag
// descriptions and --help render in the requested language.
func peekLangFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		switch {
		case strings.HasPrefix(a, "--lang="):
			return strings.TrimPrefix(a, "--lang=")
		case strings.HasPrefix(a, "-lang="):
			return strings.TrimPrefix(a, "-lang=")
		case a == "--lang" || a == "-lang":
			if i+1 < len(args) {
				return args[i+1]
			}
			return ""
		}
	}
	return ""
}

// reorderArgs moves known flags ahead of positional arguments while respecting
// `--`, so `mobatui lol ahri --json` works identically to `mobatui --json lol ahri`.
func reorderArgs(args []string) []string {
	valueFlags := map[string]bool{
		"data":     true,
		"ugg":      true,
		"deadlock": true,
		"lang":     true,
		"locale":   true,
	}
	boolFlags := map[string]bool{
		"offline":         true,
		"refresh":         true,
		"version":         true,
		"no-update-check": true,
		"json":            true,
		"tui":             true,
		"no-color":        true,
		"h":               true,
		"help":            true,
	}

	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i:]...)
			break
		}
		if len(a) > 1 && strings.HasPrefix(a, "-") {
			trimmed := strings.TrimLeft(a, "-")
			name, _, hasEq := strings.Cut(trimmed, "=")
			if valueFlags[name] {
				flags = append(flags, a)
				if !hasEq && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
				continue
			}
			if boolFlags[name] {
				flags = append(flags, a)
				continue
			}
			// Preserve unknown flags ahead of positionals so flag.Parse reports them.
			flags = append(flags, a)
			continue
		}
		positional = append(positional, a)
	}
	return append(flags, positional...)
}

func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// defaultDataDir resuelve la caché runtime fuera del directorio de
// trabajo. Un binario instalado con `go install` no corre en el repo, así
// que "data" relativo escribiría en cualquier sitio: se usa el directorio
// de caché del usuario. Si no se puede resolver, cae a "data".
func defaultDataDir() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "mobatui")
	}
	return "data"
}

// defaultFixtureDir resuelve los fixtures empaquetados junto al binario.
// Los fixtures son datos de prueba reproducibles: si no están (instalación
// global), la app funciona igual con la caché y la red.
func defaultFixtureDir(sub string) string {
	exe, err := os.Executable()
	if err != nil {
		return filepath.Join("testdata", sub)
	}
	candidate := filepath.Join(filepath.Dir(exe), "testdata", sub)
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return filepath.Join("testdata", sub)
}

func main() {
	reordered := reorderArgs(os.Args[1:])
	cfgLang := config.Load().Lang
	if l, err := i18n.Resolve(peekLangFlag(reordered), cfgLang, os.Getenv); err == nil {
		i18n.Set(l)
	} else {
		// Invalid -lang values are reported cleanly after flag.Parse,
		// while help output defaults to environment/config language.
		i18n.Set(i18n.Detect(os.Getenv))
	}

	var (
		dataDir       = flag.String("data", defaultDataDir(), i18n.Pick("directorio de caché runtime", "runtime cache directory"))
		uggDir        = flag.String("ugg", defaultFixtureDir("ugg"), i18n.Pick("directorio de datos/dumps de u.gg", "u.gg data/dumps directory"))
		deadlockDir   = flag.String("deadlock", defaultFixtureDir(filepath.Join("deadlock", "builds")), i18n.Pick("directorio de builds de Deadlock", "Deadlock builds directory"))
		langFlag      = flag.String("lang", "", i18n.Pick("idioma de la interfaz: en, es o auto", "UI language: en, es, or auto"))
		locale        = flag.String("locale", "", i18n.Pick("idioma de Data Dragon (vacío = según -lang)", "Data Dragon locale (empty = match -lang)"))
		offline       = flag.Bool("offline", false, i18n.Pick("no acceder a la red: solo caché y fixtures", "offline mode: cache and fixtures only"))
		refresh       = flag.Bool("refresh", false, i18n.Pick("invalidar la caché estática antes de arrancar", "invalidate static cache before starting"))
		showVersion   = flag.Bool("version", false, i18n.Pick("mostrar la versión y salir", "print version and exit"))
		noUpdateCheck = flag.Bool("no-update-check", false, i18n.Pick("no comprobar si hay una versión nueva", "skip checking GitHub for updates"))
		jsonOut       = flag.Bool("json", false, i18n.Pick("imprimir salida rápida en formato JSON", "print quick CLI output as JSON"))
		openTUI       = flag.Bool("tui", false, i18n.Pick("abrir directamente en la TUI interactiva", "open directly in the interactive TUI"))
		noColor       = flag.Bool("no-color", false, i18n.Pick("desactivar colores ANSI en modo CLI rápido", "disable ANSI colors in quick CLI mode"))
	)
	// Añade la versión al texto de --help y acepta -version además de
	// --version (flag ya trata ambos guiones por igual).
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), i18n.Pickf(
			"%s — builds y estadísticas de MOBA en la terminal\n\n",
			"%s — MOBA builds and stats in your terminal\n\n",
			version.Get().Line(),
		))
		fmt.Fprint(flag.CommandLine.Output(), i18n.Pick(
			"Uso:\n  mobatui [opciones]\n  mobatui [opciones] <juego> [campeón/héroe] [rol]\n\nEjemplos:\n  mobatui lol ahri\n  mobatui lol \"lee sin\" jungle\n  mobatui deadlock abrams --json\n  mobatui lol ahri --tui\n\nOpciones:\n",
			"Usage:\n  mobatui [options]\n  mobatui [options] <game> [champion/hero] [role]\n\nExamples:\n  mobatui lol ahri\n  mobatui lol \"lee sin\" jungle\n  mobatui deadlock abrams --json\n  mobatui lol ahri --tui\n\nOptions:\n",
		))
		flag.PrintDefaults()
	}
	_ = flag.CommandLine.Parse(reordered)

	lang, err := i18n.Resolve(*langFlag, cfgLang, os.Getenv)
	if err != nil {
		fatal(err)
	}
	i18n.Set(lang)

	// La versión se resuelve y se imprime ANTES de crear la caché, cargar
	// datos o arrancar la TUI: no debe tocar la red ni el disco.
	if *showVersion {
		fmt.Print(version.Get().Verbose())
		return
	}

	pos := flag.Args()
	var (
		targetGame model.Game
		champQuery string
		targetRole model.Role
		quickCLI   bool
	)
	if len(pos) == 0 {
		if *jsonOut {
			fatal(errors.New(i18n.Pick(
				"-json requiere un juego (ej. mobatui lol ahri --json)",
				"-json requires a game (e.g. mobatui lol ahri --json)",
			)))
		}
	} else {
		targetGame, champQuery, targetRole, err = ui.ResolveQuickTarget(pos)
		if err != nil {
			fatal(err)
		}
		if *openTUI && *jsonOut {
			fatal(errors.New(i18n.Pick(
				"no se pueden combinar -json y -tui",
				"-json and -tui cannot be used together",
			)))
		}
		quickCLI = !*openTUI && (champQuery != "" || *jsonOut)
	}

	effectiveLocale := strings.TrimSpace(*locale)
	if effectiveLocale == "" {
		effectiveLocale = i18n.DefaultDataDragonLocale(lang)
	}

	cacheDir := filepath.Join(*dataDir, "cache")
	os.MkdirAll(cacheDir, 0o755)

	c, err := cache.New(cacheDir)
	if err != nil {
		fatal(err)
	}
	c.Offline = *offline
	if *refresh {
		_ = c.Invalidate("https://ddragon.leagueoflegends.com/api/versions.json")
	}

	// Deadlock: datos reales de deadlock-api.com (con caché y respaldo
	// en fixtures); LoL: datos reales de lolalytics.com (u.gg está tras
	// Cloudflare), con fixtures de u.gg como respaldo.
	deadlockAPI := deadlock.NewAPI(c, "testdata/deadlock")
	lolClient := lolalytics.New(c)
	ddClient := ddragon.New(c, "testdata/ddragon", effectiveLocale)

	// Ruta de compra de Deadlock: el adaptador vive en main y responde
	// al RunsLoader de la UI bajo demanda.
	runsLoader := deadlockRuns{api: deadlockAPI}

	loader := ui.Loader{
		UggDir:      *uggDir,
		DeadlockDir: *deadlockDir,
		SkipArt:     quickCLI,
		Providers: map[model.Game]staticdata.Provider{
			model.GameLoL:      ddClient,
			model.GameDeadlock: deadlockAPI,
		},
		BuildLoaders: map[model.Game]func() ([]*model.ChampionBuilds, error){
			model.GameDeadlock: deadlockAPI.LoadBuilds,
			model.GameLoL: func() ([]*model.ChampionBuilds, error) {
				champs, err := ddClient.Champions()
				if err != nil {
					return ugg.LoadDir(*uggDir)
				}
				byID := make(map[int]string, len(champs))
				for _, ch := range champs {
					if id, err := strconv.Atoi(ch.Key); err == nil {
						byID[id] = ch.ID
					}
				}
				return lolClient.LoadBuilds(byID, func() ([]*model.ChampionBuilds, error) {
					return ugg.LoadDir(*uggDir)
				})
			},
		},
		// Progreso de la carga en la pantalla de carga: "124/200 · Ahri"
		// (LoL, páginas campeón×carril) o "23/26 · Abrams" (Deadlock,
		// héroes).
		SetReporter: func(fn func(done, total int, name string)) bool {
			lolClient.OnProgress(fn)
			deadlockAPI.OnProgress(fn)
			return true
		},
		// Ruta de compra de Deadlock (secuencias reales de partidas,
		// bajo demanda al abrir el héroe).
		RunsLoaders: map[model.Game]ui.RunsLoader{
			model.GameDeadlock: runsLoader,
		},
	}

	if quickCLI {
		s, err := ui.LoadSession(targetGame, loader)
		if err != nil {
			fatal(err)
		}
		if champQuery == "" {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(ui.BuildQuickListReport(s)); err != nil {
				fatal(err)
			}
			return
		}
		champ, b, err := ui.ResolveQuickBuild(s, champQuery, targetRole)
		if err != nil {
			fatal(err)
		}
		if *jsonOut {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(ui.BuildQuickReport(s, champ, b)); err != nil {
				fatal(err)
			}
			return
		}
		useColor := !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		fmt.Print(ui.FormatQuickBuild(s, champ, b, useColor))
		return
	}

	// Comprobación de versión: desactivada por -no-update-check o por
	// -offline. Reutiliza la caché de la app con TTL de 24 h, así que
	// tampoco repite peticiones ni envenena la caché de builds.
	if !*noUpdateCheck && !*offline {
		uc := &updatecheck.Client{
			Cache:   c,
			Current: version.Get().Version,
			TTL:     updatecheck.DefaultTTL,
			Timeout: updatecheck.DefaultTimeout,
		}
		loader.UpdateCheck = func(ctx context.Context) (ui.UpdateInfo, error) {
			// El contexto acota; el cliente ya aplica su propio timeout.
			_ = ctx
			res, err := uc.Check(ctx)
			if err != nil || !res.Update {
				return ui.UpdateInfo{}, err
			}
			return ui.UpdateInfo{Version: res.Latest, URL: res.URL}, nil
		}
	}

	app := ui.NewApp(loader)
	if targetGame != "" {
		app = app.WithStartTarget(targetGame, champQuery, targetRole)
	}
	p := tea.NewProgram(app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "mobatui:", err)
	os.Exit(1)
}

// deadlockRuns adapta el APIClient de Deadlock al RunsLoader de la UI:
// secuencias reales de compra del héroe destiladas en una ruta de
// consenso, bajo demanda al abrir el detalle.
type deadlockRuns struct{ api *deadlock.APIClient }

// LoadRuns implementa ui.RunsLoader. Con muestra corta devuelve sin
// pasos: la UI muestra la build sin números de ruta (mejor sin números
// que números de 20 partidas).
func (r deadlockRuns) LoadRuns(champKey string) ([]ui.RouteStep, error) {
	id := r.api.HeroID(champKey)
	if id == 0 {
		return nil, fmt.Errorf("%s", i18n.Pickf("héroe desconocido: %s", "unknown hero: %s", champKey))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	runs, err := r.api.FetchRuns(ctx, id, 0, 250)
	if err != nil {
		return nil, err
	}
	if len(runs) < 100 {
		return []ui.RouteStep{}, nil
	}
	const minShare = 0.3
	steps := deadlock.BuildRoute(runs, minShare)
	// Procedencia de la MUESTRA: se repite en cada paso porque la
	// antigüedad pertenece a la muestra, no a cada objeto.
	origin, _ := r.api.RunOriginFor(id)
	out := make([]ui.RouteStep, 0, len(steps))
	for _, st := range steps {
		out = append(out, ui.RouteStep{
			Item: st.Item, N: st.N, Share: st.Share,
			SampleSize: len(runs), MinShare: minShare,
			MedT: st.MedT, MedNet: st.MedNet,
			PosLo: st.PosLo, PosHi: st.PosHi,
			UpgradeOf:     st.UpgradeOf,
			ChainRate:     st.ChainRate,
			UpgradedRate:  st.UpgradedRate,
			DataState:     origin.State,
			DataFetchedAt: origin.FetchedAt,
		})
	}
	return out, nil
}

// LoadHybrid implementa ui.BuildLoader: calcula la build híbrida del
// héroe con el motor de dominio y la entrega ya resuelta a la UI.
// Devuelve (nil, nil) cuando la muestra no alcanza: la UI cae a la ruta
// observada sin mostrar un error.
func (r deadlockRuns) LoadHybrid(champKey string) (*ui.HybridBuildView, error) {
	id := r.api.HeroID(champKey)
	if id == 0 {
		return nil, fmt.Errorf("%s", i18n.Pickf("héroe desconocido: %s", "unknown hero: %s", champKey))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	runs, err := r.api.FetchRuns(ctx, id, 0, 250)
	if err != nil {
		return nil, err
	}
	if len(runs) < 100 {
		return nil, nil // muestra corta: sin build híbrida
	}
	cat, err := r.api.ProgressionCatalog()
	if err != nil {
		return nil, err
	}
	hb, err := deadlock.BuildHybrid(runs, cat, deadlock.BuildOptions{})
	if err != nil {
		return nil, err
	}
	// La build híbrida sale de la MISMA muestra que la ruta: comparte su
	// procedencia para que la UI advierta igual de datos caducados.
	origin, _ := r.api.RunOriginFor(id)
	out := &ui.HybridBuildView{
		Confidence:    hb.Confidence,
		FinalItems:    hb.Plan.FinalItems(),
		Spent:         hb.Plan.Spent,
		DataState:     origin.State,
		DataFetchedAt: origin.FetchedAt,
	}
	conv := func(entries []deadlock.BuildEntry) []ui.HybridStep {
		steps := make([]ui.HybridStep, 0, len(entries))
		for _, e := range entries {
			origins := make([]string, 0, len(e.Origin))
			for _, o := range e.Origin {
				origins = append(origins, string(o))
			}
			steps = append(steps, ui.HybridStep{
				Item:       e.Item,
				Name:       e.Name,
				Phase:      int(e.Phase),
				Minute:     e.Minute,
				Confidence: e.Confidence,
				Share:      e.Share,
				ConsumedBy: e.ConsumedBy,
				Chain:      e.Chain,
				Origin:     origins,
				Reason:     e.Reason,
			})
		}
		return steps
	}
	out.Standard = conv(hb.Standard)
	out.Extensions = conv(hb.Extensions)
	out.Situationals = conv(hb.Situationals)
	return out, nil
}
