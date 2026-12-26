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
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Eion21/mobatui/internal/cache"
	"github.com/Eion21/mobatui/internal/completion"
	"github.com/Eion21/mobatui/internal/config"
	"github.com/Eion21/mobatui/internal/ddragon"
	"github.com/Eion21/mobatui/internal/deadlock"
	"github.com/Eion21/mobatui/internal/export"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/lolalytics"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/procmon"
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
		"out":      true,
		"tier":     true,
		"vs":       true,
		"limit":    true,
		"search":   true,
	}
	boolFlags := map[string]bool{
		"offline":         true,
		"refresh":         true,
		"version":         true,
		"no-update-check": true,
		"json":            true,
		"tui":             true,
		"no-color":        true,
		"itemset":         true,
		"md":              true,
		"aram":            true,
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
		itemsetOut    = flag.Bool("itemset", false, i18n.Pick("exportar build de LoL como JSON oficial de Item Set", "export LoL build as official Item Set JSON"))
		mdOut         = flag.Bool("md", false, i18n.Pick("imprimir resumen de build en formato Markdown", "print build summary as Markdown"))
		outFile       = flag.String("out", "", i18n.Pick("escribir la salida CLI en un archivo", "write CLI output to a file"))
		aramMode      = flag.Bool("aram", false, i18n.Pick("modo ARAM de League of Legends", "League of Legends ARAM mode"))
		tierFlag      = flag.String("tier", "", i18n.Pick("rango de Elo en LoL: all, gold+, plat+, emerald+, diamond+, master+, challenger", "LoL Elo bracket: all, gold+, plat+, emerald+, diamond+, master+, challenger"))
		vsFlag        = flag.String("vs", "", i18n.Pick("rival de LoL para build contra matchup (solo Ranked)", "LoL enemy champion for counter matchup build (Ranked only)"))
		limitFlag     = flag.Int("limit", 10, i18n.Pick("máximo de resultados en builds/leaderboards de Deadlock", "max results for Deadlock builds/leaderboards"))
		searchFlag    = flag.String("search", "", i18n.Pick("filtrar builds comunitarias de Deadlock por texto", "filter Deadlock community builds by text"))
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
			"Uso:\n  mobatui [opciones]\n  mobatui [opciones] <juego> [campeón/héroe] [rol]\n  mobatui [opciones] lol <campeón> [rol] vs <rival> [rol]\n  mobatui [opciones] lol live\n  mobatui [opciones] deadlock builds <héroe> [--search <texto>] [--limit N]\n  mobatui [opciones] deadlock leaderboard [región] [héroe] [--limit N]\n  mobatui [opciones] deadlock player <steam_id|nombre>\n  mobatui [opciones] compare <juego> <campeónA> [rolA] [vs] <campeónB> [rolB]\n  mobatui [opciones] item <juego> <ítem>\n  mobatui completion <bash|zsh|fish|powershell>\n\nEjemplos:\n  mobatui lol ahri\n  mobatui lol ahri --aram\n  mobatui lol ahri mid --tier diamond+\n  mobatui lol ahri mid vs yasuo\n  mobatui lol live\n  mobatui lol ahri --itemset --out ahri.json\n  mobatui lol ahri --md\n  mobatui compare lol ahri vs syndra\n  mobatui item lol zhonya\n  mobatui deadlock abrams --json\n  mobatui deadlock builds abrams --limit 5\n  mobatui deadlock leaderboard na abrams\n  mobatui deadlock player 399289886\n  mobatui lol ahri --tui\n\nOpciones:\n",
			"Usage:\n  mobatui [options]\n  mobatui [options] <game> [champion/hero] [role]\n  mobatui [options] lol <champion> [role] vs <enemy> [role]\n  mobatui [options] lol live\n  mobatui [options] deadlock builds <hero> [--search <text>] [--limit N]\n  mobatui [options] deadlock leaderboard [region] [hero] [--limit N]\n  mobatui [options] deadlock player <steam_id|name>\n  mobatui [options] compare <game> <championA> [roleA] [vs] <championB> [roleB]\n  mobatui [options] item <game> <item>\n  mobatui completion <bash|zsh|fish|powershell>\n\nExamples:\n  mobatui lol ahri\n  mobatui lol ahri --aram\n  mobatui lol ahri mid --tier diamond+\n  mobatui lol ahri mid vs yasuo\n  mobatui lol live\n  mobatui lol ahri --itemset --out ahri.json\n  mobatui lol ahri --md\n  mobatui compare lol ahri vs syndra\n  mobatui item lol zhonya\n  mobatui deadlock abrams --json\n  mobatui deadlock builds abrams --limit 5\n  mobatui deadlock leaderboard na abrams\n  mobatui deadlock player 399289886\n  mobatui lol ahri --tui\n\nOptions:\n",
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

	var parsedTier model.Tier
	if rawTier := strings.TrimSpace(*tierFlag); rawTier != "" {
		t, ok := model.ParseTier(rawTier)
		if !ok {
			fatal(errors.New(i18n.Pickf(
				"rango inválido %q (usa: all, gold+, plat+, emerald+, diamond+, master+, challenger)",
				"invalid tier %q (use: all, gold+, plat+, emerald+, diamond+, master+, challenger)",
				rawTier,
			)))
		}
		parsedTier = t
	}
	lolQueue := model.QueueRanked
	if *aramMode {
		lolQueue = model.QueueARAM
	}
	vsFlagVal := strings.TrimSpace(*vsFlag)

	pos := flag.Args()
	if len(pos) > 0 && pos[0] == "completion" {
		if len(pos) != 2 {
			fatal(errors.New(i18n.Pick(
				"uso: mobatui completion <bash|zsh|fish|powershell>",
				"usage: mobatui completion <bash|zsh|fish|powershell>",
			)))
		}
		script, err := completion.Generate(pos[1])
		if err != nil {
			fatal(err)
		}
		if err := writeCLIOutput(*outFile, []byte(script)); err != nil {
			fatal(err)
		}
		return
	}

	fmtCount := 0
	if *jsonOut {
		fmtCount++
	}
	if *itemsetOut {
		fmtCount++
	}
	if *mdOut {
		fmtCount++
	}
	if fmtCount > 1 {
		fatal(errors.New(i18n.Pick(
			"usa solo uno de -json, -itemset o -md",
			"use only one of -json, -itemset, or -md",
		)))
	}
	if *openTUI && fmtCount > 0 {
		fatal(errors.New(i18n.Pick(
			"no se pueden combinar -tui con -json, -itemset ni -md",
			"-tui cannot be combined with -json, -itemset, or -md",
		)))
	}

	var (
		subcmd        string
		targetGame    model.Game
		champQuery    string
		targetRole    model.Role
		enemyQuery    string
		enemyRole     model.Role
		isMatchup     bool
		quickCLI      bool
		lbRegion      deadlock.LeaderboardRegion
		lbHeroQuery   string
		dlBuildsQuery string
		dlPlayerQuery string
	)
	if len(pos) > 0 {
		switch pos[0] {
		case "__complete":
			subcmd = "__complete"
		case "compare":
			subcmd = "compare"
			if *openTUI || *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" {
				fatal(errors.New(i18n.Pick(
					"compare solo admite -json, -no-color y -out",
					"compare only supports -json, -no-color, and -out",
				)))
			}
		case "item":
			subcmd = "item"
			if *openTUI || *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" {
				fatal(errors.New(i18n.Pick(
					"item solo admite -json, -no-color y -out",
					"item only supports -json, -no-color, and -out",
				)))
			}
		default:
			if g, ok := ui.ParseGameArg(pos[0]); ok && len(pos) >= 2 {
				verb := strings.ToLower(pos[1])
				if g == model.GameLoL && verb == "live" {
					if len(pos) > 2 {
						fatal(errors.New(i18n.Pick(
							"uso: mobatui lol live",
							"usage: mobatui lol live",
						)))
					}
					if *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" || *searchFlag != "" {
						fatal(errors.New(i18n.Pick(
							"lol live solo admite -json, -no-color, -out y -tui",
							"lol live only supports -json, -no-color, -out, and -tui",
						)))
					}
					subcmd = "lol-live"
				} else if g == model.GameDeadlock {
					switch verb {
					case "builds", "build":
						if len(pos) < 3 {
							fatal(errors.New(i18n.Pick(
								"uso: mobatui deadlock builds <héroe>",
								"usage: mobatui deadlock builds <hero>",
							)))
						}
						if *openTUI || *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" {
							fatal(errors.New(i18n.Pick(
								"deadlock builds solo admite -limit, -search, -json, -no-color y -out",
								"deadlock builds only supports -limit, -search, -json, -no-color, and -out",
							)))
						}
						if *limitFlag <= 0 {
							fatal(errors.New(i18n.Pick(
								"-limit debe ser mayor que 0",
								"-limit must be greater than 0",
							)))
						}
						subcmd = "dl-builds"
						dlBuildsQuery = strings.TrimSpace(strings.Join(pos[2:], " "))
					case "leaderboard", "lb":
						if *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" || *searchFlag != "" {
							fatal(errors.New(i18n.Pick(
								"deadlock leaderboard solo admite -limit, -json, -no-color, -out y -tui",
								"deadlock leaderboard only supports -limit, -json, -no-color, -out, and -tui",
							)))
						}
						if *limitFlag <= 0 {
							fatal(errors.New(i18n.Pick(
								"-limit debe ser mayor que 0",
								"-limit must be greater than 0",
							)))
						}
						subcmd = "dl-leaderboard"
						defaultReg := deadlock.RegionNAmerica
						if saved := config.Load().DeadlockRegion; saved != "" {
							if r, ok := deadlock.ParseRegion(saved); ok {
								defaultReg = r
							}
						}
						rest := pos[2:]
						switch len(rest) {
						case 0:
							lbRegion = defaultReg
						case 1:
							if r, ok := deadlock.ParseRegion(rest[0]); ok {
								lbRegion = r
							} else {
								lbRegion = defaultReg
								lbHeroQuery = strings.TrimSpace(rest[0])
							}
						default:
							r, ok := deadlock.ParseRegion(rest[0])
							if !ok {
								fatal(errors.New(i18n.Pickf(
									"región inválida %q (usa: na, eu, asia, sa, oce)",
									"invalid region %q (use: na, eu, asia, sa, oce)",
									rest[0],
								)))
							}
							lbRegion = r
							lbHeroQuery = strings.TrimSpace(strings.Join(rest[1:], " "))
						}
					case "player", "profile":
						if len(pos) < 3 {
							fatal(errors.New(i18n.Pick(
								"uso: mobatui deadlock player <steam_id|nombre>",
								"usage: mobatui deadlock player <steam_id|name>",
							)))
						}
						if *itemsetOut || *mdOut || *aramMode || parsedTier != "" || vsFlagVal != "" || *searchFlag != "" {
							fatal(errors.New(i18n.Pick(
								"deadlock player solo admite -json, -no-color, -out y -tui",
								"deadlock player only supports -json, -no-color, -out, and -tui",
							)))
						}
						subcmd = "dl-player"
						dlPlayerQuery = strings.TrimSpace(strings.Join(pos[2:], " "))
					}
				}
			}
			if subcmd != "" {
				break
			}
			targetGame, champQuery, targetRole, enemyQuery, enemyRole, isMatchup, err = ui.ResolveQuickMatchupTarget(pos)
			if err != nil {
				fatal(err)
			}
			if vsFlagVal != "" {
				if isMatchup {
					fatal(errors.New(i18n.Pick(
						"usa 'vs' posicional o -vs, no ambos a la vez",
						"use either positional 'vs' or -vs, not both",
					)))
				}
				if champQuery == "" {
					fatal(errors.New(i18n.Pick(
						"-vs requiere un campeón (ej. mobatui lol ahri --vs yasuo)",
						"-vs requires a champion (e.g. mobatui lol ahri --vs yasuo)",
					)))
				}
				enemyQuery = vsFlagVal
				isMatchup = true
			}
			if targetGame != model.GameLoL && (*aramMode || parsedTier != "" || isMatchup) {
				fatal(errors.New(i18n.Pick(
					"-aram, -tier y builds contra rival solo están disponibles en League of Legends",
					"-aram, -tier, and counter matchup builds are League of Legends only",
				)))
			}
			if *aramMode && isMatchup {
				fatal(errors.New(i18n.Pick(
					"las builds contra rival son solo en Ranked (no se pueden combinar con -aram)",
					"counter matchup builds are Ranked-only and cannot be combined with -aram",
				)))
			}
			if *aramMode && targetRole != "" && targetRole != model.RoleAll {
				fatal(errors.New(i18n.Pick(
					"-aram no admite rol de carril (ej. mobatui lol ahri --aram)",
					"-aram does not take a lane role (e.g. mobatui lol ahri --aram)",
				)))
			}
			if *itemsetOut && (targetGame != model.GameLoL || champQuery == "") {
				fatal(errors.New(i18n.Pick(
					"-itemset requiere un campeón de LoL (ej. mobatui lol ahri --itemset)",
					"-itemset requires a LoL champion (e.g. mobatui lol ahri --itemset)",
				)))
			}
			if *mdOut && champQuery == "" {
				fatal(errors.New(i18n.Pick(
					"-md requiere un campeón/héroe (ej. mobatui lol ahri --md)",
					"-md requires a champion/hero (e.g. mobatui lol ahri --md)",
				)))
			}
			quickCLI = !*openTUI && (champQuery != "" || isMatchup || fmtCount > 0 || *outFile != "")
		}
	} else {
		if fmtCount > 0 || *outFile != "" {
			fatal(errors.New(i18n.Pick(
				"las opciones de salida requieren un juego (ej. mobatui lol ahri --json)",
				"output flags require a game (e.g. mobatui lol ahri --json)",
			)))
		}
		if vsFlagVal != "" {
			fatal(errors.New(i18n.Pick(
				"-vs requiere un campeón (ej. mobatui lol ahri --vs yasuo)",
				"-vs requires a champion (e.g. mobatui lol ahri --vs yasuo)",
			)))
		}
		if *aramMode {
			targetGame = model.GameLoL
		}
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
	c.Offline = *offline || subcmd == "__complete"
	if *refresh && subcmd != "__complete" {
		_ = c.Invalidate("https://ddragon.leagueoflegends.com/api/versions.json")
	}

	// Deadlock: datos reales de deadlock-api.com (con caché y respaldo
	// en fixtures); LoL: datos reales de lolalytics.com (u.gg está tras
	// Cloudflare), con fixtures de u.gg como respaldo.
	deadlockAPI := deadlock.NewAPI(c, "testdata/deadlock")
	lolClient := lolalytics.New(c)
	ddClient := ddragon.New(c, "testdata/ddragon", effectiveLocale)

	// Dynamic offline completion helper: never hits network and exits 0 silently on miss.
	if subcmd == "__complete" {
		if len(pos) >= 2 {
			if g, ok := ui.ParseGameArg(pos[1]); ok {
				var names []string
				switch g {
				case model.GameLoL:
					if champs, err := ddClient.Champions(); err == nil {
						for _, ch := range champs {
							if ch.ID != "" {
								names = append(names, ch.ID)
							}
						}
					}
				case model.GameDeadlock:
					if heroes, err := deadlockAPI.Heroes(); err == nil {
						for _, h := range heroes {
							if h.Name != "" {
								names = append(names, strings.ReplaceAll(h.Name, " ", ""))
							}
						}
					}
				}
				sort.Strings(names)
				for _, n := range names {
					fmt.Println(n)
				}
			}
		}
		return
	}

	// Ruta de compra de Deadlock: el adaptador vive en main y responde
	// al RunsLoader de la UI bajo demanda.
	runsLoader := deadlockRuns{api: deadlockAPI}

	isCLISubcmd := !*openTUI && (subcmd == "lol-live" || subcmd == "dl-builds" || subcmd == "dl-leaderboard" || subcmd == "dl-player")
	loader := ui.Loader{
		UggDir:      *uggDir,
		DeadlockDir: *deadlockDir,
		SkipArt:     quickCLI || subcmd == "compare" || subcmd == "item" || isCLISubcmd,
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
		LoLBuildLoader: func(opts ui.LoLQueryOptions) ([]*model.ChampionBuilds, error) {
			isDefault := opts.Queue.Effective() == model.QueueRanked && opts.Tier.Effective() == model.TierEmeraldPlus
			champs, err := ddClient.Champions()
			if err != nil {
				if isDefault {
					return ugg.LoadDir(*uggDir)
				}
				return nil, err
			}
			byID := make(map[int]string, len(champs))
			for _, ch := range champs {
				if id, err := strconv.Atoi(ch.Key); err == nil {
					byID[id] = ch.ID
				}
			}
			var fallback func() ([]*model.ChampionBuilds, error)
			if isDefault {
				fallback = func() ([]*model.ChampionBuilds, error) {
					return ugg.LoadDir(*uggDir)
				}
			}
			return lolClient.LoadBuildsWithOptions(byID, lolalytics.QueryOptions{
				Queue: opts.Queue,
				Tier:  opts.Tier,
			}, fallback)
		},
		SingleBuildLoaders: map[model.Game]func(targets []ui.QuickTargetSpec) ([]*model.ChampionBuilds, error){
			model.GameLoL: func(targets []ui.QuickTargetSpec) ([]*model.ChampionBuilds, error) {
				lt := make([]lolalytics.ChampionTarget, 0, len(targets))
				for _, t := range targets {
					lt = append(lt, lolalytics.ChampionTarget{ID: t.ID, Key: t.Key, Role: t.Role})
				}
				return lolClient.LoadChampionsBuilds(lt, func() ([]*model.ChampionBuilds, error) {
					return ugg.LoadDir(*uggDir)
				})
			},
			model.GameDeadlock: func(targets []ui.QuickTargetSpec) ([]*model.ChampionBuilds, error) {
				ids := make([]int, 0, len(targets))
				for _, t := range targets {
					ids = append(ids, t.ID)
				}
				return deadlockAPI.LoadHeroBuilds(ids)
			},
		},
		LoLSingleBuildLoader: func(targets []ui.QuickTargetSpec, opts ui.LoLQueryOptions) ([]*model.ChampionBuilds, error) {
			isDefault := opts.Queue.Effective() == model.QueueRanked && opts.Tier.Effective() == model.TierEmeraldPlus
			lt := make([]lolalytics.ChampionTarget, 0, len(targets))
			for _, t := range targets {
				lt = append(lt, lolalytics.ChampionTarget{ID: t.ID, Key: t.Key, Role: t.Role})
			}
			var fallback func() ([]*model.ChampionBuilds, error)
			if isDefault {
				fallback = func() ([]*model.ChampionBuilds, error) {
					return ugg.LoadDir(*uggDir)
				}
			}
			return lolClient.LoadChampionsBuildsWithOptions(lt, lolalytics.QueryOptions{
				Queue: opts.Queue,
				Tier:  opts.Tier,
			}, fallback)
		},
		LoLMatchupLoader: func(req ui.MatchupRequest) (*model.ChampionBuilds, error) {
			return lolClient.LoadMatchupBuild(
				req.ChampID, req.ChampKey, req.Role,
				req.EnemyID, req.EnemyKey, req.EnemyRole,
				lolalytics.QueryOptions{
					Queue: model.QueueRanked,
					Tier:  req.Tier,
				},
			)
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
		LoLLiveFetcher:              procmon.NewLiveClient().FetchSnapshot,
		DeadlockBuildsLoader:        deadlockAPI.FetchCommunityBuilds,
		DeadlockLeaderboardLoader:   deadlockAPI.FetchLeaderboard,
		DeadlockPlayerSearchLoader:  deadlockAPI.SearchPlayers,
		DeadlockPlayerProfileLoader: deadlockAPI.FetchPlayerProfile,
	}

	resolveDLHero := func(query string) (staticdata.HeroInfo, error) {
		heroes, err := deadlockAPI.Heroes()
		if err != nil {
			return staticdata.HeroInfo{}, err
		}
		key, info, matches := ui.ResolveHeroFromCatalog(heroes, query)
		if len(matches) > 1 {
			limit := min(6, len(matches))
			names := make([]string, 0, limit)
			for _, m := range matches[:limit] {
				names = append(names, m.Name)
			}
			return staticdata.HeroInfo{}, fmt.Errorf("%s", i18n.Pickf(
				"%q coincide con varios héroes: %s",
				"%q matches multiple heroes: %s",
				query, strings.Join(names, ", "),
			))
		}
		if key == "" || info.ID <= 0 {
			return staticdata.HeroInfo{}, fmt.Errorf("%s", i18n.Pickf(
				"no se encontró el héroe %q en Deadlock",
				"hero %q not found in Deadlock",
				query,
			))
		}
		return info, nil
	}

	if subcmd == "lol-live" && !*openTUI {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		snap, err := procmon.NewLiveClient().FetchSnapshot(ctx)
		cancel()
		if err != nil {
			fatal(fmt.Errorf("%s", i18n.Pickf(
				"no se pudo leer la partida en vivo de LoL (127.0.0.1:2999): %v",
				"could not read live LoL match (127.0.0.1:2999): %v",
				err,
			)))
		}
		champKey := snap.Active.ChampionKey
		if champKey == "" {
			champKey = snap.Active.ChampionName
		}
		opts := ui.LoLQueryOptions{Queue: model.QueueRanked, Tier: model.TierEmeraldPlus}
		role := snap.ActiveRole()
		if snap.IsARAM() {
			opts.Queue = model.QueueARAM
			role = ""
		}
		var (
			s        *ui.Session
			champ    *ui.ChampEntry
			b        *model.CleanBuild
			warnings []string
		)
		if champKey != "" {
			loaded, err := ui.LoadTargetedSessionWithOptions(model.GameLoL, []ui.QuickQuery{{Query: champKey, Role: role}}, opts, loader)
			if err != nil {
				warnings = append(warnings, i18n.Pickf("no se pudo cargar la build: %v", "could not load build data: %v", err))
			} else {
				s = loaded
				champ, b, err = ui.ResolveQuickBuild(s, champKey, role)
				if err != nil {
					warnings = append(warnings, i18n.Pickf("sin ruta recomendada: %v", "no recommended route: %v", err))
					b = nil
				}
			}
		}
		rep := ui.BuildQuickLiveReport(s, champ, b, snap)
		rep.Warnings = append(rep.Warnings, warnings...)
		if *jsonOut {
			raw, err := json.MarshalIndent(rep, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatQuickLiveText(rep, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	if subcmd == "dl-builds" {
		info, err := resolveDLHero(dlBuildsQuery)
		if err != nil {
			fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		builds, err := deadlockAPI.FetchCommunityBuilds(ctx, info.ID, *searchFlag, *limitFlag)
		cancel()
		if err != nil {
			fatal(err)
		}
		if *jsonOut {
			payload := struct {
				Hero   string                    `json:"hero"`
				HeroID int                       `json:"hero_id"`
				Search string                    `json:"search,omitempty"`
				Count  int                       `json:"count"`
				Builds []deadlock.CommunityBuild `json:"builds"`
			}{
				Hero:   info.Name,
				HeroID: info.ID,
				Search: *searchFlag,
				Count:  len(builds),
				Builds: builds,
			}
			raw, err := json.MarshalIndent(payload, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatCommunityBuildsText(info.Name, builds, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	if subcmd == "dl-leaderboard" && !*openTUI {
		var (
			heroID   int
			heroName string
		)
		if lbHeroQuery != "" {
			info, err := resolveDLHero(lbHeroQuery)
			if err != nil {
				fatal(err)
			}
			heroID = info.ID
			heroName = info.Name
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		entries, err := deadlockAPI.FetchLeaderboard(ctx, lbRegion, heroID)
		cancel()
		if err != nil {
			fatal(err)
		}
		if *limitFlag > 0 && *limitFlag < len(entries) {
			entries = entries[:*limitFlag]
		}
		if *jsonOut {
			payload := struct {
				Region  deadlock.LeaderboardRegion  `json:"region"`
				Hero    string                      `json:"hero,omitempty"`
				HeroID  int                         `json:"hero_id,omitempty"`
				Count   int                         `json:"count"`
				Entries []deadlock.LeaderboardEntry `json:"entries"`
			}{
				Region:  lbRegion,
				Hero:    heroName,
				HeroID:  heroID,
				Count:   len(entries),
				Entries: entries,
			}
			raw, err := json.MarshalIndent(payload, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatLeaderboardText(lbRegion, heroName, entries, *limitFlag, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	if subcmd == "dl-player" && !*openTUI {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		accountID, ok := deadlock.ParseSteamAccountID(dlPlayerQuery)
		if !ok {
			profiles, err := deadlockAPI.SearchPlayers(ctx, dlPlayerQuery, 10)
			if err != nil {
				fatal(err)
			}
			if len(profiles) == 0 {
				fatal(fmt.Errorf("%s", i18n.Pickf(
					"no se encontró el jugador %q en Deadlock",
					"player %q not found in Deadlock",
					dlPlayerQuery,
				)))
			}
			var exact []deadlock.SteamProfile
			for _, pr := range profiles {
				if strings.EqualFold(pr.PersonaName, dlPlayerQuery) {
					exact = append(exact, pr)
				}
			}
			switch {
			case len(exact) == 1:
				accountID = exact[0].AccountID
			case len(profiles) == 1:
				accountID = profiles[0].AccountID
			default:
				fmt.Fprintln(os.Stderr, i18n.Pickf(
					"mobatui: %q coincide con varios jugadores (usa el SteamID3):",
					"mobatui: %q matches multiple players (use the SteamID3):",
					dlPlayerQuery,
				))
				for _, pr := range profiles {
					fmt.Fprintf(os.Stderr, "  %s  [%d]\n", pr.PersonaName, pr.AccountID)
				}
				os.Exit(1)
			}
		}
		prof, err := deadlockAPI.FetchPlayerProfile(ctx, accountID)
		if err != nil {
			fatal(err)
		}
		if *jsonOut {
			raw, err := json.MarshalIndent(prof, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatPlayerProfileText(prof, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	if subcmd == "compare" {
		g, qA, rA, qB, rB, err := ui.ResolveCompareTarget(pos[1:])
		if err != nil {
			fatal(err)
		}
		s, err := ui.LoadTargetedSession(g, []ui.QuickQuery{
			{Query: qA, Role: rA},
			{Query: qB, Role: rB},
		}, loader)
		if err != nil {
			fatal(err)
		}
		champA, bA, err := ui.ResolveQuickBuild(s, qA, rA)
		if err != nil {
			fatal(err)
		}
		champB, bB, err := ui.ResolveQuickBuild(s, qB, rB)
		if err != nil {
			fatal(err)
		}
		rep := ui.BuildCompareReport(s, champA, bA, champB, bB)
		if *jsonOut {
			raw, err := json.MarshalIndent(rep, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatCompareText(rep, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	if subcmd == "item" {
		if len(pos) < 3 {
			fatal(errors.New(i18n.Pick(
				"uso: mobatui item <juego> <ítem>",
				"usage: mobatui item <game> <item>",
			)))
		}
		g, ok := ui.ParseGameArg(pos[1])
		if !ok {
			fatal(errors.New(i18n.Pickf(
				"juego desconocido %q: usa lol o deadlock",
				"unknown game %q: use lol or deadlock",
				pos[1],
			)))
		}
		query := strings.TrimSpace(strings.Join(pos[2:], " "))
		s, err := ui.LoadSession(g, loader)
		if err != nil {
			fatal(err)
		}
		rep, err := ui.SearchItemBuilders(s, query)
		if err != nil {
			fatal(err)
		}
		if *jsonOut {
			raw, err := json.MarshalIndent(rep, "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatItemSearchText(rep, useColor))); err != nil {
			fatal(err)
		}
		return
	}

	lolOpts := ui.LoLQueryOptions{Queue: lolQueue, Tier: parsedTier}
	if quickCLI {
		var (
			s     *ui.Session
			champ *ui.ChampEntry
			base  *model.CleanBuild
			b     *model.CleanBuild
			err   error
		)
		if isMatchup {
			s, champ, base, b, err = ui.LoadMatchupSession(champQuery, targetRole, enemyQuery, enemyRole, parsedTier, loader)
			if err != nil {
				fatal(err)
			}
		} else {
			if champQuery != "" {
				s, err = ui.LoadTargetedSessionWithOptions(targetGame, []ui.QuickQuery{{Query: champQuery, Role: targetRole}}, lolOpts, loader)
			} else {
				s, err = ui.LoadSessionWithOptions(targetGame, lolOpts, loader)
			}
			if err != nil {
				fatal(err)
			}
			if champQuery == "" {
				raw, err := json.MarshalIndent(ui.BuildQuickListReport(s), "", "  ")
				if err != nil {
					fatal(err)
				}
				if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
					fatal(err)
				}
				return
			}
			champ, b, err = ui.ResolveQuickBuild(s, champQuery, targetRole)
			if err != nil {
				fatal(err)
			}
		}
		if *itemsetOut {
			plan := s.LolPlan(b, champ.Key, b.Role, s.MissionStateFor(b.Role))
			raw, err := export.MarshalLoLItemSet(b, plan)
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, raw); err != nil {
				fatal(err)
			}
			return
		}
		if *mdOut {
			md := ui.FormatQuickBuildMarkdownWithDiff(s, champ, b, base)
			if err := writeCLIOutput(*outFile, []byte(md)); err != nil {
				fatal(err)
			}
			return
		}
		if *jsonOut {
			raw, err := json.MarshalIndent(ui.BuildQuickReportWithDiff(s, champ, b, base), "", "  ")
			if err != nil {
				fatal(err)
			}
			if err := writeCLIOutput(*outFile, append(raw, '\n')); err != nil {
				fatal(err)
			}
			return
		}
		useColor := *outFile == "" && !*noColor && os.Getenv("NO_COLOR") == "" && isTerminal(os.Stdout)
		if err := writeCLIOutput(*outFile, []byte(ui.FormatQuickBuildWithDiff(s, champ, b, base, useColor))); err != nil {
			fatal(err)
		}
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
	var tuiQueue model.Queue
	if *aramMode {
		tuiQueue = model.QueueARAM
	} else if isMatchup {
		tuiQueue = model.QueueRanked
	}
	if tuiQueue != "" || parsedTier != "" {
		app = app.WithLoLOptions(tuiQueue, parsedTier)
	}
	if targetGame != "" {
		app = app.WithStartTarget(targetGame, champQuery, targetRole)
	}
	if isMatchup && enemyQuery != "" {
		app = app.WithStartMatchup(enemyQuery, enemyRole)
	}
	switch subcmd {
	case "lol-live":
		app = app.WithStartTarget(model.GameLoL, "", "").WithStartLiveHUD()
	case "dl-leaderboard":
		if lbHeroQuery != "" {
			app = app.WithStartTarget(model.GameDeadlock, "", "")
		}
		app = app.WithStartLeaderboard(lbRegion, lbHeroQuery)
	case "dl-player":
		app = app.WithStartPlayer(dlPlayerQuery)
	}
	p := tea.NewProgram(app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		fatal(err)
	}
}

func writeCLIOutput(outPath string, data []byte) error {
	if outPath != "" {
		return export.WriteAtomic(outPath, data)
	}
	_, err := os.Stdout.Write(data)
	return err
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
