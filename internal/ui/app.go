package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"

	"github.com/Eion21/mobatui/internal/cache"
	"github.com/Eion21/mobatui/internal/clean"
	"github.com/Eion21/mobatui/internal/config"
	"github.com/Eion21/mobatui/internal/ddragon"
	"github.com/Eion21/mobatui/internal/deadlock"
	"github.com/Eion21/mobatui/internal/game"
	"github.com/Eion21/mobatui/internal/i18n"
	"github.com/Eion21/mobatui/internal/imgrender"
	"github.com/Eion21/mobatui/internal/lolbuild"
	"github.com/Eion21/mobatui/internal/lolitems"
	"github.com/Eion21/mobatui/internal/model"
	"github.com/Eion21/mobatui/internal/procmon"
	"github.com/Eion21/mobatui/internal/staticdata"
	"github.com/Eion21/mobatui/internal/ugg"
)

// panelBg es el fondo de los paneles (theme.go colPanel); las imágenes
// funden su transparencia sobre él para integrarse sin marcos.
var panelBg = color.RGBA{0x0A, 0x14, 0x28, 0xFF}

// zoneMgr resuelve los clics de pestañas/píldoras/tarjetas marcadas
// con zone.Mark en el paquete ui.
var zoneMgr = func() *zone.Manager {
	m := zone.New()
	m.SetEnabled(true)
	return m
}()

// panelBgEsc es el mismo color como secuencia ANSI: keepPanelBG lo
// repone tras los resets internos de los estilos hijos para evitar
// franjas con el fondo de la terminal.
const panelBgEsc = "\x1b[48;2;10;20;40m"

// Names resuelve IDs a nombres reales vía el proveedor del juego.
type Names struct {
	Heroes       map[string]staticdata.HeroInfo
	HeroNameByID map[int]string // id → nombre (matchups)
	Items        map[int]string
	Runes        map[int]string
	Trees        map[int]string
	SpellNames   map[int]string // id → nombre (hechizos de invocador)
}

// ChampEntry agrupa todos los builds de un campeón/héroe, uno por rol.
// La lista muestra un campeón por fila; el detalle permite moverse
// entre sus roles (los juegos sin roles tienen uno solo).
type ChampEntry struct {
	Key    string
	Name   string
	Title  string
	Roles  []model.Role // en orden canónico del juego
	ByRole map[model.Role]*model.CleanBuild
}

// Build devuelve el build del rol en la posición indicada (nil si fuera
// de rango o sin roles).
func (c *ChampEntry) Build(roleIdx int) *model.CleanBuild {
	if roleIdx < 0 || roleIdx >= len(c.Roles) || len(c.Roles) == 0 {
		return nil
	}
	b, ok := c.ByRole[c.Roles[roleIdx]]
	if !ok && len(c.Roles) > 0 {
		// Rol desaparecido del mapa: recurre al primero existente.
		for _, r := range c.Roles {
			if bb, ok := c.ByRole[r]; ok {
				return bb
			}
		}
	}
	return b
}

// MainRoleIdx es el índice del rol más jugado (selección inicial); 0
// si no hay roles (evita divisiones por cero en los llamadores).
func (c *ChampEntry) MainRoleIdx() int {
	if len(c.Roles) == 0 {
		return 0
	}
	best, bestGames := 0, -1
	for i, r := range c.Roles {
		if b := c.ByRole[r]; b != nil && b.Total.Games > bestGames {
			best, bestGames = i, b.Total.Games
		}
	}
	return best
}

// champArt son las variantes pre-renderizadas del retrato de un
// campeón: mini half-block para la cabecera y las dos variantes ASCII
// grandes (color y mono) que se muestran con el toggle `a`.
type champArt struct {
	Mini  string
	ASCII string
	Mono  string
}

// Session es todo lo que la UI necesita de un juego, precargado.
type Session struct {
	Game        model.Game
	Champions   []*ChampEntry
	Builds      []*model.CleanBuild
	Names       Names
	Version     string
	ChampionArt map[string]champArt
	// ItemArt cachea el arte ya renderizado por {id, cols, modo}. Antes
	// se indexaba solo por id: un icono de 12 columnas se habría
	// reutilizado a 4, mostrando el tamaño equivocado.
	ItemArt  map[artKey]string
	ItemMeta map[int]staticdata.ItemInfo // tier/categoría/coste/desc
	// Provider es la fuente de iconos de la sesión. Se guarda para poder
	// renderizar arte bajo demanda (Ruta/Alt./Runas) sin volver a
	// resolverlo.
	Provider staticdata.Provider
	// RuneArt cachea el arte de runas ya renderizado por
	// {id, cols, modo, parche}. Se rellena DE FORMA ASÍNCRONA: el Cmd
	// descarga fuera del bucle y publica aquí al terminar.
	//
	// runeArtMu protege el mapa: la goroutine del Cmd escribe y el bucle
	// de Update/View lee.
	runeArtMu sync.RWMutex
	RuneArt   map[artKey]string
	// runePending cuenta por RECURSO cuántas claves esperan la misma
	// descarga (ver reserveArt).
	runePending map[artResource]int
	// pendingKeys evita reservar dos veces la misma representación.
	pendingKeys map[artKey]bool
	// artGen se incrementa en cada invalidación. Una descarga en vuelo
	// que termina DESPUÉS no debe tocar los contadores de la generación
	// nueva: keyGen recuerda a qué generación pertenece cada reserva.
	keyGen map[artKey]int
	artGen int
	// artFailed recuerda por qué una clave no tiene arte, y solo para
	// los fallos DEFINITIVOS (ver artFailure). Un fallo transitorio NO
	// se apunta: si la red vuelve, el icono debe poder recuperarse.
	//
	// Sin este registro, tabArtReady nunca daría por completa la
	// pestaña y cada evento de resize relanzaría la misma descarga.
	artFailed map[artResource]artFailure
	// Routes guarda la ruta de compra por héroe (Deadlock, carga bajo
	// demanda al abrir el detalle): orden de consenso, cadena y tasas.
	// nil = en curso; vacía = sin datos (muestra insuficiente o error).
	Routes map[string][]RouteStep
	// Runs trae la ruta bajo demanda; nil = sin datos de ruta.
	Runs RunsLoader
	// RouteWhy guarda por héroe la razón de la ausencia de ruta, para
	// no mostrar el mismo mensaje genérico a causas distintas.
	RouteWhy map[string]routeReason
	// Hybrids guarda la build híbrida por héroe (carga bajo demanda).
	// nil = en curso; ausente = no pedida; presente = calculada.
	Hybrids map[string]*HybridBuildView
	// HybridLoading registra la clave de la solicitud en curso por
	// héroe, para descartar respuestas tardías u obsoletas.
	HybridLoading map[string]string
	// HybridLoader trae la build híbrida bajo demanda; nil = sin loader.
	HybridLoader BuildLoader
	// HybridKey es la clave de vigencia de las builds híbridas de esta
	// sesión (parche + muestra + filtros). Cambiarla invalida todas.
	HybridKey string
	// DataKind y DataAge describen el origen de los datos ("red",
	// "caché", "caducado", "fixtures"); vacío = desconocido.
	DataKind string
	DataAge  time.Duration
	// Omitted son los héroes/campeones descartados por datos
	// corruptos o sin asset: se muestran en la barra de estado.
	Omitted int
	// ItemCatalog es el catálogo de objetos de LoL con metadatos
	// (Data Dragon). nil = no disponible (Deadlock o sin datos).
	ItemCatalog map[int]lolitems.Item
	// botMissionDone recuerda si el usuario consultó el inventario de
	// BOT como "después de misión". Es una PREFERENCIA DE VISTA: nunca
	// se deduce el estado real de la partida.
	botMissionDone bool
	// lolPlans cachea los planes ya calculados por (campeón, rol,
	// parche, misión) para no recalcular en cada frame.
	lolPlans map[lolPlanKey]*lolbuild.Plan
	// Queue and Tier record the LoL queue/Elo bracket loaded in this session.
	Queue model.Queue
	Tier  model.Tier
	// MatchupBuilds caches loaded /vs/ counter builds in this session.
	MatchupBuilds map[matchupCacheKey]*model.CleanBuild
	// MatchupLoader loads a LoL /vs/ counter build on demand.
	MatchupLoader func(MatchupRequest) (*model.ChampionBuilds, error)
	// CommunityBuilds caches loaded Deadlock community builds per hero ID.
	CommunityBuilds map[int][]deadlock.CommunityBuild
	// CommunityBuildsLoader loads Deadlock community builds on demand.
	CommunityBuildsLoader func(ctx context.Context, heroID int, search string, limit int) ([]deadlock.CommunityBuild, error)
}

// artKey identifica una entrada de arte renderizado. Incluye el tamaño
// y el modo porque el resultado depende de ambos: reutilizar el arte de
// 12 columnas en una línea compacta daría un icono deformado.
//
// El parche entra en la clave solo cuando se conoce: así un cambio de
// parche invalida el arte sin almacenar combinaciones infinitas (el
// mapa se limita al tope artCacheMax y se vacía al cambiar de parche).
type artKey struct {
	// Kind distingue ítem de runa. Sin él, un ítem y una runa con el
	// mismo id y tamaño compartirían entrada, que es exactamente el
	// error que se colaba al unificar la caché.
	Kind  artKind
	ID    int
	Cols  int
	Mode  artMode
	Patch string
}

// artKind identifica el tipo de recurso del arte.
type artKind uint8

const (
	artItem artKind = iota
	artRune
)

// artMode distingue las variantes de render.
type artMode uint8

const (
	artHalfBlock artMode = iota // bloques medios (por defecto)
	artPlain                    // solo texto: terminal sin color
)

// artCacheMax acota el número de combinaciones almacenadas. Con 4
// tamaños × 2 modos y ~300 ítems, el tope evita crecer sin control.
const artCacheMax = 4096

// renderItemArt pre-renderiza el icono de un ítem si no existe para esa
// combinación de tamaño, modo y parche.
func (s *Session) renderItemArt(p staticdata.Provider, id, cols int) {
	s.renderItemArtMode(p, id, cols, artHalfBlock)
}

// renderItemArtMode es renderItemArt con modo explícito.
func (s *Session) renderItemArtMode(p staticdata.Provider, id, cols int, mode artMode) {
	// Version es el parche vigente de Data Dragon.
	key := artKey{Kind: artItem, ID: id, Cols: cols, Mode: mode, Patch: s.Version}
	if _, done := s.ItemArt[key]; done {
		return
	}
	if len(s.ItemArt) >= artCacheMax {
		// El tope se alcanza solo con muchas combinaciones: se vacía
		// entero en vez de llevar un LRU. El arte es reproducible.
		s.ItemArt = map[artKey]string{}
	}
	raw, err := p.ItemIcon(id)
	if err != nil {
		return
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return
	}
	if mode == artPlain {
		// Sin color: inicial del nombre, que no depende de la imagen.
		s.ItemArt[key] = ""
		return
	}
	s.ItemArt[key] = imgrender.RenderAspect(img, cols, panelBg)
}

// putArt publica arte ya renderizado en la caché de ítems.
//
// Es la ÚNICA escritura: la hace el Cmd asíncrono, nunca el bucle de
// Update. Con runeArtMu el lector de View no ve el mapa a medias.
func (s *Session) putArt(key artKey, art string) {
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	m := &s.ItemArt
	if key.Kind == artRune {
		m = &s.RuneArt
	}
	if *m == nil {
		*m = map[artKey]string{}
	}
	if len(*m) >= artCacheMax {
		*m = map[artKey]string{}
	}
	(*m)[key] = art
}

// hasArt indica si el arte ya está en caché (sin descargar).
func (s *Session) hasArt(key artKey) bool {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	if key.Kind == artRune {
		_, ok := s.RuneArt[key]
		return ok
	}
	_, ok := s.ItemArt[key]
	return ok
}

// reserveArt registra que se va a descargar el RECURSO de la clave.
//
// Devuelve true solo la PRIMERA vez que se reserva ese recurso: las demás
// claves que lo esperan (distintos anchos y modos del mismo icono) no
// duplican la descarga. La reserva lleva un contador de referencias, de
// modo que se libera cuando termina el ÚLTIMO interesado y no el primero.
//
// Antes se indexaba por artKey, que incluye las columnas: lanzar 3, 4 y 6
// columnas sin resolver provocaba TRES descargas del mismo PNG.
func (s *Session) reserveArt(key artKey) bool {
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	if _, ok := s.RuneArt[key]; ok {
		return false
	}
	if s.runePending == nil {
		s.runePending = map[artResource]int{}
	}
	// La espera se anota también por clave para no re-renderizar dos
	// veces la misma representación.
	if s.pendingKeys == nil {
		s.pendingKeys = map[artKey]bool{}
	}
	if s.pendingKeys[key] {
		return false
	}
	s.pendingKeys[key] = true
	if s.keyGen == nil {
		s.keyGen = map[artKey]int{}
	}
	s.keyGen[key] = s.artGen
	res := s.resourceForLocked(key)
	s.runePending[res]++
	// Solo el primer interesado lanza la descarga.
	return s.runePending[res] == 1
}

// releaseArt libera la reserva del recurso de la clave.
//
// Debe llamarse SIEMPRE (éxito, 404, corrupto, transitorio) o la clave
// quedaría bloqueada para siempre. Un intento posterior solo se relanza
// cuando el contador de referencias llega a cero.
func (s *Session) releaseArt(key artKey, gen int) {
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	if s.runePending == nil {
		return
	}
	// Un Cmd en vuelo puede terminar DESPUÉS de InvalidateArt, que abrió
	// una generación nueva con los mapas vacíos. Su liberación pertenece
	// a la generación vieja y no debe restar una referencia de la nueva:
	// llegaría a 0 y borraría la reserva de un Cmd nuevo, que entonces
	// podría descargarse dos veces.
	if gen != s.artGen {
		return
	}
	if s.pendingKeys != nil {
		delete(s.pendingKeys, key)
	}
	if s.keyGen != nil {
		delete(s.keyGen, key)
	}
	res := s.resourceForLocked(key)
	s.runePending[res]--
	if s.runePending[res] <= 0 {
		delete(s.runePending, res)
	}
}

// artGenOf devuelve la generación vigente. Quien reserva la guarda y la
// pasa a releaseArt al terminar, para no liberar reservas de una
// generación posterior a una invalidación.
func (s *Session) artGenOf(key artKey) int {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	return s.keyGen[key]
}

// pendingFor indica cuántas claves esperan el recurso de esta clave.
func (s *Session) pendingFor(key artKey) int {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	return s.runePending[s.resourceForLocked(key)]
}

// RuneArtFor devuelve el arte de una runa o "" si no está disponible.
func (s *Session) RuneArtFor(id, cols int) string {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	return s.RuneArt[artKey{Kind: artRune, ID: id, Cols: cols, Mode: artHalfBlock, Patch: s.Version}]
}

// InvalidateRuneArt vacía la caché de arte de runas.
func (s *Session) InvalidateRuneArt() {
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	s.RuneArt = map[artKey]string{}
	s.runePending = map[artResource]int{}
	s.pendingKeys = map[artKey]bool{}
	s.keyGen = map[artKey]int{}
	s.artGen++
}

// ItemArtFor devuelve el arte de un ítem para el tamaño y modo dados.
// Cadena vacía si no está disponible: la UI cae al nombre textual.
func (s *Session) ItemArtFor(id, cols int) string {
	return s.ItemArt[artKey{Kind: artItem, ID: id, Cols: cols, Mode: artHalfBlock, Patch: s.Version}]
}

// InvalidateArt vacía la caché de arte (cambio de parche, de proveedor
// o de modo).
//
// Limpia TAMBIÉN los fallos memorizados: un 404 del parche anterior no
// dice nada del nuevo, y un proveedor distinto puede sí tener el icono.
// Sin esto, un cambio de versión de Data Dragon dejaría ítems marcados
// como ausentes para siempre.
func (s *Session) InvalidateArt() {
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	s.ItemArt = map[artKey]string{}
	s.artFailed = map[artResource]artFailure{}
	// Las reservas también se reinician: una reserva viva sin su Cmd
	// dejaría el recurso bloqueado para siempre en esta sesión. La
	// generación sube para que las descargas en vuelo no liberen
	// reservas de la generación nueva al terminar.
	s.runePending = map[artResource]int{}
	s.pendingKeys = map[artKey]bool{}
	s.keyGen = map[artKey]int{}
	s.artGen++
}

// ItemName resuelve el nombre real de un ítem con fallback.
func (s *Session) ItemName(id int) string {
	if n, ok := s.Names.Items[id]; ok && n != "" {
		return n
	}
	return i18n.Pickf("Ítem %d", "Item %d", id)
}

// SpellName resuelve el nombre real de un hechizo de invocador.
func (s *Session) SpellName(id int) string {
	if n, ok := s.Names.SpellNames[id]; ok && n != "" {
		return n
	}
	return i18n.Pickf("Hechizo %d", "Spell %d", id)
}

// SpellPairName resuelve un par de hechizos ("Destello + Prender");
// sin segundo hechizo, el nombre solo.
func (s *Session) SpellPairName(ids [2]int) string {
	if ids[1] == 0 {
		return s.SpellName(ids[0])
	}
	return s.SpellName(ids[0]) + " + " + s.SpellName(ids[1])
}

// RuneName resuelve el nombre real de una runa con fallback.
func (s *Session) RuneName(id int) string {
	if n, ok := s.Names.Runes[id]; ok && n != "" {
		return n
	}
	return i18n.Pickf("Runa %d", "Rune %d", id)
}

// TreeName resuelve el nombre de un árbol con fallback.
func (s *Session) TreeName(id int) string {
	if n, ok := s.Names.Trees[id]; ok && n != "" {
		return n
	}
	return model.TreeName(id)
}

// ShardName resuelve el nombre del fragmento de estadísticas (LoL).
func (s *Session) ShardName(id int) string {
	if n, ok := ddragon.ShardName(id); ok {
		return n
	}
	return i18n.Pickf("Fragmento %d", "Shard %d", id)
}

// Loader configura las fuentes de datos de todos los juegos.
type Loader struct {
	UggDir      string // fixtures/dumps de u.gg (LoL)
	DeadlockDir string // fixtures/dumps de Deadlock (carpeta builds/)
	Providers   map[model.Game]staticdata.Provider
	// BuildLoaders permite sustituir la carga de builds por juego (p.ej.
	// el cliente de la API de Deadlock); si no, se usan los fixtures.
	BuildLoaders map[model.Game]func() ([]*model.ChampionBuilds, error)
	// SetReporter, si no es nil, conecta el aviso de progreso del
	// cargador de un juego con la UI ("124/200 · Aurelion Sol").
	SetReporter func(fn func(done, total int, name string)) bool
	// RunsLoaders trae la ruta de compra bajo demanda por juego
	// (Deadlock); nil = sin datos de ruta.
	RunsLoaders map[model.Game]RunsLoader
	// UpdateCheck, si no es nil, comprueba si hay una versión más
	// reciente. Se ejecuta UNA vez por arranque en segundo plano; nil =
	// comprobación desactivada (-no-update-check, config u offline).
	UpdateCheck func(context.Context) (UpdateInfo, error)
	// SkipArt omite la decodificación de PNG y el pre-render ASCII/half-block
	// (usado por el modo CLI rápido, que no muestra imágenes).
	SkipArt bool
	// SingleBuildLoaders loads builds only for specific champion/hero targets
	// (used by fast quick CLI and compare subcommands).
	SingleBuildLoaders map[model.Game]func(targets []QuickTargetSpec) ([]*model.ChampionBuilds, error)
	// LoLBuildLoader loads full LoL builds for a specific queue/tier option set.
	LoLBuildLoader func(LoLQueryOptions) ([]*model.ChampionBuilds, error)
	// LoLSingleBuildLoader loads targeted LoL builds for a specific queue/tier option set.
	LoLSingleBuildLoader func(targets []QuickTargetSpec, opts LoLQueryOptions) ([]*model.ChampionBuilds, error)
	// LoLMatchupLoader fetches a LoL champion-vs-enemy counter build on demand.
	LoLMatchupLoader func(MatchupRequest) (*model.ChampionBuilds, error)
	// LoLLiveFetcher polls Riot's local Live Client Data API for active match state.
	LoLLiveFetcher func(ctx context.Context) (*procmon.LiveSnapshot, error)
	// DeadlockBuildsLoader loads Deadlock community builds on demand.
	DeadlockBuildsLoader func(ctx context.Context, heroID int, search string, limit int) ([]deadlock.CommunityBuild, error)
	// DeadlockLeaderboardLoader loads Deadlock regional or hero leaderboards on demand.
	DeadlockLeaderboardLoader func(ctx context.Context, region deadlock.LeaderboardRegion, heroID int) ([]deadlock.LeaderboardEntry, error)
	// DeadlockPlayerSearchLoader searches Steam profiles active in Deadlock.
	DeadlockPlayerSearchLoader func(ctx context.Context, query string, limit int) ([]deadlock.SteamProfile, error)
	// DeadlockPlayerProfileLoader loads a Deadlock player profile by SteamID3.
	DeadlockPlayerProfileLoader func(ctx context.Context, accountID int64) (*deadlock.PlayerProfile, error)
}

// loadBuilds resuelve la fuente de builds crudos de un juego.
func (l Loader) loadBuilds(g model.Game, opts LoLQueryOptions) ([]*model.ChampionBuilds, error) {
	if g == model.GameLoL && l.LoLBuildLoader != nil {
		return l.LoLBuildLoader(opts.effective())
	}
	if fn := l.BuildLoaders[g]; fn != nil {
		return fn()
	}
	switch g {
	case model.GameDeadlock:
		return deadlock.LoadDir(l.DeadlockDir)
	default:
		return ugg.LoadDir(l.UggDir)
	}
}

// LoadSession ejecuta la carga completa de un juego: fixtures/dumps →
// limpieza Wilson → enriquecimiento con nombres estáticos → pre-render
// de iconos a half-blocks truecolor. Los fallos parciales (nombres,
// iconos) se degradan con fallbacks; solo un fallo de datos crudos es
// fatal. El arte se pre-renderiza aquí (una vez) y View() solo pega
// strings.
func LoadSession(g model.Game, l Loader) (*Session, error) {
	return LoadSessionWithOptions(g, LoLQueryOptions{}, l)
}

// LoadSessionWithOptions loads a full game session using explicit LoL queue/tier options.
func LoadSessionWithOptions(g model.Game, opts LoLQueryOptions, l Loader) (*Session, error) {
	eff := opts.effective()
	cbs, err := l.loadBuilds(g, eff)
	if err != nil {
		return nil, err
	}
	return buildSessionFromRawOpts(g, eff, cbs, l), nil
}

func buildSessionFromRaw(g model.Game, cbs []*model.ChampionBuilds, l Loader) *Session {
	return buildSessionFromRawOpts(g, LoLQueryOptions{}, cbs, l)
}

func buildSessionFromRawOpts(g model.Game, opts LoLQueryOptions, cbs []*model.ChampionBuilds, l Loader) *Session {
	eff := opts.effective()
	s := &Session{
		Game:        g,
		ChampionArt: map[string]champArt{},
		ItemArt:     map[artKey]string{},
		RuneArt:     map[artKey]string{},
	}
	if g == model.GameLoL {
		s.Queue = eff.Queue
		s.Tier = eff.Tier
		s.MatchupLoader = l.LoLMatchupLoader
	}
	if g == model.GameDeadlock {
		s.CommunityBuilds = map[int][]deadlock.CommunityBuild{}
		s.CommunityBuildsLoader = l.DeadlockBuildsLoader
	}
	// Enriquecimiento tolerante a fallos.
	if p := l.Providers[g]; p != nil {
		s.Provider = p
		s.Version, _ = p.Version()
		// Clave de vigencia de las builds híbridas: si el parche o la
		// fuente cambian, las builds guardadas dejan de usarse.
		s.HybridKey = hybridKeyFor(s.Version, "")
		if heroes, err := p.Heroes(); err == nil {
			s.Names.Heroes = heroes
			s.Names.HeroNameByID = make(map[int]string, len(heroes))
			for _, h := range heroes {
				if h.ID != 0 {
					s.Names.HeroNameByID[h.ID] = h.Name
				}
			}
			for _, cb := range cbs {
				if h, ok := heroes[cb.ChampionKey]; ok {
					cb.ChampionName = h.Name
				}
			}
			// Los cruces (matchups/sinergias) incluyen héroes jugables
			// marcados in_development que el roster no lista; si el
			// proveedor resuelve el id→nombre completo, gana.
			if hb, ok := p.(staticdata.HeroNamesByIDProvider); ok {
				if byID := hb.HeroNamesByID(); len(byID) > 0 {
					s.Names.HeroNameByID = byID
				}
			}
		}
		s.Names.Items, _ = p.Items()
		s.Names.Runes, s.Names.Trees, _ = p.Runes()
		// Hechizos de invocador (LoL): nombres vía Data Dragon, con
		// fallo tolerado (la UI muestra "Hechizo 4" como fallback).
		if sp, ok := p.(staticdata.SummonerSpellsProvider); ok {
			if m, err := sp.SummonerSpells(); err == nil {
				s.Names.SpellNames = m
			}
		}
		// Metadatos de ítem (tier/categoría/coste/descripción) si la
		// fuente los trae.
		if dp, ok := p.(staticdata.ItemDetailsProvider); ok {
			s.ItemMeta, _ = dp.ItemDetails()
		}
		// Catálogo de objetos con metadatos (LoL): alimenta el
		// planificador de rutas. Reutiliza la MISMA caché de Data
		// Dragon que Items(), así que no añade peticiones.
		if ic, ok := p.(interface {
			ItemCatalog() (map[int]lolitems.Item, error)
		}); ok {
			if cat, err := ic.ItemCatalog(); err == nil && len(cat) > 0 {
				s.ItemCatalog = cat
			}
		}
		// Origen de los datos, para no servir datos viejos en silencio.
		if fp, ok := p.(staticdata.FreshnessProvider); ok {
			s.DataKind, s.DataAge, _ = fp.DataState()
		}
		if op, ok := p.(interface{ Omitted() int }); ok {
			s.Omitted = op.Omitted()
		}
	}
	// Ruta de compra bajo demanda (Deadlock): el loader vive en la
	// sesión y el detalle dispara la carga al abrir el héroe.
	if rl := l.RunsLoaders[g]; rl != nil {
		s.Runs = rl
		// El mismo adaptador sirve la build híbrida cuando lo implementa.
		if bl, ok := rl.(BuildLoader); ok {
			s.HybridLoader = bl
		}
	}

	// En Deadlock el ranking global de Wilson elige casi siempre
	// ítems tardíos (sesgo de supervivencia): se dejan pasar todos los
	// que superan el filtro y la UI rankea el top por fase de compra.
	optsClean := clean.Options{}
	if g == model.GameDeadlock {
		optsClean.MaxItems = 9999 // sin tope global: el corte es por fase
	}
	s.Builds = clean.BuildAll(cbs, optsClean)
	roles := game.For(g).Roles
	if g == model.GameLoL && eff.Queue == model.QueueARAM {
		roles = []model.Role{model.RoleAll}
	}
	s.Champions = groupByChampion(s.Builds, s.Names.Heroes, roles)

	// Pre-render de arte: mini half-block para la cabecera y variantes
	// ASCII grandes (color con bordes/dither y mono con tinte dorado)
	// para el toggle `a`. Ítems: half-blocks para las tarjetas (todas
	// las core y las botas).
	if p := l.Providers[g]; p != nil && !l.SkipArt {
		const itemCols = 12
		for _, e := range s.Champions {
			raw, err := p.ChampionIcon(e.Key)
			if err != nil {
				continue
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				continue
			}
			subject := imgrender.Crop(img, 0.9)
			mono := imgrender.DefaultASCII
			mono.Color = false
			mono.Tint = imgrender.GoldTint
			s.ChampionArt[e.Key] = champArt{
				Mini:  imgrender.RenderAspect(imgrender.AutoContrast(imgrender.Crop(img, 0.85)), 12, panelBg),
				ASCII: imgrender.ASCII(subject, 20, panelBg, imgrender.DefaultASCII),
				Mono:  imgrender.ASCII(subject, 20, panelBg, mono),
			}
		}
		for _, b := range s.Builds {
			for _, it := range b.CoreItems {
				s.renderItemArt(p, it.ID, itemCols)
			}
			for _, it := range b.Boots {
				s.renderItemArt(p, it.ID, itemCols)
			}
			// El ward recomendado también merece su icono: sin esto cae
			// al fallback (la inicial) en la sección WARD.
			for _, it := range b.Wards {
				s.renderItemArt(p, it.ID, itemCols)
			}
		}
	}
	return s
}

// groupByChampion agrupa builds por campeón/héroe, ordena los roles en
// el orden canónico del juego y los nombres alfabéticamente.
func groupByChampion(builds []*model.CleanBuild, heroes map[string]staticdata.HeroInfo, roles []model.Role) []*ChampEntry {
	idx := map[string]*ChampEntry{}
	var out []*ChampEntry
	for _, b := range builds {
		e, ok := idx[b.ChampionKey]
		if !ok {
			e = &ChampEntry{Key: b.ChampionKey, ByRole: map[model.Role]*model.CleanBuild{}}
			idx[b.ChampionKey] = e
			out = append(out, e)
		}
		e.ByRole[b.Role] = b
	}
	for _, e := range out {
		if h, ok := heroes[e.Key]; ok {
			e.Name, e.Title = h.Name, h.Title
		} else {
			e.Name = e.Key
		}
		for _, r := range roles {
			if _, ok := e.ByRole[r]; ok {
				e.Roles = append(e.Roles, r)
			}
		}
		if len(e.Roles) == 0 && e.ByRole[model.RoleAll] != nil {
			e.Roles = []model.Role{model.RoleAll}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ─── modelo raíz ───────────────────────────────────────────────────

type screen int

const (
	screenPick screen = iota
	screenLoading
	screenList
	screenDetail
	screenCompare
	screenItemSearch
	screenLiveHUD
	screenLeaderboard
	screenPlayerProfile
)

type detailSnapshot struct {
	champKey string
	roleIdx  int
	tab      int
}

type sessionKey struct {
	Game  model.Game
	Queue model.Queue
	Tier  model.Tier
}

func makeSessionKey(g model.Game, q model.Queue, t model.Tier) sessionKey {
	if g == model.GameLoL {
		return sessionKey{Game: g, Queue: q.Effective(), Tier: t.Effective()}
	}
	return sessionKey{Game: g}
}

type sessionLoadedMsg struct {
	game    model.Game
	queue   model.Queue
	tier    model.Tier
	session *Session
	err     error
}

// progressMsg informa del progreso de la carga en paralelo: cuántas
// páginas van (Done de Total) y cuál se acaba de resolver.
type progressMsg struct {
	Done, Total int
	Name        string
}

// progressCh transporta el progreso desde el cargador (que corre en su
// propia goroutine) hasta el bucle de Bubble Tea.
type progressCh chan progressMsg

// waitProgress espera el siguiente aviso. Se reemite tras cada uno:
// Bubble Tea no lee un canal por su cuenta.
func waitProgress(ch progressCh) tea.Cmd {
	return func() tea.Msg {
		m, ok := <-ch
		if !ok {
			return nil
		}
		return m
	}
}

// App es el modelo raíz de Bubble Tea: selector de juego → carga →
// lista → detalle, con overlay de ayuda (?), avisos temporales (toasts)
// y esc que sube un nivel en cada capa.
type App struct {
	screen        screen
	spinner       spinner.Model
	pickIdx       int
	list          buildList
	detail        detailView
	compare       compareView
	itemSearch    itemSearchView
	detailHistory []detailSnapshot
	session       *Session
	sessions      map[sessionKey]*Session // sesiones ya cargadas: reentrar es instantáneo
	errMsg        string
	failedGame    model.Game
	width         int
	height        int
	status        string
	loader        Loader
	help          help.Model
	showHelp      bool
	palette       paletteModel
	toast         string
	toastID       int             // id del aviso vigente (ver toastCmd)
	progress      progressCh      // avisos de la carga en curso (nil si ninguna)
	done          int             // páginas resueltas de la carga en curso
	total         int             // páginas totales de la carga en curso
	cfg           config.Config   // preferencias persistentes
	monCtx        context.Context // contexto del monitor de juegos
	monStop       context.CancelFunc
	monCh         chan procmon.Event
	detected      model.Game // juego activo según el monitor ("" = ninguno)
	detectedChamp string     // personaje detectado en el juego activo
	// update es la actualización disponible, si la comprobación en
	// segundo plano encontró una versión superior. nil = sin aviso.
	update *UpdateInfo
	// updateChecked evita repetir la comprobación en cada re-entrada.
	updateChecked bool
	// lolQueue and lolTier hold the selected LoL mode and Elo bracket.
	lolQueue       model.Queue
	lolTier        model.Tier
	reopenChampKey string
	// startGame/startChamp/startRole/startEnemy allow jumping straight into a
	// game, champion detail, or /vs/ matchup build at startup.
	startGame      model.Game
	startChamp     string
	startRole      model.Role
	startEnemy     string
	startEnemyRole model.Role
	startLiveHUD   bool
	startLBRegion  deadlock.LeaderboardRegion
	startLBHero    string
	startPlayer    string
	liveSnap       *procmon.LiveSnapshot
	liveErr        string
	liveHUD        liveHUDView
	liveReturn     screen
	livePolling    bool
	leaderboard    leaderboardView
	lbReturn       screen
	playerProfile  playerProfileView
	playerReturn   screen
}

// UpdateInfo describe una versión más reciente publicada.
type UpdateInfo struct {
	Version string // "0.2.1"
	URL     string // enlace oficial, ya validado; "" = sin abrir
}

// updateAvailableMsg llega cuando la comprobación en segundo plano
// termina. Update=false significa "sin novedades o sin datos".
type updateAvailableMsg struct {
	Info   UpdateInfo
	Update bool
}

// checkUpdateCmd lanza la comprobación en una goroutine de Bubble Tea:
// no bloquea la primera pantalla.
func checkUpdateCmd(fn func(context.Context) (UpdateInfo, error)) tea.Cmd {
	return func() tea.Msg {
		if fn == nil {
			return updateAvailableMsg{}
		}
		// El timeout real vive en updatecheck; el contexto permite
		// cancelar si la app se cierra antes.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		info, err := fn(ctx)
		if err != nil || info.Version == "" {
			// Silencio: un fallo de red nunca es asunto del usuario.
			return updateAvailableMsg{}
		}
		return updateAvailableMsg{Info: info, Update: true}
	}
}

func NewApp(loader Loader) App {
	sp := spinner.New(spinner.WithSpinner(spinner.Dot))
	sp.Style = stLogo
	h := help.New()
	h.Styles.ShortKey = stValue
	h.Styles.ShortDesc = stDim
	h.Styles.FullKey = stValue
	h.Styles.FullDesc = stDim
	h.Styles.FullSeparator = stDim
	cfg := config.Load()
	q := model.QueueRanked
	if pq, ok := model.ParseQueue(cfg.LoLQueue); ok {
		q = pq
	}
	t := model.TierEmeraldPlus
	if pt, ok := model.ParseTier(cfg.LoLTier); ok {
		t = pt
	}
	app := App{
		screen:   screenPick,
		spinner:  sp,
		list:     newBuildList(),
		loader:   loader,
		sessions: map[sessionKey]*Session{},
		help:     h,
		cfg:      cfg,
		lolQueue: q,
		lolTier:  t,
	}
	// Restaurar el último juego en el selector.
	for i, g := range game.All {
		if string(g.ID) == app.cfg.LastGame {
			app.pickIdx = i
		}
	}
	return app
}

// WithLoLOptions overrides the initial LoL queue and Elo tier bracket.
func (a App) WithLoLOptions(q model.Queue, t model.Tier) App {
	if q != "" {
		a.lolQueue = q.Effective()
	}
	if t != "" {
		a.lolTier = t.Effective()
	}
	return a
}

// WithStartMatchup schedules a counter-build fetch once the startup champion opens.
func (a App) WithStartMatchup(enemyQuery string, enemyRole model.Role) App {
	a.startEnemy = strings.TrimSpace(enemyQuery)
	a.startEnemyRole = enemyRole
	return a
}

// WithStartLiveHUD opens the LoL Live Match HUD immediately on startup.
func (a App) WithStartLiveHUD() App {
	a.startLiveHUD = true
	a.liveReturn = screenPick
	a.screen = screenLiveHUD
	a.livePolling = true
	return a
}

// WithStartLeaderboard opens the Deadlock leaderboard screen on startup.
func (a App) WithStartLeaderboard(region deadlock.LeaderboardRegion, heroQuery string) App {
	if region == "" {
		region = deadlock.RegionNAmerica
	}
	a.startLBRegion = region
	a.startLBHero = strings.TrimSpace(heroQuery)
	a.lbReturn = screenPick
	a.leaderboard = leaderboardView{region: region, loading: true}
	a.screen = screenLeaderboard
	return a
}

// WithStartPlayer opens the Deadlock player profile screen on startup.
func (a App) WithStartPlayer(query string) App {
	a.startPlayer = strings.TrimSpace(query)
	a.playerReturn = screenPick
	a.playerProfile = playerProfileView{searching: a.startPlayer == "", query: a.startPlayer, loading: a.startPlayer != ""}
	a.screen = screenPlayerProfile
	return a
}

// WithStartTarget configures App to load g immediately on startup and,
// when champQuery is non-empty, jump straight into that champion/hero detail.
func (a App) WithStartTarget(g model.Game, champQuery string, role model.Role) App {
	if g == "" {
		return a
	}
	a.startGame = g
	a.startChamp = strings.TrimSpace(champQuery)
	a.startRole = role
	for i, spec := range game.All {
		if spec.ID == g {
			a.pickIdx = i
			break
		}
	}
	a.screen = screenLoading
	a.status = i18n.Pickf("cargando %s…", "loading %s…", g.DisplayName())
	return a
}

// ─── atajos y ayuda ────────────────────────────────────────────────

var (
	keyOpen   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "abrir"))
	keyDetail = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "detalle"))
	keyNav    = key.NewBinding(key.WithKeys("up", "down", "left", "right", "k", "j", "h", "l"), key.WithHelp("←↑↓→ hjkl", "tarjeta"))
	keyFilter = key.NewBinding(key.WithKeys("/"), key.WithHelp("escribe", "filtrar"))
	// Siete pestañas en LoL (cuatro en Deadlock): la ayuda ya no puede
	// decir "1-3". El binding base cubre las cuatro de Deadlock; LoL usa
	// keyTabLol para anunciar el rango correcto.
	keyTab = key.NewBinding(
		key.WithKeys("tab", "1", "2", "3", "4"),
		key.WithHelp("tab/1-4", "pestaña"))
	keyTabLol = key.NewBinding(
		key.WithKeys("tab", "1", "2", "3", "4", "5", "6", "7"),
		key.WithHelp("tab/1-7", "pestaña"))
	keyRole     = key.NewBinding(key.WithKeys("r", "R", "[", "]"), key.WithHelp("r/R", "rol"))
	keyArt      = key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "retrato"))
	keyHelp     = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "ayuda"))
	keyBack     = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "volver"))
	keyGame     = key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "juego"))
	keyReload   = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "recargar"))
	keyQuit     = key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "salir"))
	keyQuitList = key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "salir"))
	keyMonitor  = key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "monitor de juegos"))
	keySort     = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "orden"))
	keyPick     = key.NewBinding(key.WithKeys("left", "right", "up", "down"), key.WithHelp("←→", "elegir"))
	keyListNav  = key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑↓", "navegar"))
	// M conmuta el inventario de BOTTOM antes/después de la misión.
	keyMission = key.NewBinding(key.WithKeys("M"), key.WithHelp("M", "misión"))
)

func bind(keys []string, helpKey, esDesc, enDesc string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(helpKey, i18n.Pick(esDesc, enDesc)))
}

// shortHelp devuelve los atajos útiles según pantalla y pestaña: nada
// de una lista fija que no aplica.
func (a App) shortHelp() []key.Binding {
	open := bind([]string{"enter"}, "enter", "abrir", "open")
	detail := bind([]string{"enter"}, "enter", "detalle", "details")
	nav := bind([]string{"up", "down", "left", "right", "k", "j", "h", "l"}, "←↑↓→", "tarjeta", "card")
	filter := bind([]string{"/"}, i18n.Pick("escribe", "type"), "filtrar", "filter")
	paletteKey := bind([]string{"ctrl+k"}, "ctrl+k", "acciones", "actions")
	tab := bind([]string{"tab", "1", "2", "3", "4"}, "tab/1-4", "pestaña", "tab")
	tabLol := bind([]string{"tab", "1", "2", "3", "4", "5", "6", "7"}, "tab/1-7", "pestaña", "tab")
	role := bind([]string{"r", "R"}, "r", "rol", "role")
	hlp := bind([]string{"?"}, "?", "ayuda", "help")
	back := bind([]string{"esc"}, "esc", "volver", "back")
	quit := bind([]string{"q", "ctrl+c"}, "q", "salir", "quit")
	monitor := bind([]string{"m"}, "m", "monitor", "monitor")
	sortKey := bind([]string{"tab"}, "tab", "orden", "sort")
	pick := bind([]string{"left", "right", "up", "down"}, "←→", "elegir", "select")
	listNav := bind([]string{"up", "down"}, "↑↓", "elegir", "select")

	switch a.screen {
	case screenPick:
		return []key.Binding{pick, open, monitor, hlp, quit}
	case screenList:
		return []key.Binding{filter, open, sortKey, paletteKey, hlp}
	case screenDetail:
		tabKey := tab
		if a.detail.session != nil && a.detail.session.Game == model.GameLoL {
			tabKey = tabLol
		}
		if a.detail.tab == 0 {
			return []key.Binding{nav, detail, tabKey, paletteKey, back}
		}
		if a.detail.isMatchupsTab() {
			rival := bind([]string{"enter"}, "enter", "rival", "jump")
			if a.detail.session != nil && a.detail.session.Game == model.GameLoL && a.detail.session.Queue.Effective() == model.QueueRanked {
				vsBuild := bind([]string{"b"}, "b", "vs build", "vs build")
				return []key.Binding{nav, rival, vsBuild, paletteKey, back}
			}
			return []key.Binding{nav, rival, paletteKey, back, hlp}
		}
		if a.detail.session != nil && a.detail.session.Game == model.GameLoL {
			return []key.Binding{tabKey, role, paletteKey, back, hlp}
		}
		return []key.Binding{tabKey, paletteKey, back, hlp}
	case screenCompare:
		if a.compare.picking {
			return []key.Binding{filter, bind([]string{"enter"}, "enter", "elegir", "select"), back}
		}
		return []key.Binding{
			bind([]string{"r", "R"}, "r/R", "rol izq", "left role"),
			bind([]string{"[", "]"}, "[/]", "rol der", "right role"),
			bind([]string{"x"}, "x", "invertir", "swap"),
			paletteKey,
			back,
		}
	case screenItemSearch:
		return []key.Binding{
			bind([]string{"/"}, i18n.Pick("escribe", "type"), "ítem", "item"),
			listNav,
			open,
			bind([]string{"tab"}, "tab", "otro", "next"),
			back,
		}
	case screenLiveHUD:
		return []key.Binding{
			listNav,
			bind([]string{"b"}, "b", "counter", "counter"),
			bind([]string{"o"}, "o", "tu build", "your build"),
			bind([]string{"r"}, "r", "actualizar", "refresh"),
			back,
		}
	case screenLeaderboard:
		return []key.Binding{
			listNav,
			bind([]string{"1", "2", "3", "4", "5", "[", "]"}, "1-5", "región", "region"),
			bind([]string{"enter"}, "enter", "perfil", "profile"),
			bind([]string{"h"}, "h", "global", "global"),
			back,
		}
	case screenPlayerProfile:
		if a.playerProfile.searching {
			return []key.Binding{
				bind([]string{"/"}, i18n.Pick("escribe", "type"), "buscar", "search"),
				listNav,
				bind([]string{"enter"}, "enter", "abrir", "open"),
				back,
			}
		}
		return []key.Binding{
			bind([]string{"/"}, "/", "buscar", "search"),
			bind([]string{"tab", "1", "2", "3"}, "tab/1-3", "vista", "tab"),
			bind([]string{"s", "*"}, "s", "guardar", "save"),
			paletteKey,
			back,
		}
	}
	return []key.Binding{hlp, quit}
}

// fullHelp agrupa todos los atajos para el overlay ?.
func (a App) fullHelp() [][]key.Binding {
	detail := bind([]string{"enter"}, "enter", "detalle", "details")
	nav := bind([]string{"up", "down", "left", "right", "k", "j", "h", "l"}, "←↑↓→ hjkl", "tarjeta", "card")
	listNav := bind([]string{"up", "down"}, "↑↓", "navegar", "navigate")
	filter := bind([]string{"/"}, i18n.Pick("escribe", "type"), "filtrar", "filter")
	roleFilt := bind([]string{"0", "1", "2", "3", "4", "5", "[", "]"}, "0-5/[]", "rol (lista)", "role filter")
	fav := bind([]string{"*", "f"}, "*/f", "favorito", "favorite")
	favOnly := bind([]string{"ctrl+f"}, "ctrl+f", "solo fav", "favs only")
	tab := bind([]string{"tab", "1", "2", "3", "4"}, "tab/1-4", "pestaña", "tab")
	role := bind([]string{"r", "R", "[", "]"}, "r/R", "rol", "role")
	art := bind([]string{"a"}, "a", "retrato", "portrait")
	copyKey := bind([]string{"y"}, "y", "copiar", "copy")
	exportKey := bind([]string{"e"}, "e", "exportar", "export")
	cmp := bind([]string{"c", "="}, "c/=", "comparar", "compare")
	itemFind := bind([]string{":", "w"}, ":/w", "buscar ítem", "item lookup")
	pick := bind([]string{"left", "right", "up", "down"}, "←→", "elegir", "select")
	gameKey := bind([]string{"g"}, "g", "juego", "game")
	reload := bind([]string{"r"}, "r", "recargar", "reload")
	monitor := bind([]string{"m"}, "m", "monitor de juegos", "match monitor")
	hlp := bind([]string{"?"}, "?", "ayuda", "help")
	back := bind([]string{"esc"}, "esc", "volver", "back")
	quit := bind([]string{"q", "ctrl+c"}, "q", "salir", "quit")
	return [][]key.Binding{
		{nav, detail, listNav, filter, roleFilt},
		{tab, role, art, fav, favOnly, pick},
		{copyKey, exportKey, cmp, itemFind},
		{gameKey, reload, monitor, hlp, back, quit},
	}
}

// ─── toasts ────────────────────────────────────────────────────────

// toastMsg lleva un id: cada aviso invalida el borrado del anterior.
// Sin él, pulsar `a` dos veces en menos de 1,5 s borraba el segundo
// aviso con el temporizador del primero.
type toastMsg struct {
	id   int
	text string
}

type clearToastMsg struct{ id int }

var toastSeq int

func toastCmd(s string) tea.Cmd {
	toastSeq++
	id := toastSeq
	return tea.Batch(
		func() tea.Msg { return toastMsg{id: id, text: s} },
		tea.Tick(1500*time.Millisecond, func(time.Time) tea.Msg { return clearToastMsg{id: id} }),
	)
}

func loadSessionCmd(g model.Game, opts LoLQueryOptions, l Loader, ch progressCh) tea.Cmd {
	eff := opts.effective()
	return func() tea.Msg {
		if ch != nil && l.SetReporter != nil {
			// Envío sin bloquear: si la UI va lenta, se pierde un aviso
			// de progreso, nunca la carga.
			l.SetReporter(func(done, total int, name string) {
				select {
				case ch <- progressMsg{Done: done, Total: total, Name: name}:
				default:
				}
			})
		}
		s, err := LoadSessionWithOptions(g, eff, l)
		return sessionLoadedMsg{game: g, queue: eff.Queue, tier: eff.Tier, session: s, err: err}
	}
}

// startLoad abre el canal de progreso y lanza la carga con su escucha.
// Devuelve el App actualizado, porque guarda el canal abierto.
func (a App) startLoad(g model.Game) (App, tea.Cmd) {
	return a.startLoadWithOptions(g, a.lolQueue, a.lolTier)
}

func (a App) startLoadWithOptions(g model.Game, q model.Queue, t model.Tier) (App, tea.Cmd) {
	ch := make(progressCh, 32)
	a.progress = ch
	a.done, a.total = 0, 0
	return a, tea.Batch(loadSessionCmd(g, LoLQueryOptions{Queue: q, Tier: t}, a.loader, ch), waitProgress(ch))
}

func (a App) startLoadLoL(q model.Queue, t model.Tier) (App, tea.Cmd) {
	return a.startLoadWithOptions(model.GameLoL, q, t)
}

func (a App) switchLoLOptions(q model.Queue, t model.Tier) (App, tea.Cmd) {
	q = q.Effective()
	t = t.Effective()
	a.lolQueue = q
	a.lolTier = t
	a.cfg.LoLQueue = string(q)
	a.cfg.LoLTier = string(t)
	a.cfg.Save()

	if a.screen == screenDetail && a.detail.champ != nil {
		a.reopenChampKey = a.detail.champ.Key
	} else {
		a.reopenChampKey = ""
	}

	key := makeSessionKey(model.GameLoL, q, t)
	if s, ok := a.sessions[key]; ok {
		a.session = s
		a.list.LoadSession(s, a.cfg.SortMode)
		a.list.SetFavorites(a.cfg.FavoritesFor(string(model.GameLoL)))
		if q == model.QueueARAM {
			a.list.SetRoleFilter("")
		}
		a.resizeList()
		a.status = statusLine(s)
		var artCmd tea.Cmd
		if a.reopenChampKey != "" {
			rk := a.reopenChampKey
			a.reopenChampKey = ""
			if ch := a.findChampByKey(rk); ch != nil {
				a.detailHistory = nil
				a.openDetailEntry(ch, ch.MainRoleIdx(), 0, false)
				artCmd = tea.Batch(a.detail.artCmd(), runsCmdFor(a), hybridCmdFor(a))
			} else {
				a.screen = screenList
			}
		} else {
			a.screen = screenList
		}
		return a, tea.Batch(artCmd, toastCmd("LoL: "+q.ShortLabel()+" · "+t.ShortLabel()))
	}

	a.status = i18n.Pickf("cargando LoL %s · %s…", "loading LoL %s · %s…", q.ShortLabel(), t.ShortLabel())
	a.screen = screenLoading
	var cmd tea.Cmd
	a, cmd = a.startLoadLoL(q, t)
	return a, tea.Batch(cmd, a.spinner.Tick)
}

func (a App) startMatchupLoad(enemyID int, enemyKey, enemyName string, enemyRole model.Role) (App, tea.Cmd) {
	if a.session == nil || a.session.Game != model.GameLoL || a.detail.champ == nil {
		return a, nil
	}
	if a.session.Queue.Effective() == model.QueueARAM {
		return a, toastCmd(i18n.Pick(
			"Las builds contra rival son solo en Ranked",
			"Counter builds are Ranked-only",
		))
	}
	base := a.detail.baseBuild()
	if base == nil {
		return a, nil
	}
	if enemyName == "" {
		if n := a.session.Names.HeroNameByID[enemyID]; n != "" {
			enemyName = n
		} else if h, ok := a.session.Names.Heroes[enemyKey]; ok && h.Name != "" {
			enemyName = h.Name
		} else {
			enemyName = enemyKey
		}
	}
	tier := a.session.Tier.Effective()
	key := matchupCacheKey{
		ChampKey:  a.detail.champ.Key,
		Role:      base.Role,
		EnemyKey:  enemyKey,
		EnemyRole: enemyRole,
		Tier:      tier,
	}
	if a.session.MatchupBuilds != nil {
		if cached, ok := a.session.MatchupBuilds[key]; ok && cached != nil {
			a.detail.setMatchupBuild(cached)
			a.detail.sync()
			return a, tea.Batch(a.detail.artCmd(), toastCmd(i18n.Pick("Build vs ", "Counter vs ")+enemyName))
		}
	}
	req := MatchupRequest{
		ChampID:   base.ChampionID,
		ChampKey:  a.detail.champ.Key,
		Role:      base.Role,
		EnemyID:   enemyID,
		EnemyKey:  enemyKey,
		EnemyRole: enemyRole,
		Tier:      tier,
	}
	a.detail.matchupLoading = enemyName
	a.detail.matchupLoadKey = key
	a.detail.matchupErr = ""
	a.detail.sync()
	return a, loadMatchupCmd(a.session.MatchupLoader, req, key)
}

func (a *App) maybeLoadCommunityBuilds(force bool) tea.Cmd {
	if a.session == nil || a.session.Game != model.GameDeadlock || !a.detail.isCommunityTab() {
		return nil
	}
	hid := a.detail.heroID()
	if hid <= 0 {
		return nil
	}
	if a.session.CommunityBuilds == nil {
		a.session.CommunityBuilds = map[int][]deadlock.CommunityBuild{}
	}
	if !force {
		if _, cached := a.session.CommunityBuilds[hid]; cached {
			a.detail.commBuilds = a.session.CommunityBuilds[hid]
			a.detail.commLoading = false
			a.detail.commErr = ""
			a.detail.sync()
			return nil
		}
		if a.detail.commLoading {
			return nil
		}
	}
	loader := a.session.CommunityBuildsLoader
	if loader == nil {
		loader = a.loader.DeadlockBuildsLoader
	}
	a.detail.commLoading = true
	a.detail.commErr = ""
	a.detail.sync()
	return loadCommunityBuildsCmd(loader, hid, "", 10)
}

func (a App) openLiveHUD(returnTo screen) (App, tea.Cmd) {
	if returnTo != screenLiveHUD {
		a.liveReturn = returnTo
	}
	a.screen = screenLiveHUD
	a.liveHUD.clamp(0)
	if a.liveSnap != nil {
		a.liveHUD.clamp(len(a.liveSnap.Enemies))
	}
	var cmds []tea.Cmd
	if a.loader.LoLLiveFetcher != nil {
		cmds = append(cmds, fetchLiveSnapCmd(a.loader.LoLLiveFetcher))
		if !a.livePolling {
			a.livePolling = true
			cmds = append(cmds, livePollTickCmd())
		}
	}
	return a, tea.Batch(cmds...)
}

func (a App) openLeaderboard(region deadlock.LeaderboardRegion, heroID int, heroName string, returnTo screen) (App, tea.Cmd) {
	if returnTo != screenLeaderboard {
		a.lbReturn = returnTo
	}
	if region == "" {
		if r, ok := deadlock.ParseRegion(a.cfg.DeadlockRegion); ok {
			region = r
		} else {
			region = deadlock.RegionNAmerica
		}
	}
	a.leaderboard = leaderboardView{
		region:   region,
		heroID:   heroID,
		heroName: heroName,
		loading:  true,
	}
	a.screen = screenLeaderboard
	return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, region, heroID)
}

func (a App) openPlayerProfile(accountID int64, searchQuery string, returnTo screen) (App, tea.Cmd) {
	if returnTo != screenPlayerProfile {
		a.playerReturn = returnTo
	}
	a.screen = screenPlayerProfile
	if accountID > 0 {
		a.playerProfile = playerProfileView{loading: true}
		return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, accountID)
	}
	if q := strings.TrimSpace(searchQuery); q != "" {
		if id, ok := deadlock.ParseSteamAccountID(q); ok {
			a.playerProfile = playerProfileView{loading: true}
			return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, id)
		}
		a.playerProfile = playerProfileView{searching: true, query: q, loading: true}
		return a, searchPlayersCmd(a.loader.DeadlockPlayerSearchLoader, q, 10)
	}
	if a.cfg.DeadlockAccountID > 0 {
		a.playerProfile = playerProfileView{loading: true}
		return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, a.cfg.DeadlockAccountID)
	}
	a.playerProfile = playerProfileView{searching: true}
	return a, nil
}

func (a App) Init() tea.Cmd {
	var cmds []tea.Cmd
	if a.startLiveHUD {
		a, cmd := a.openLiveHUD(screenPick)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		if a.startGame != "" {
			cmds = append(cmds, loadSessionCmd(a.startGame, LoLQueryOptions{Queue: a.lolQueue, Tier: a.lolTier}, a.loader, nil), a.spinner.Tick)
		}
	} else if a.startLBRegion != "" {
		var cmd tea.Cmd
		a, cmd = a.openLeaderboard(a.startLBRegion, 0, "", screenPick)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		if a.startGame != "" {
			cmds = append(cmds, loadSessionCmd(a.startGame, LoLQueryOptions{Queue: a.lolQueue, Tier: a.lolTier}, a.loader, nil), a.spinner.Tick)
		}
	} else if a.startPlayer != "" {
		var cmd tea.Cmd
		a, cmd = a.openPlayerProfile(0, a.startPlayer, screenPick)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		if a.startGame != "" {
			cmds = append(cmds, loadSessionCmd(a.startGame, LoLQueryOptions{Queue: a.lolQueue, Tier: a.lolTier}, a.loader, nil), a.spinner.Tick)
		}
	} else if a.startGame != "" {
		cmds = append(cmds, loadSessionCmd(a.startGame, LoLQueryOptions{Queue: a.lolQueue, Tier: a.lolTier}, a.loader, nil), a.spinner.Tick)
	}
	if !a.cfg.MonitorOff {
		cmds = append(cmds, a.startMonitor())
	}
	// Comprobación de versión: una sola vez por arranque y en paralelo
	// con el resto. Si no hay comprobador (opt-out, offline o -no-update-check)
	// no se lanza nada.
	if !a.updateChecked && a.loader.UpdateCheck != nil && !a.cfg.UpdateCheckOff {
		a.updateChecked = true
		cmds = append(cmds, checkUpdateCmd(a.loader.UpdateCheck))
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// ─── monitor de juegos ─────────────────────────────────────────────

type monEventMsg struct{ ev procmon.Event }
type monStoppedMsg struct{}

// startMonitor lanza el worker de procesos y devuelve el comando que
// escucha su canal (un mensaje por evento; se re-ancla en Update).
func (a App) startMonitor() tea.Cmd {
	ctx, stop := context.WithCancel(context.Background())
	a.monCtx, a.monStop = ctx, stop
	a.monCh = make(chan procmon.Event, 8)
	go procmon.Run(ctx, procmon.DefaultInterval, procmon.NewProcessDetector(), procmon.NewCharacterProber(), a.monCh)
	return listenMonitor(a.monCh)
}

func listenMonitor(ch chan procmon.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return monStoppedMsg{}
		}
		return monEventMsg{ev}
	}
}

// stopMonitor apaga el worker y limpia el indicador.
func (a *App) stopMonitor() {
	if a.monStop != nil {
		a.monStop()
	}
	a.monCtx, a.monStop, a.monCh = nil, nil, nil
	a.detected = ""
}

// resizeList adjusts the list pane width so wide terminals reserve room
// for the live build preview panel.
func (a *App) resizeList() {
	if a.width <= 0 || a.height <= 0 {
		return
	}
	listW, _ := listPaneWidths(a.width)
	a.list.Resize(listW, a.height)
}

func (a App) findChampByID(heroID int) *ChampEntry {
	if a.session == nil || heroID <= 0 {
		return nil
	}
	for _, c := range a.session.Champions {
		for _, b := range c.ByRole {
			if b != nil && b.ChampionID == heroID {
				return c
			}
		}
		if info, ok := a.session.Names.Heroes[c.Key]; ok && info.ID == heroID {
			return c
		}
	}
	return nil
}

func (a App) findChampByKey(key string) *ChampEntry {
	if a.session == nil || key == "" {
		return nil
	}
	for _, c := range a.session.Champions {
		if c.Key == key {
			return c
		}
	}
	return nil
}

func (a *App) openDetailEntry(champ *ChampEntry, roleIdx, tab int, pushHistory bool) {
	if champ == nil || a.session == nil {
		return
	}
	if pushHistory && a.detail.champ != nil {
		a.detailHistory = append(a.detailHistory, detailSnapshot{
			champKey: a.detail.champ.Key,
			roleIdx:  a.detail.roleIdx,
			tab:      a.detail.tab,
		})
	}
	a.detail = newDetailView(champ, a.session)
	a.detail.width = a.width
	a.detail.height = a.height
	a.detail.liveSnap = a.liveSnap
	a.detail.favorite = a.cfg.IsFavorite(string(a.session.Game), champ.Key)
	if a.cfg.ArtMode >= 0 && a.cfg.ArtMode < 3 {
		a.detail.artMode = a.cfg.ArtMode
	}
	if roleIdx >= 0 && roleIdx < len(champ.Roles) {
		a.detail.roleIdx = roleIdx
	}
	if tab >= 0 && tab < len(a.detail.tabs()) {
		a.detail.tab = tab
	}
	a.detail.clampSel()
	a.detail.sync()
	a.screen = screenDetail
	a.cfg.LastChampion = champ.Key
	if cb := a.detail.CurrentBuild(); cb != nil {
		a.cfg.LastRole = cb.Role.String()
	}
	a.cfg.LastTab = a.detail.tab
	a.cfg.SeenHint = true
	a.cfg.Save()
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = m.Width, m.Height
		a.resizeList()
		a.compare.resize(m.Width, m.Height)
		a.itemSearch.width, a.itemSearch.height = m.Width, m.Height
		a.detail.width = m.Width
		a.detail.height = m.Height
		// Cabecera de la app (1) + cabecera del detalle (variable con
		// retrato lateral) + pestañas (1) + pie (1) + aire: se calcula
		// tras el primer View con el layout real; 24 es un arranque
		// sano.
		a.detail.vp.Width = m.Width - 4
		a.detail.vp.Height = max(8, m.Height-10)
		a.help.Width = m.Width
		// El ancho de los iconos de Ruta/Alt. depende del terminal: al
		// cambiar de tramo hay que reprecargar el arte con el ancho
		// nuevo. Sin esto, redimensionar reutilizaba iconos de 3
		// columnas en una línea que ya pedía 6 (deformados o ausentes).
		var artCmd tea.Cmd
		if a.detail.tab == 1 || a.detail.tab == 2 {
			nuevo := iconColsFor(m.Width)
			if nuevo != a.detail.artCols {
				artCmd = a.detail.artCmd()
			}
		}
		return a, artCmd

	case tea.MouseMsg:
		if a.palette.open || a.showHelp || (a.screen == screenDetail && a.detail.enemyPicker.open) {
			return a, nil
		}
		// La rueda va siempre al detalle (scroll del viewport); los
		// clics, solo con el botón izquierdo.
		if a.screen == screenDetail {
			a.detail, _ = a.detail.Update(m)
			if m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
				beforeTab := a.detail.tab
				a.detail = a.detail.handleMouse(m)
				if a.detail.tab != beforeTab && a.detail.isCommunityTab() {
					return a, a.maybeLoadCommunityBuilds(false)
				}
			}
		} else if a.screen == screenLeaderboard && m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
			for _, r := range deadlock.AllRegions {
				if z := zoneMgr.Get("lb-region:" + string(r)); !z.IsZero() && z.InBounds(m) {
					a.leaderboard.region = r
					a.leaderboard.loading = true
					a.leaderboard.err = ""
					a.cfg.DeadlockRegion = string(r)
					a.cfg.Save()
					return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, r, a.leaderboard.heroID)
				}
			}
		} else if a.screen == screenList && m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft {
			if z := zoneMgr.Get("list-fav"); !z.IsZero() && z.InBounds(m) {
				if a.list.ToggleFavOnly() {
					return a, toastCmd(i18n.Pick("Solo favoritos", "Favorites only"))
				}
				return a, toastCmd(i18n.Pick("Todos", "All"))
			}
			if a.session != nil && a.session.Game == model.GameDeadlock {
				if z := zoneMgr.Get("list-dl-lb"); !z.IsZero() && z.InBounds(m) {
					return a.openLeaderboard("", 0, "", screenList)
				}
				if z := zoneMgr.Get("list-dl-player"); !z.IsZero() && z.InBounds(m) {
					return a.openPlayerProfile(0, "", screenList)
				}
			}
			if a.session != nil && a.session.Game == model.GameLoL {
				if z := zoneMgr.Get("list-lol-live"); !z.IsZero() && z.InBounds(m) {
					return a.openLiveHUD(screenList)
				}
				if z := zoneMgr.Get("list-queue"); !z.IsZero() && z.InBounds(m) {
					nextQ := model.QueueARAM
					if a.session.Queue.Effective() == model.QueueARAM {
						nextQ = model.QueueRanked
					}
					return a.switchLoLOptions(nextQ, a.lolTier)
				}
				if z := zoneMgr.Get("list-tier"); !z.IsZero() && z.InBounds(m) {
					cur := a.session.Tier.Effective()
					idx := 0
					for i, t := range model.AllTiers {
						if t == cur {
							idx = (i + 1) % len(model.AllTiers)
							break
						}
					}
					return a.switchLoLOptions(a.lolQueue, model.AllTiers[idx])
				}
				if a.session.Queue.Effective() == model.QueueRanked {
					if z := zoneMgr.Get("list-role:ALL"); !z.IsZero() && z.InBounds(m) {
						a.list.SetRoleFilter("")
						return a, toastCmd(i18n.Pick("Rol: Todos", "Role: All"))
					}
					for _, r := range model.AllRoles {
						if z := zoneMgr.Get("list-role:" + r.String()); !z.IsZero() && z.InBounds(m) {
							a.list.SetRoleFilter(r)
							return a, toastCmd(i18n.Pick("Rol: ", "Role: ") + roleShort(r))
						}
					}
				}
			}
		}

	case livePollTickMsg:
		if a.detected == model.GameLoL || a.screen == screenLiveHUD {
			var cmds []tea.Cmd
			if a.loader.LoLLiveFetcher != nil {
				cmds = append(cmds, fetchLiveSnapCmd(a.loader.LoLLiveFetcher))
			}
			cmds = append(cmds, livePollTickCmd())
			return a, tea.Batch(cmds...)
		}
		a.livePolling = false
		return a, nil

	case liveSnapLoadedMsg:
		if m.err != nil || m.snap == nil {
			if m.err != nil {
				a.liveErr = m.err.Error()
			}
			if a.detected == model.GameLoL && a.liveSnap != nil {
				a.liveSnap = nil
				a.detail.liveSnap = nil
			}
			return a, nil
		}
		a.liveErr = ""
		a.liveSnap = m.snap
		a.detail.liveSnap = m.snap
		a.detected = model.GameLoL
		if m.snap.Active.ChampionName != "" {
			a.detectedChamp = m.snap.Active.ChampionName
		} else if m.snap.Active.ChampionKey != "" {
			a.detectedChamp = m.snap.Active.ChampionKey
		}
		a.liveHUD.clamp(len(m.snap.Enemies))
		return a, nil

	case communityBuildsLoadedMsg:
		a.detail.commLoading = false
		if m.err != nil {
			a.detail.commErr = friendlyDeadlockErr(m.err)
			a.detail.sync()
			return a, toastCmd(a.detail.commErr)
		}
		if a.session != nil {
			if a.session.CommunityBuilds == nil {
				a.session.CommunityBuilds = map[int][]deadlock.CommunityBuild{}
			}
			a.session.CommunityBuilds[m.heroID] = m.builds
		}
		if a.detail.heroID() == m.heroID {
			a.detail.commBuilds = m.builds
			a.detail.commIdx = 0
			a.detail.commErr = ""
			a.detail.sync()
		}
		return a, nil

	case leaderboardLoadedMsg:
		if a.leaderboard.region != m.region || a.leaderboard.heroID != m.heroID {
			return a, nil
		}
		a.leaderboard.loading = false
		if m.err != nil {
			a.leaderboard.err = friendlyDeadlockErr(m.err)
			return a, toastCmd(a.leaderboard.err)
		}
		a.leaderboard.err = ""
		a.leaderboard.entries = m.entries
		a.leaderboard.cursor = 0
		return a, nil

	case playerSearchLoadedMsg:
		a.playerProfile.loading = false
		if m.err != nil {
			a.playerProfile.err = friendlyDeadlockErr(m.err)
			return a, toastCmd(a.playerProfile.err)
		}
		a.playerProfile.err = ""
		if len(m.profiles) == 1 && m.profiles[0].AccountID > 0 {
			a.playerProfile.closeSearch()
			a.playerProfile.loading = true
			return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, m.profiles[0].AccountID)
		}
		a.playerProfile.searchResults = m.profiles
		a.playerProfile.searchCursor = 0
		if len(m.profiles) == 0 {
			a.playerProfile.err = i18n.Pick("Sin jugadores encontrados.", "No players found.")
		}
		return a, nil

	case playerProfileLoadedMsg:
		a.playerProfile.loading = false
		if m.err != nil {
			a.playerProfile.err = friendlyDeadlockErr(m.err)
			return a, toastCmd(a.playerProfile.err)
		}
		a.playerProfile.err = ""
		a.playerProfile.profile = m.profile
		a.playerProfile.tab = 0
		a.playerProfile.heroCursor = 0
		return a, nil

	case monEventMsg:
		switch m.ev.Type {
		case procmon.Started:
			a.detected = model.Game(m.ev.Game)
			g := a.detected
			var liveCmd tea.Cmd
			if g == model.GameLoL && a.loader.LoLLiveFetcher != nil {
				liveCmd = fetchLiveSnapCmd(a.loader.LoLLiveFetcher)
				if !a.livePolling {
					a.livePolling = true
					liveCmd = tea.Batch(liveCmd, livePollTickCmd())
				}
			}
			// Desde el selector, abrir el juego detectado de una vez.
			if a.screen == screenPick {
				for i, spec := range game.All {
					if spec.ID == g {
						a.pickIdx = i
						break
					}
				}
				var cmd tea.Cmd
				a, cmd = a.startLoad(g)
				return a, tea.Batch(cmd, liveCmd, listenMonitor(a.monCh))
			}
			return a, tea.Batch(toastCmd(g.DisplayName()+i18n.Pick(" detectado", " detected")), liveCmd, listenMonitor(a.monCh))
		case procmon.Ended:
			prev := a.detected
			a.detected, a.detectedChamp = "", ""
			if prev == model.GameLoL {
				a.liveSnap = nil
				a.detail.liveSnap = nil
			}
			if prev != "" {
				return a, tea.Batch(
					toastCmd(prev.DisplayName()+i18n.Pick(" cerrado", " closed")),
					listenMonitor(a.monCh))
			}
		case procmon.Char:
			// El personaje viaja siempre detrás del Started de su juego:
			// sin juego activo no se muestra.
			if a.detected != "" && m.ev.Character != a.detectedChamp {
				a.detectedChamp = m.ev.Character
				return a, tea.Batch(
					toastCmd(i18n.Pick("Personaje detectado: ", "Character detected: ")+m.ev.Character),
					listenMonitor(a.monCh))
			}
		}
		return a, listenMonitor(a.monCh)

	case artLoadedMsg:
		// Arte de runas descargado fuera del bucle: se publica en la
		// caché de la sesión y se repinta. Si el usuario ya cambió de
		// parche o de sesión, el arte se guarda bajo SU clave (que
		// incluye parche), así que una respuesta tardía nunca pinta
		// iconos de otro parche.
		if a.session != nil {
			for k, art := range m.Art {
				a.session.putArt(k, art)
			}
			// Se recuerda el ancho con el que se acaba de cargar, pero
			// SOLO si coincide con el que la vista pide AHORA.
			//
			// Caso real: el usuario redimensiona 80 → 118 mientras la
			// descarga de 3 columnas está en vuelo. Al llegar, ese arte
			// se guarda bajo su clave (3 col), que es correcta y no pisa
			// la de 6; pero dar por cargado "el ancho vigente" haría que
			// tabArtReady creyera que 6 ya está listo y la línea se
			// quedara sin icono. Solo se marca cuando el ancho de la
			// respuesta es el vigente.
			cols := iconColsFor(a.detail.width)
			if cols != 0 && m.ArtHasWidth(cols) {
				a.detail.artCols = cols
			}
			a.detail.sync()
		}
		return a, nil

	case monStoppedMsg:
		return a, nil

	case updateAvailableMsg:
		// Aviso discreto y persistente: se guarda en el estado y el
		// usuario lo descarta con "u" o al abrirlo. Nunca interrumpe.
		if m.Update {
			a.update = &m.Info
		}
		return a, nil

	case toastMsg:
		a.toast, a.toastID = m.text, m.id
		return a, nil
	case progressMsg:
		a.done, a.total = m.Done, m.Total
		if a.screen == screenLoading {
			a.status = fmt.Sprintf("%d/%d · %s", m.Done, m.Total, m.Name)
		}
		// Se rearma: sin esto solo llegaría el primer aviso.
		return a, waitProgress(a.progress)
	case runsLoadedMsg:
		// La ruta del héroe llegó: se guarda en la sesión (vacía si
		// hubo error, para no reintentar en loop) y el detalle activo
		// se re-renderiza con los números de ruta.
		if a.session == nil || a.session.Game != model.GameDeadlock || m.ChampKey == "" {
			return a, nil
		}
		active := a.screen == screenDetail && a.detail.champ != nil && a.detail.champ.Key == m.ChampKey
		selected, hasSelection := 0, false
		if active {
			cards := a.detail.cardList()
			if a.detail.itemIdx >= 0 && a.detail.itemIdx < len(cards) {
				selected, hasSelection = cards[a.detail.itemIdx].item.ID, true
			}
		}
		if a.session.Routes == nil {
			a.session.Routes = map[string][]RouteStep{}
		}
		if a.session.RouteWhy == nil {
			a.session.RouteWhy = map[string]routeReason{}
		}
		if m.Err != nil {
			a.session.Routes[m.ChampKey] = []RouteStep{}
			a.session.RouteWhy[m.ChampKey] = classifyRunsError(m.Err)
		} else if len(m.Steps) == 0 {
			a.session.Routes[m.ChampKey] = []RouteStep{}
			a.session.RouteWhy[m.ChampKey] = routeReasonNoSample
		} else {
			a.session.Routes[m.ChampKey] = m.Steps
		}
		if active {
			if hasSelection {
				for i, card := range a.detail.cardList() {
					if card.item.ID == selected {
						a.detail.itemIdx = i
						break
					}
				}
			}
			a.detail.clampSel()
			// Preserve manual scroll, including when the popup is open.
			a.detail.scrollAnchor = a.detail.itemIdx
			a.detail.sync()
		}
		if m.Err != nil {
			return a, toastCmd(i18n.Pick("Ruta de compra no disponible", "Purchase route unavailable"))
		}
		return a, nil
	case hybridLoadedMsg:
		// La build híbrida llegó: se guarda en la sesión y el detalle
		// activo se re-renderiza conservando selección y scroll.
		if a.session == nil || a.session.Game != model.GameDeadlock || m.ChampKey == "" {
			return a, nil
		}
		if a.session.Hybrids == nil {
			a.session.Hybrids = map[string]*HybridBuildView{}
		}
		// Respuesta obsoleta: ignora sin tocar el estado vigente ni la carga en curso.
		if m.Key != a.session.HybridKey {
			return a, nil
		}
		if loading, ok := a.session.HybridLoading[m.ChampKey]; !ok || loading != m.Key {
			return a, nil
		}
		delete(a.session.HybridLoading, m.ChampKey)
		if m.Err != nil || m.Build == nil {
			// Error o resultado vacío: libera la solicitud para permitir reintentos.
			delete(a.session.Hybrids, m.ChampKey)
		} else {
			m.Build.Key = m.Key
			a.session.Hybrids[m.ChampKey] = m.Build
		}
		active := a.screen == screenDetail && a.detail.champ != nil && a.detail.champ.Key == m.ChampKey
		if active {
			selected, hasSelection := 0, false
			cards := a.detail.cardList()
			if a.detail.itemIdx >= 0 && a.detail.itemIdx < len(cards) {
				selected, hasSelection = cards[a.detail.itemIdx].item.ID, true
			}
			if hasSelection {
				for i, card := range a.detail.cardList() {
					if card.item.ID == selected {
						a.detail.itemIdx = i
						break
					}
				}
			}
			a.detail.clampSel()
			a.detail.scrollAnchor = a.detail.itemIdx
			a.detail.sync()
		}
		if m.Err != nil || m.Build == nil {
			return a, toastCmd(i18n.Pick("Build híbrida no disponible", "Hybrid build unavailable"))
		}
		return a, nil
	case clearToastMsg:
		// Solo borra si sigue vigente el aviso que lo programó.
		if m.id == a.toastID {
			a.toast = ""
		}
		return a, nil

	case openChampionByIDMsg:
		champ := a.findChampByID(m.HeroID)
		if champ == nil {
			return a, toastCmd(i18n.Pickf(
				"Sin build disponible para %s",
				"No build available for %s",
				m.Name,
			))
		}
		a.openDetailEntry(champ, champ.MainRoleIdx(), 0, true)
		return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a), a.detail.artCmd(),
			toastCmd(i18n.Pick("Abierto: ", "Opened: ")+champ.Name))

	case openItemSearchMsg:
		if a.session == nil {
			return a, nil
		}
		a.itemSearch = newItemSearchByID(a.session, m.ItemID, a.screen, a.width, a.height)
		a.screen = screenItemSearch
		return a, nil

	case matchupBuildLoadedMsg:
		if m.err != nil {
			if a.screen == screenDetail && a.detail.matchupLoadKey == m.key {
				a.detail.matchupLoading = ""
				a.detail.matchupErr = m.err.Error()
				a.detail.sync()
			}
			return a, toastCmd(m.err.Error())
		}
		if m.build == nil || a.session == nil {
			return a, nil
		}
		if m.build.Matchup != nil {
			mc := m.build.Matchup
			if mc.EnemyName == "" {
				if n := a.session.Names.HeroNameByID[mc.EnemyID]; n != "" {
					mc.EnemyName = n
				} else if h, ok := a.session.Names.Heroes[mc.EnemyKey]; ok && h.Name != "" {
					mc.EnemyName = h.Name
				} else {
					mc.EnemyName = mc.EnemyKey
				}
			}
		}
		if a.session.Provider != nil && !a.loader.SkipArt {
			const itemCols = 12
			for _, it := range m.build.CoreItems {
				a.session.renderItemArt(a.session.Provider, it.ID, itemCols)
			}
			for _, it := range m.build.Boots {
				a.session.renderItemArt(a.session.Provider, it.ID, itemCols)
			}
		}
		if a.session.MatchupBuilds == nil {
			a.session.MatchupBuilds = map[matchupCacheKey]*model.CleanBuild{}
		}
		a.session.MatchupBuilds[m.key] = m.build
		if a.screen == screenDetail && a.detail.matchupLoadKey == m.key {
			a.detail.setMatchupBuild(m.build)
			a.detail.sync()
			enemy := m.key.EnemyKey
			if m.build.Matchup != nil && m.build.Matchup.EnemyName != "" {
				enemy = m.build.Matchup.EnemyName
			}
			return a, tea.Batch(a.detail.artCmd(), toastCmd(i18n.Pick("Build vs ", "Counter vs ")+enemy))
		}
		return a, nil

	case tea.KeyMsg:
		if a.palette.open {
			if m.String() == "ctrl+c" {
				if a.monStop != nil {
					a.monStop()
				}
				return a, tea.Quit
			}
			picked, _ := a.palette.Update(m)
			if picked != nil {
				return a.execPaletteAction(picked.ID)
			}
			return a, nil
		}
		// El overlay de ayuda se cierra con cualquier tecla.
		if a.showHelp {
			a.showHelp = false
			return a, nil
		}
		if a.screen == screenDetail && a.detail.enemyPicker.open {
			if m.String() == "ctrl+c" {
				if a.monStop != nil {
					a.monStop()
				}
				return a, tea.Quit
			}
			picked, _ := a.detail.enemyPicker.Update(m)
			if picked != nil {
				return a.startMatchupLoad(picked.ID, picked.Key, picked.Name, "")
			}
			return a, nil
		}
		if a.screen == screenPlayerProfile && a.playerProfile.searching {
			if m.String() == "ctrl+c" {
				if a.monStop != nil {
					a.monStop()
				}
				return a, tea.Quit
			}
			submitQ, pickedID, closed := a.playerProfile.handleSearchKey(m)
			if closed {
				if a.playerProfile.profile == nil {
					a.screen = a.playerReturn
				}
				return a, nil
			}
			if pickedID > 0 {
				a.playerProfile.loading = true
				a.playerProfile.err = ""
				return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, pickedID)
			}
			if submitQ != "" {
				a.playerProfile.loading = true
				a.playerProfile.err = ""
				return a, searchPlayersCmd(a.loader.DeadlockPlayerSearchLoader, submitQ, 10)
			}
			return a, nil
		}
		if m.String() == "ctrl+k" && !(a.screen == screenLoading && a.errMsg == "") {
			if a.screen == screenDetail && a.detail.popupOpen() {
				a.detail.showItem = false
			}
			a.palette.openWith(a.paletteActions())
			return a, nil
		}
		if m.String() == "?" {
			a.showHelp = true
			return a, nil
		}
		switch m.String() {
		case "m":
			if a.screen == screenPick {
				a.cfg.MonitorOff = !a.cfg.MonitorOff
				a.cfg.Save()
				if a.cfg.MonitorOff {
					a.stopMonitor()
					return a, toastCmd(i18n.Pick("Monitor de juegos: desactivado", "Match monitor: off"))
				}
				cmd := a.startMonitor()
				return a, tea.Batch(cmd, toastCmd(i18n.Pick("Monitor de juegos: activo", "Match monitor: on")))
			}
		case "L":
			if a.screen == screenPick {
				return a.openLiveHUD(screenPick)
			}
		case "v":
			// Aviso de versión: "v" abre el release (si hay enlace
			// validado) y lo descarta. Es una tecla libre fuera de la
			// lista de búsqueda; "esc" se reserva para navegar/volver y
			// "u" ya pliega mejoras en Deadlock.
			if a.update != nil && a.screen != screenList && a.screen != screenItemSearch && !(a.screen == screenCompare && a.compare.picking) && !(a.screen == screenPlayerProfile && a.playerProfile.searching) {
				url := a.update.URL
				a.update = nil
				if url != "" {
					if err := openURL(url); err != nil {
						return a, toastCmd(i18n.Pick("No se pudo abrir el enlace", "Could not open link"))
					}
					return a, toastCmd(i18n.Pick("Abriendo GitHub Releases…", "Opening GitHub Releases…"))
				}
				return a, toastCmd(i18n.Pick("Aviso descartado", "Notice dismissed"))
			}
		case "V":
			// Mayúscula: descarta sin abrir nada (útil cuando el
			// navegador no está disponible).
			if a.update != nil && a.screen != screenList && a.screen != screenItemSearch && !(a.screen == screenCompare && a.compare.picking) && !(a.screen == screenPlayerProfile && a.playerProfile.searching) {
				a.update = nil
				return a, toastCmd(i18n.Pick("Aviso descartado", "Notice dismissed"))
			}
		case "ctrl+c":
			if a.monStop != nil {
				a.monStop()
			}
			return a, tea.Quit
		case "q":
			if a.screen == screenList && a.list.FilterActive() {
				break // q escribe en el filtro, no sale
			}
			if a.screen == screenPick || a.screen == screenLoading {
				if a.monStop != nil {
					a.monStop()
				}
				return a, tea.Quit
			}
		}

	case sessionLoadedMsg:
		if m.err != nil {
			a.errMsg = m.err.Error()
			a.failedGame = m.game
			a.screen = screenLoading // mantiene el panel de error
			return a, nil
		}
		q, t := m.queue, m.tier
		if m.game == model.GameLoL {
			if q == "" && m.session != nil {
				q = m.session.Queue
			}
			if t == "" && m.session != nil {
				t = m.session.Tier
			}
			q, t = q.Effective(), t.Effective()
			if m.session != nil {
				m.session.Queue = q
				m.session.Tier = t
			}
			a.lolQueue, a.lolTier = q, t
		}
		a.session = m.session
		a.sessions[makeSessionKey(m.game, q, t)] = m.session
		a.list.LoadSession(m.session, a.cfg.SortMode)
		a.list.SetFavorites(a.cfg.FavoritesFor(string(m.game)))
		if m.game == model.GameLoL && q == model.QueueARAM {
			a.list.SetRoleFilter("")
		}
		a.resizeList()
		if string(m.game) == a.cfg.LastGame {
			a.list.SelectChampion(a.cfg.LastChampion)
		}
		a.status = statusLine(m.session)
		if a.screen == screenLeaderboard && m.game == model.GameDeadlock && a.startLBHero != "" {
			hq := a.startLBHero
			a.startLBHero = ""
			key, info, _ := ResolveHeroFromCatalog(m.session.Names.Heroes, hq)
			if key != "" && info.ID > 0 {
				a.leaderboard.heroID = info.ID
				a.leaderboard.heroName = info.Name
				a.leaderboard.loading = true
				return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, a.leaderboard.region, info.ID)
			}
		}
		if a.screen == screenLiveHUD || a.screen == screenLeaderboard || a.screen == screenPlayerProfile {
			return a, nil
		}
		a.screen = screenList

		if a.reopenChampKey != "" {
			rk := a.reopenChampKey
			a.reopenChampKey = ""
			if ch := a.findChampByKey(rk); ch != nil {
				a.detailHistory = nil
				a.openDetailEntry(ch, ch.MainRoleIdx(), 0, false)
				return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a), a.detail.artCmd(),
					toastCmd("LoL: "+q.ShortLabel()+" · "+t.ShortLabel()))
			}
		}

		if a.startGame != "" && m.game == a.startGame {
			targetChamp, targetRole := a.startChamp, a.startRole
			enemyQ, enemyR := a.startEnemy, a.startEnemyRole
			a.startGame, a.startChamp, a.startRole = "", "", ""
			a.startEnemy, a.startEnemyRole = "", ""
			if targetChamp != "" {
				champ, matches := FindChampion(m.session, targetChamp)
				if champ != nil {
					a.list.SelectChampion(champ.Key)
					a.detailHistory = nil
					a.detail = newDetailView(champ, m.session)
					a.detail.width = a.width
					a.detail.height = a.height
					a.detail.liveSnap = a.liveSnap
					a.detail.favorite = a.cfg.IsFavorite(string(m.game), champ.Key)
					a.detail.applyCfg(a.cfg)
					var toast tea.Cmd
					if targetRole != "" {
						foundRole := false
						for i, r := range champ.Roles {
							if r == targetRole {
								a.detail.roleIdx = i
								foundRole = true
								break
							}
						}
						if !foundRole && len(champ.Roles) > 0 {
							avail := make([]string, 0, len(champ.Roles))
							for _, r := range champ.Roles {
								avail = append(avail, r.String())
							}
							toast = toastCmd(i18n.Pickf(
								"Rol %s no disponible (%s)",
								"Role %s unavailable (%s)",
								targetRole.String(), strings.Join(avail, ", "),
							))
						}
					}
					a.detail.sync()
					a.screen = screenDetail
					if cb := a.detail.CurrentBuild(); cb != nil {
						a.cfg.LastGame = string(m.game)
						a.cfg.LastChampion = champ.Key
						a.cfg.LastRole = cb.Role.String()
						a.cfg.LastTab = a.detail.tab
						a.cfg.SeenHint = true
						a.cfg.Save()
					}
					var matchCmd tea.Cmd
					if enemyQ != "" && m.game == model.GameLoL && q == model.QueueRanked {
						eKey, eInfo, _ := ResolveHeroFromCatalog(m.session.Names.Heroes, enemyQ)
						if eKey != "" && eInfo.ID > 0 {
							a, matchCmd = a.startMatchupLoad(eInfo.ID, eKey, eInfo.Name, enemyR)
						} else {
							toast = toastCmd(i18n.Pickf("Rival %q no encontrado", "Enemy %q not found", enemyQ))
						}
					}
					return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a), a.detail.artCmd(), matchCmd, toast)
				}
				a.list.filterBuf = targetChamp
				a.list.Model.SetFilterText(targetChamp)
				if len(matches) > 1 {
					return a, toastCmd(i18n.Pickf(
						"Varias coincidencias para %q",
						"Multiple matches for %q",
						targetChamp,
					))
				}
				return a, toastCmd(i18n.Pickf(
					"No se encontró %q",
					"%q not found",
					targetChamp,
				))
			}
		}

		return a, toastCmd(i18n.Pickf("%s listo", "%s ready", m.session.Game.DisplayName()))
	}

	var cmd tea.Cmd
	switch a.screen {
	case screenPick:
		a, cmd = a.updatePick(msg)
	case screenLoading:
		if km, ok := msg.(tea.KeyMsg); ok && a.errMsg != "" {
			switch km.String() {
			case "esc":
				a.errMsg, a.screen = "", screenPick
				a.progress = nil
				return a, nil
			case "r":
				a.errMsg = ""
				a, cmd = a.startLoad(a.failedGame)
				return a, tea.Batch(cmd, a.spinner.Tick)
			}
		}
		a.spinner, cmd = a.spinner.Update(msg)
	case screenList:
		if km, ok := msg.(tea.KeyMsg); ok {
			k := km.String()
			if !a.list.FilterActive() {
				lolRanked := a.session != nil && a.session.Game == model.GameLoL && a.session.Queue.Effective() == model.QueueRanked
				switch k {
				case "[":
					if lolRanked {
						r := a.list.CycleRoleFilter(-1)
						label := i18n.Pick("Todos", "All")
						if r != "" {
							label = roleShort(r)
						}
						return a, toastCmd(i18n.Pick("Rol: ", "Role: ") + label)
					}
				case "]":
					if lolRanked {
						r := a.list.CycleRoleFilter(1)
						label := i18n.Pick("Todos", "All")
						if r != "" {
							label = roleShort(r)
						}
						return a, toastCmd(i18n.Pick("Rol: ", "Role: ") + label)
					}
				case "0":
					if lolRanked {
						a.list.SetRoleFilter("")
						return a, toastCmd(i18n.Pick("Rol: Todos", "Role: All"))
					}
				case "1", "2", "3", "4", "5":
					if lolRanked {
						r := model.AllRoles[int(k[0]-'1')]
						a.list.SetRoleFilter(r)
						return a, toastCmd(i18n.Pick("Rol: ", "Role: ") + roleShort(r))
					}
				case "*":
					if e := a.list.SelectedChampion(); e != nil && a.session != nil {
						added := a.cfg.ToggleFavorite(string(a.session.Game), e.Key)
						a.cfg.Save()
						a.list.SetFavorites(a.cfg.FavoritesFor(string(a.session.Game)))
						if added {
							return a, toastCmd(i18n.Pickf("★ %s añadido a favoritos", "★ %s added to favorites", e.Name))
						}
						return a, toastCmd(i18n.Pickf("%s quitado de favoritos", "%s removed from favorites", e.Name))
					}
				case "ctrl+f":
					if a.list.ToggleFavOnly() {
						return a, toastCmd(i18n.Pick("Solo favoritos", "Favorites only"))
					}
					return a, toastCmd(i18n.Pick("Todos", "All"))
				case "=":
					if e := a.list.SelectedChampion(); e != nil && a.session != nil {
						roleIdx := e.MainRoleIdx()
						if rf := a.list.RoleFilter(); rf != "" {
							for i, r := range e.Roles {
								if r == rf {
									roleIdx = i
									break
								}
							}
						}
						a.compare = newCompareView(a.session, e, roleIdx, screenList, a.width, a.height)
						a.screen = screenCompare
						return a, nil
					}
				case ":":
					if a.session != nil {
						a.itemSearch = newItemSearchInteractive(a.session, screenList, a.width, a.height)
						a.screen = screenItemSearch
						return a, nil
					}
				case "tab":
					mode := a.list.CycleSort()
					a.cfg.SortMode = a.list.sortMode
					a.cfg.Save()
					return a, toastCmd(i18n.Pick("Orden: ", "Sort: ") + mode)
				}
			}
			switch k {
			case "enter":
				// Con el filtro en uso, enter abre el campeón filtrado
				// (escribir refina sin pulsar nada más).
				if e := a.list.SelectedChampion(); e != nil {
					a.detailHistory = nil
					a.detail = newDetailView(e, a.session)
					a.detail.width = a.width
					a.detail.height = a.height
					a.detail.favorite = a.cfg.IsFavorite(string(a.session.Game), e.Key)
					a.detail.applyCfg(a.cfg)
					if rf := a.list.RoleFilter(); rf != "" {
						for i, r := range e.Roles {
							if r == rf {
								a.detail.roleIdx = i
								break
							}
						}
					}
					a.detail.sync()
					a.screen = screenDetail
					a.cfg.LastChampion = e.Key
					if cb := a.detail.CurrentBuild(); cb != nil {
						a.cfg.LastRole = cb.Role.String()
					}
					a.cfg.LastTab = a.detail.tab
					a.cfg.SeenHint = true
					a.cfg.Save()
				}
				return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a))
			case "esc":
				// Primer esc cancela el filtro (lo resuelve buildList);
				// segundo esc vuelve al selector de juego.
				if a.list.FilterActive() {
					a.list, cmd = a.list.Update(msg)
					return a, cmd
				}
				a.screen = screenPick
				a.session = nil
				return a, nil
			}
		}
		a.list, cmd = a.list.Update(msg)
	case screenDetail:
		if km, ok := msg.(tea.KeyMsg); ok {
			k := km.String()
			if k == "esc" {
				// Esc sube un nivel: primero cierra el popup del ítem.
				if a.detail.popupOpen() {
					a.detail, cmd = a.detail.Update(msg)
					return a, cmd
				}
				if a.detail.matchupBuild != nil || a.detail.matchupLoading != "" || a.detail.matchupErr != "" {
					a.detail.clearMatchup()
					a.detail.sync()
					return a, toastCmd(i18n.Pick("Build general", "Standard build"))
				}
				if len(a.detailHistory) > 0 {
					last := a.detailHistory[len(a.detailHistory)-1]
					a.detailHistory = a.detailHistory[:len(a.detailHistory)-1]
					if prev := a.findChampByKey(last.champKey); prev != nil {
						a.openDetailEntry(prev, last.roleIdx, last.tab, false)
						return a, a.detail.artCmd()
					}
				}
				a.screen = screenList
				return a, nil
			}
			if !a.detail.popupOpen() && a.session != nil && a.detail.champ != nil {
				switch k {
				case "b":
					if a.session.Game == model.GameLoL {
						if a.session.Queue.Effective() == model.QueueARAM {
							return a, toastCmd(i18n.Pick(
								"Las builds contra rival son solo en Ranked",
								"Counter builds are Ranked-only",
							))
						}
						if a.detail.isMatchupsTab() {
							if ref, ok := a.detail.selectedMatchup(); ok {
								name := a.session.Names.HeroNameByID[ref.HeroID]
								key := ""
								for k, info := range a.session.Names.Heroes {
									if info.ID == ref.HeroID {
										key = k
										if name == "" {
											name = info.Name
										}
										break
									}
								}
								if key == "" {
									if ch := a.findChampByID(ref.HeroID); ch != nil {
										key = ch.Key
										if name == "" {
											name = ch.Name
										}
									}
								}
								if key != "" {
									return a.startMatchupLoad(ref.HeroID, key, name, "")
								}
							}
						}
						a.detail.enemyPicker.openWith(a.session, a.detail.champ.Key)
						return a, nil
					} else if a.session.Game == model.GameDeadlock {
						a.detail.tab = 4
						a.detail.sync()
						return a, a.maybeLoadCommunityBuilds(false)
					}
				case "L":
					if a.session.Game == model.GameLoL {
						return a.openLiveHUD(screenDetail)
					}
					if a.session.Game == model.GameDeadlock {
						return a.openLeaderboard("", a.detail.heroID(), a.detail.champ.Name, screenDetail)
					}
				case "P":
					if a.session.Game == model.GameDeadlock {
						return a.openPlayerProfile(0, "", screenDetail)
					}
				case "r":
					if a.session.Game == model.GameDeadlock && a.detail.isCommunityTab() {
						return a, a.maybeLoadCommunityBuilds(true)
					}
				case "f", "*":
					added := a.cfg.ToggleFavorite(string(a.session.Game), a.detail.champ.Key)
					a.cfg.Save()
					a.detail.favorite = added
					a.list.SetFavorites(a.cfg.FavoritesFor(string(a.session.Game)))
					if added {
						return a, toastCmd(i18n.Pickf("★ %s añadido a favoritos", "★ %s added to favorites", a.detail.champ.Name))
					}
					return a, toastCmd(i18n.Pickf("%s quitado de favoritos", "%s removed from favorites", a.detail.champ.Name))
				case "y":
					if cb := a.detail.CurrentBuild(); cb != nil {
						var base *model.CleanBuild
						if a.detail.matchupBuild != nil {
							base = a.detail.baseBuild()
						}
						md := FormatQuickBuildMarkdownWithDiff(a.session, a.detail.champ, cb, base)
						if _, err := copyToClipboard(md); err != nil {
							return a, toastCmd(err.Error())
						}
						return a, toastCmd(i18n.Pick("Build copiada al portapapeles", "Build copied to clipboard"))
					}
				case "e":
					if cb := a.detail.CurrentBuild(); cb != nil {
						name, err := exportDetailBuild(a.session, a.detail.champ, cb, ".")
						if err != nil {
							return a, toastCmd(err.Error())
						}
						return a, toastCmd(i18n.Pick("Exportado: ", "Exported: ") + name)
					}
				case "c":
					a.compare = newCompareView(a.session, a.detail.champ, a.detail.roleIdx, screenDetail, a.width, a.height)
					a.screen = screenCompare
					return a, nil
				}
			}
		}
		before := a.detail
		a.detail, cmd = a.detail.Update(msg)
		if a.detail.tab != before.tab && a.detail.isCommunityTab() {
			if cCmd := a.maybeLoadCommunityBuilds(false); cCmd != nil {
				cmd = tea.Batch(cmd, cCmd)
			}
		}
		if a.detail.roleIdx != before.roleIdx || a.detail.tab != before.tab || a.detail.artMode != before.artMode {
			a.cfg.LastChampion = a.detail.champ.Key
			if cb := a.detail.CurrentBuild(); cb != nil {
				a.cfg.LastRole = cb.Role.String()
			}
			a.cfg.LastTab = a.detail.tab
			a.cfg.ArtMode = a.detail.artMode
			a.cfg.Save()
		}
	case screenCompare:
		var back bool
		a.compare, cmd, back = a.compare.Update(msg)
		if back {
			a.screen = a.compare.returnTo
		}
	case screenItemSearch:
		var picked *ItemBuilderEntry
		var back bool
		a.itemSearch, picked, back = a.itemSearch.Update(msg)
		if back {
			a.screen = a.itemSearch.returnTo
			return a, nil
		}
		if picked != nil {
			if champ := a.findChampByKey(picked.ChampionKey); champ != nil {
				roleIdx := champ.MainRoleIdx()
				for i, r := range champ.Roles {
					if r.String() == picked.Role {
						roleIdx = i
						break
					}
				}
				a.openDetailEntry(champ, roleIdx, 0, a.itemSearch.returnTo == screenDetail)
				return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a), a.detail.artCmd())
			}
		}
	case screenLiveHUD:
		if km, ok := msg.(tea.KeyMsg); ok {
			switch km.String() {
			case "esc":
				if a.liveReturn == screenLiveHUD {
					a.screen = screenPick
				} else {
					a.screen = a.liveReturn
				}
				return a, nil
			case "r":
				return a, fetchLiveSnapCmd(a.loader.LoLLiveFetcher)
			case "up", "k":
				if a.liveHUD.enemyIdx > 0 {
					a.liveHUD.enemyIdx--
				}
			case "down", "j":
				if a.liveSnap != nil && a.liveHUD.enemyIdx < len(a.liveSnap.Enemies)-1 {
					a.liveHUD.enemyIdx++
				}
			case "o":
				if a.liveSnap != nil {
					s, champ, _ := a.liveHUD.activeMatchSession(a)
					if s != nil && champ != nil {
						a.session = s
						roleIdx := champ.MainRoleIdx()
						if !a.liveSnap.IsARAM() {
							for i, r := range champ.Roles {
								if r == a.liveSnap.ActiveRole() {
									roleIdx = i
									break
								}
							}
						}
						a.openDetailEntry(champ, roleIdx, 0, false)
						return a, a.detail.artCmd()
					}
					q := model.QueueRanked
					if a.liveSnap.IsARAM() {
						q = model.QueueARAM
					}
					a.startGame = model.GameLoL
					a.startChamp = a.liveSnap.Active.ChampionKey
					a.startRole = a.liveSnap.ActiveRole()
					a.lolQueue = q
					return a.startLoadWithOptions(model.GameLoL, q, a.lolTier)
				}
			case "enter":
				if a.liveSnap != nil && len(a.liveSnap.Enemies) > 0 {
					s, champ, b := a.liveHUD.activeMatchSession(a)
					prog := ComputeLiveRouteProgress(s, champ, b, a.liveSnap)
					a.liveHUD.clamp(len(prog.Enemies))
					if len(prog.Enemies) > 0 {
						en := prog.Enemies[a.liveHUD.enemyIdx]
						if s != nil {
							if ec, _ := FindChampion(s, en.ChampionKey); ec != nil {
								a.session = s
								a.openDetailEntry(ec, ec.MainRoleIdx(), 0, false)
								return a, a.detail.artCmd()
							}
						}
						q := model.QueueRanked
						if a.liveSnap.IsARAM() {
							q = model.QueueARAM
						}
						a.startGame = model.GameLoL
						a.startChamp = en.ChampionKey
						a.lolQueue = q
						return a.startLoadWithOptions(model.GameLoL, q, a.lolTier)
					}
				}
			case "b":
				if a.liveSnap != nil {
					if a.liveSnap.IsARAM() {
						return a, toastCmd(i18n.Pick("Las builds contra rival son solo en Ranked", "Counter builds are Ranked-only"))
					}
					s, champ, b := a.liveHUD.activeMatchSession(a)
					prog := ComputeLiveRouteProgress(s, champ, b, a.liveSnap)
					a.liveHUD.clamp(len(prog.Enemies))
					if len(prog.Enemies) > 0 {
						en := prog.Enemies[a.liveHUD.enemyIdx]
						if s != nil && champ != nil && en.KnownHeroID > 0 {
							a.session = s
							roleIdx := champ.MainRoleIdx()
							for i, r := range champ.Roles {
								if r == a.liveSnap.ActiveRole() {
									roleIdx = i
									break
								}
							}
							a.openDetailEntry(champ, roleIdx, 0, false)
							return a.startMatchupLoad(en.KnownHeroID, en.ChampionKey, en.ChampionName, "")
						}
						a.startGame = model.GameLoL
						a.startChamp = a.liveSnap.Active.ChampionKey
						a.startRole = a.liveSnap.ActiveRole()
						a.startEnemy = en.ChampionKey
						a.lolQueue = model.QueueRanked
						return a.startLoadWithOptions(model.GameLoL, model.QueueRanked, a.lolTier)
					}
				}
			}
		}
	case screenLeaderboard:
		if km, ok := msg.(tea.KeyMsg); ok {
			switch km.String() {
			case "esc":
				a.screen = a.lbReturn
				return a, nil
			case "r":
				a.leaderboard.loading = true
				a.leaderboard.err = ""
				return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, a.leaderboard.region, a.leaderboard.heroID)
			case "h":
				a.leaderboard.heroID = 0
				a.leaderboard.heroName = ""
				a.leaderboard.loading = true
				a.leaderboard.err = ""
				return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, a.leaderboard.region, 0)
			case "1", "2", "3", "4", "5":
				idx := int(km.String()[0] - '1')
				if idx >= 0 && idx < len(deadlock.AllRegions) {
					r := deadlock.AllRegions[idx]
					a.leaderboard.region = r
					a.leaderboard.loading = true
					a.leaderboard.err = ""
					a.cfg.DeadlockRegion = string(r)
					a.cfg.Save()
					return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, r, a.leaderboard.heroID)
				}
			case "[", "]":
				step := 1
				if km.String() == "[" {
					step = -1
				}
				idx := 0
				for i, r := range deadlock.AllRegions {
					if r == a.leaderboard.region {
						idx = i
						break
					}
				}
				idx = (idx + step + len(deadlock.AllRegions)) % len(deadlock.AllRegions)
				r := deadlock.AllRegions[idx]
				a.leaderboard.region = r
				a.leaderboard.loading = true
				a.leaderboard.err = ""
				a.cfg.DeadlockRegion = string(r)
				a.cfg.Save()
				return a, loadLeaderboardCmd(a.loader.DeadlockLeaderboardLoader, r, a.leaderboard.heroID)
			case "up", "k":
				if a.leaderboard.cursor > 0 {
					a.leaderboard.cursor--
				}
			case "down", "j":
				if a.leaderboard.cursor < len(a.leaderboard.entries)-1 {
					a.leaderboard.cursor++
				}
			case "pgup":
				a.leaderboard.cursor = max(0, a.leaderboard.cursor-10)
			case "pgdown":
				a.leaderboard.cursor = min(max(0, len(a.leaderboard.entries)-1), a.leaderboard.cursor+10)
			case "enter":
				if len(a.leaderboard.entries) > 0 {
					a.leaderboard.clamp()
					e := a.leaderboard.entries[a.leaderboard.cursor]
					if e.AccountID > 0 {
						return a.openPlayerProfile(e.AccountID, "", screenLeaderboard)
					}
					if e.AccountName != "" {
						return a.openPlayerProfile(0, e.AccountName, screenLeaderboard)
					}
				}
			}
		}
	case screenPlayerProfile:
		if km, ok := msg.(tea.KeyMsg); ok {
			switch km.String() {
			case "esc":
				a.screen = a.playerReturn
				return a, nil
			case "/":
				a.playerProfile.openSearch("")
				return a, nil
			case "tab":
				a.playerProfile.tab = (a.playerProfile.tab + 1) % 3
			case "shift+tab":
				a.playerProfile.tab = (a.playerProfile.tab + 2) % 3
			case "1", "2", "3":
				a.playerProfile.tab = int(km.String()[0] - '1')
			case "up", "k":
				if a.playerProfile.tab == 0 && a.playerProfile.heroCursor > 0 {
					a.playerProfile.heroCursor--
				}
			case "down", "j":
				if a.playerProfile.tab == 0 && a.playerProfile.profile != nil {
					limit := min(8, len(a.playerProfile.profile.HeroStats))
					if a.playerProfile.heroCursor < limit-1 {
						a.playerProfile.heroCursor++
					}
				}
			case "enter":
				if a.playerProfile.tab == 0 && a.playerProfile.profile != nil {
					hsList := a.playerProfile.profile.HeroStats
					limit := min(8, len(hsList))
					if limit > 0 && a.playerProfile.heroCursor >= 0 && a.playerProfile.heroCursor < limit {
						hs := hsList[a.playerProfile.heroCursor]
						if ds, ok := a.sessions[makeSessionKey(model.GameDeadlock, "", "")]; ok && ds != nil {
							a.session = ds
							if ch, _ := FindChampion(ds, hs.HeroName); ch != nil {
								a.openDetailEntry(ch, ch.MainRoleIdx(), 0, false)
								return a, tea.Batch(runsCmdFor(a), hybridCmdFor(a), a.detail.artCmd())
							}
						}
						a.startGame = model.GameDeadlock
						a.startChamp = hs.HeroName
						return a.startLoad(model.GameDeadlock)
					}
				}
			case "s", "*":
				if a.playerProfile.profile != nil && a.playerProfile.profile.AccountID > 0 {
					a.cfg.DeadlockAccountID = a.playerProfile.profile.AccountID
					a.cfg.Save()
					return a, toastCmd(i18n.Pick("SteamID guardado", "SteamID saved"))
				}
			case "r":
				if a.playerProfile.profile != nil && a.playerProfile.profile.AccountID > 0 {
					a.playerProfile.loading = true
					a.playerProfile.err = ""
					return a, loadPlayerProfileCmd(a.loader.DeadlockPlayerProfileLoader, a.playerProfile.profile.AccountID)
				}
			}
		}
	}
	return a, cmd
}

// hybridKeyFor compone la clave de vigencia de una build híbrida. La
// muestra y el catálogo ya están fijados por la sesión (y por la caché
// de disco); el parche es lo que cambia entre sesiones. Un cambio de
// filtros que afecte a la generación debe pasar por `extra`.
func hybridKeyFor(patch, extra string) string {
	return patch + "|" + extra
}

// runsCmdFor dispara la carga bajo demanda de la ruta del héroe del
// detalle activo: solo Deadlock con loader y ruta no pedida aún.
// Devuelve nil cuando no aplica.
func runsCmdFor(a App) tea.Cmd {
	if a.session == nil || a.session.Game != model.GameDeadlock || a.session.Runs == nil {
		return nil
	}
	key := a.detail.champ.Key
	if a.session.Routes == nil {
		a.session.Routes = map[string][]RouteStep{}
	}
	if steps, ok := a.session.Routes[key]; ok {
		// Un fallo de FUENTE no es un veredicto sobre los datos: se
		// reintenta al reabrir el héroe en vez de dejar la sesión
		// marcada como "sin ruta" por un timeout pasajero.
		if len(steps) > 0 || a.session.RouteWhy[key] != routeReasonSource {
			return nil // ya cargadas, en curso, o sin muestra real
		}
		delete(a.session.Routes, key)
		delete(a.session.RouteWhy, key)
	}
	a.session.Routes[key] = nil // marca "en curso" hasta que llegue el msg
	return loadRunsCmd(a.session.Runs, key)
}

// hybridCmdFor dispara el cálculo de la build híbrida del héroe activo.
// Reutiliza el resultado ya calculado si sigue vigente en la sesión: al
// volver a un héroe no se repite el procesamiento.
func hybridCmdFor(a App) tea.Cmd {
	if a.session == nil || a.session.Game != model.GameDeadlock || a.session.HybridLoader == nil {
		return nil
	}
	key := a.detail.champ.Key
	if a.session.Hybrids == nil {
		a.session.Hybrids = map[string]*HybridBuildView{}
	}
	if hb, ok := a.session.Hybrids[key]; ok {
		// Reutilizar solo si la build guardada sigue vigente.
		if hb == nil {
			return nil // en curso
		}
		if hb.Key == a.session.HybridKey {
			return nil
		}
		// Clave distinta: resultado obsoleto, se descarta y se recalcula.
		delete(a.session.Hybrids, key)
	}
	a.session.Hybrids[key] = nil // marca "en curso"
	if a.session.HybridLoading == nil {
		a.session.HybridLoading = map[string]string{}
	}
	a.session.HybridLoading[key] = a.session.HybridKey
	return loadHybridCmd(a.session.HybridLoader, key, a.session.HybridKey)
}

// updatePick maneja el selector de juego.
func (a App) updatePick(msg tea.Msg) (App, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return a, nil
	}
	n := len(game.All)
	var cmd tea.Cmd
	switch km.String() {
	case "left", "up", "h", "k":
		a.pickIdx = (a.pickIdx - 1 + n) % n
	case "right", "down", "l", "j", "tab":
		a.pickIdx = (a.pickIdx + 1) % n
	case "enter":
		g := game.All[a.pickIdx].ID
		a.cfg.LastGame = string(g)
		a.cfg.Save()
		// Sesión ya cargada en esta ejecución: cambio instantáneo,
		// sin pasar por la pantalla de carga.
		if s, ok := a.sessions[makeSessionKey(g, a.lolQueue, a.lolTier)]; ok {
			a.session = s
			a.list.LoadSession(s, a.cfg.SortMode)
			a.list.SetFavorites(a.cfg.FavoritesFor(string(g)))
			if g == model.GameLoL && s.Queue.Effective() == model.QueueARAM {
				a.list.SetRoleFilter("")
			}
			a.resizeList()
			a.status = statusLine(s)
			a.screen = screenList
			return a, nil
		}
		a.status = i18n.Pickf("cargando %s…", "loading %s…", g.DisplayName())
		a.screen = screenLoading
		a, cmd = a.startLoad(g)
		return a, tea.Batch(cmd, a.spinner.Tick)
	case "r", "ctrl+r":
		// Recarga forzada del juego seleccionado (salta la memoria).
		g := game.All[a.pickIdx].ID
		delete(a.sessions, makeSessionKey(g, a.lolQueue, a.lolTier))
		a.status = i18n.Pickf("recargando %s…", "reloading %s…", g.DisplayName())
		a.screen = screenLoading
		a, cmd = a.startLoad(g)
		return a, tea.Batch(cmd, a.spinner.Tick)
	case "esc":
		return a, tea.Quit
	}
	// Atajos numéricos 1..n saltan directo al juego.
	if idx := km.String()[0]; len(km.String()) == 1 && idx >= '1' && idx <= byte('0'+n) {
		a.pickIdx = int(idx-'1') % n
	}
	return a, cmd
}

func (a App) View() string {
	if a.palette.open {
		return a.clip(a.palette.View(a.width, a.height))
	}
	if a.showHelp {
		return a.clip(a.helpView())
	}
	var v string
	if a.errMsg != "" {
		v = stPanel.Render(
			stTitle.Render(" ERROR ") + "\n\n" +
				stWinrateBad.Render(a.errMsg) +
				"\n\n" + stDim.Render(i18n.Pick(
				"Sin datos de la fuente ni caché · esc vuelve al selector · r reintenta",
				"No source data or cache · esc returns to selector · r retries",
			)))
		return a.clip(v)
	}
	switch a.screen {
	case screenPick:
		v = a.pickView()
	case screenLoading:
		v = a.loadingView()
	case screenList:
		v = zoneMgr.Scan(a.header() + "\n" + a.listMeta() + "\n" + a.listScreenView() + "\n" + a.hintLine() + a.footer())
	case screenDetail:
		v = a.header() + "\n" + a.detail.View() + "\n" + a.footer()
	case screenCompare:
		v = a.header() + "\n" + a.compare.View() + "\n" + a.footer()
	case screenItemSearch:
		v = a.header() + "\n" + a.itemSearch.View() + "\n" + a.footer()
	case screenLiveHUD:
		v = a.header() + "\n" + a.liveHUD.View(a) + "\n" + a.footer()
	case screenLeaderboard:
		v = a.header() + "\n" + a.leaderboard.View(a) + "\n" + a.footer()
	case screenPlayerProfile:
		v = a.header() + "\n" + a.playerProfile.View(a) + "\n" + a.footer()
	}
	return a.clip(v)
}

// clip recorta las líneas al ancho real de la terminal: nada debe
// desbordar por la derecha.
func (a App) clip(v string) string {
	if a.width <= 0 {
		return v
	}
	return lipgloss.NewStyle().MaxWidth(a.width).Render(v)
}

// helpView: overlay centrado con llamada a ctrl+k y 4 secciones claras.
func (a App) helpView() string {
	type helpRow struct{ key, desc string }
	type helpGroup struct {
		title string
		rows  []helpRow
	}
	groups := []helpGroup{
		{
			title: i18n.Pick("NAVEGACIÓN", "NAVIGATION"),
			rows: []helpRow{
				{"←↑↓→ hjkl", i18n.Pick("mover tarjeta", "move card")},
				{"↑↓", i18n.Pick("navegar lista", "navigate list")},
				{"enter", i18n.Pick("abrir / detalle", "open / details")},
				{"tab / 1-7", i18n.Pick("cambiar pestaña", "switch tab")},
				{"←→ / 1-2", i18n.Pick("elegir juego", "select game")},
			},
		},
		{
			title: i18n.Pick("FILTROS Y FAVORITOS", "FILTERS & FAVORITES"),
			rows: []helpRow{
				{i18n.Pick("escribe", "type"), i18n.Pick("filtrar lista", "filter list")},
				{"0-5 / []", i18n.Pick("rol (lista LoL)", "role (LoL list)")},
				{"r / R", i18n.Pick("cambiar rol", "cycle role")},
				{"* / f", i18n.Pick("favorito", "favorite")},
				{"ctrl+f", i18n.Pick("solo favoritos", "favorites only")},
			},
		},
		{
			title: i18n.Pick("ACCIONES DE BUILD", "BUILD ACTIONS"),
			rows: []helpRow{
				{"b", i18n.Pick("build contra rival", "counter build")},
				{"c / =", i18n.Pick("comparar lado a lado", "compare side by side")},
				{": / w", i18n.Pick("buscar por ítem", "reverse item lookup")},
				{"y / e", i18n.Pick("copiar / exportar", "copy / export")},
				{"a", i18n.Pick("modo de retrato", "portrait mode")},
			},
		},
		{
			title: "GLOBAL",
			rows: []helpRow{
				{"ctrl+k", i18n.Pick("menú de acciones", "command palette")},
				{"g", i18n.Pick("cambiar juego", "switch game")},
				{"r", i18n.Pick("recargar (selector)", "reload (selector)")},
				{"m", i18n.Pick("monitor de juegos", "match monitor")},
				{"? / esc / q", i18n.Pick("ayuda / volver / salir", "help / back / quit")},
			},
		},
	}

	renderGroup := func(g helpGroup, colW int) string {
		lines := []string{stSection.Render(g.title)}
		for _, r := range g.rows {
			badge := stKeyBadge.Render(r.key)
			bw := lipgloss.Width(badge)
			pad := max(1, 14-bw)
			descW := max(10, colW-bw-pad)
			lines = append(lines, badge+strings.Repeat(" ", pad)+stDim.Render(truncate(r.desc, descW)))
		}
		return lipgloss.NewStyle().Width(colW).Render(strings.Join(lines, "\n"))
	}

	calloutTxt := i18n.Pick(
		"⌘ Pulsa ctrl+k en cualquier pantalla para abrir el menú de acciones",
		"⌘ Press ctrl+k on any screen to open the actions palette",
	)
	if a.width > 0 {
		calloutTxt = truncate(calloutTxt, max(28, a.width-12))
	}
	callout := stPillActive.Render(calloutTxt)

	var body string
	if a.width >= 90 {
		colW := min(38, max(32, (a.width-14)/2))
		row1 := lipgloss.JoinHorizontal(lipgloss.Top, renderGroup(groups[0], colW), "   ", renderGroup(groups[1], colW))
		row2 := lipgloss.JoinHorizontal(lipgloss.Top, renderGroup(groups[2], colW), "   ", renderGroup(groups[3], colW))
		body = row1 + "\n\n" + row2
	} else {
		colW := 36
		if a.width > 0 {
			colW = max(28, min(46, a.width-10))
		}
		parts := make([]string, 0, len(groups))
		for _, g := range groups {
			parts = append(parts, renderGroup(g, colW))
		}
		body = strings.Join(parts, "\n\n")
	}

	content := stTitle.Render(i18n.Pick(" AYUDA ", " HELP ")) + "\n\n" +
		callout + "\n\n" +
		body + "\n\n" +
		stDim.Render(i18n.Pick("cualquier tecla cierra", "press any key to close"))
	box := stPanel.Render(keepPanelBG(content))
	return lipgloss.Place(max(a.width, 40), max(a.height, 16),
		lipgloss.Center, lipgloss.Center, box)
}

func (a App) pickView() string {
	subtitleFor := func(id model.Game) string {
		switch id {
		case model.GameLoL:
			return i18n.Pick("Runas, rutas de compra y matchups", "Runes, purchase paths and matchups")
		case model.GameDeadlock:
			return i18n.Pick("Meta, ítems por fase y tendencias", "Meta builds, phase items and trends")
		default:
			return ""
		}
	}

	var rows []string
	for i, g := range game.All {
		favCount := len(a.cfg.FavoritesFor(string(g.ID)))
		favBadge := ""
		if favCount > 0 {
			favBadge = "  " + stValue.Render(fmt.Sprintf("★ %d", favCount))
		}
		var title string
		if i == a.pickIdx {
			title = lipgloss.NewStyle().
				Background(colBorder).Foreground(colGoldLight).Bold(true).
				Render(fmt.Sprintf(" ▸ %s (%d) ", g.Name, i+1)) + favBadge
		} else {
			title = "   " + stKeyName.Render(g.Name) + stDim.Render(fmt.Sprintf("  (%d)", i+1)) + favBadge
		}
		sub := subtitleFor(g.ID)
		if sub != "" {
			rows = append(rows, title+"\n     "+stDim.Render(sub))
		} else {
			rows = append(rows, title)
		}
	}
	mon := stValue.Render(i18n.Pick("activo", "on"))
	if a.cfg.MonitorOff {
		mon = stDim.Render(i18n.Pick("apagado", "off"))
	}
	det := ""
	if a.detected != "" {
		det = stValue.Render(" · ● " + a.detected.DisplayName() + i18n.Pick(" detectado", " detected"))
		if a.detectedChamp != "" {
			det += stValue.Render(" · " + a.detectedChamp)
		}
	}
	box := stPanel.Render(keepPanelBG(
		stLogo.Render("MOBA TUI") + " " + stSubtitle.Render(i18n.Pick("builds y estadísticas en tu terminal", "builds and stats in your terminal")) + "\n\n" +
			strings.Join(rows, "\n\n") + "\n\n" +
			stHelp.Render(i18n.Pick("ctrl+k acciones · ? atajos · enter abrir · m monitor: ", "ctrl+k actions · ? shortcuts · enter open · m monitor: ")) + mon + det))
	if a.width >= 60 && a.height >= 14 {
		return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
	}
	return box
}

func (a App) loadingView() string {
	body := stLogo.Render("MOBA TUI") + " " + stSubtitle.Render(i18n.Pick("builds y estadísticas en tu terminal", "builds and stats in your terminal")) + "\n\n" +
		a.spinner.View() + " " + a.status
	if bar := a.progressBar(); bar != "" {
		body += "\n\n" + bar
	}
	return stPanel.Render(body)
}

// progressBar dibuja el avance de la carga: una barra de 30 celdas y
// el porcentaje. Sin total conocido (fuente sin progreso) no se pinta
// nada, para no enseñar una barra que miente.
func (a App) progressBar() string {
	if a.total <= 0 {
		return ""
	}
	const cells = 30
	frac := float64(a.done) / float64(a.total)
	frac = max(0, min(1, frac))
	fill := int(frac*cells + 0.5)
	bar := lipgloss.NewStyle().Foreground(colGold).Render(strings.Repeat("█", fill)) +
		lipgloss.NewStyle().Foreground(colPanelAlt).Render(strings.Repeat("░", cells-fill))
	return bar + " " + stValue.Render(fmt.Sprintf("%3.0f%%", frac*100))
}

func (a App) header() string {
	g := ""
	if a.session != nil {
		if a.session.Game == model.GameLoL && a.session.Queue.Effective() == model.QueueARAM {
			g = "LoL ARAM"
		} else {
			g = a.session.Game.DisplayName()
		}
	}
	left := stLogo.Render("◈ MOBA TUI")
	if g != "" {
		left += stDim.Render(" › ") + stTitle.Render(g)
	}
	switch a.screen {
	case screenDetail:
		if a.detail.champ != nil {
			name := a.detail.champ.Name
			if a.session != nil && a.session.Game == model.GameLoL && a.session.Queue.Effective() == model.QueueRanked {
				if cb := a.detail.CurrentBuild(); cb != nil && cb.Role != "" && cb.Role != model.RoleAll {
					name += " (" + roleShort(cb.Role) + ")"
				}
			}
			if a.detail.matchupBuild != nil && a.detail.matchupBuild.Matchup != nil {
				mc := a.detail.matchupBuild.Matchup
				enemy := mc.EnemyName
				if enemy == "" && a.session != nil && mc.EnemyID > 0 {
					enemy = a.session.Names.HeroNameByID[mc.EnemyID]
				}
				if enemy == "" {
					enemy = mc.EnemyKey
				}
				if enemy != "" {
					name += " vs " + enemy
				}
			}
			left += stDim.Render(" › ") + stTitle.Render(name)
			if len(a.detailHistory) > 0 {
				left += stValue.Render(fmt.Sprintf(" [← %d]", len(a.detailHistory)))
			}
		}
	case screenCompare:
		left += stDim.Render(" › ") + stTitle.Render(i18n.Pick("Comparar", "Compare"))
	case screenItemSearch:
		left += stDim.Render(" › ") + stTitle.Render(i18n.Pick("Buscar ítem", "Item lookup"))
	case screenLiveHUD:
		left += stDim.Render(" › ") + stTitle.Render(i18n.Pick("HUD en vivo", "Live HUD"))
	case screenLeaderboard:
		left += stDim.Render(" › ") + stTitle.Render("Leaderboard")
	case screenPlayerProfile:
		left += stDim.Render(" › ") + stTitle.Render(i18n.Pick("Perfil", "Profile"))
	}

	var right string
	if a.width == 0 || a.width >= 76 {
		var rParts []string
		if a.session != nil && a.session.Game == model.GameLoL {
			tier := a.session.Tier.Effective()
			if tier != model.TierEmeraldPlus || a.session.Queue.Effective() == model.QueueARAM {
				rParts = append(rParts, stValue.Render(tier.ShortLabel()))
			}
		}
		patch := ""
		if a.session != nil {
			patch = a.session.Version
			if a.screen == screenDetail {
				if cb := a.detail.CurrentBuild(); cb != nil && cb.Patch != "" {
					patch = cb.Patch
				}
			}
		}
		if patch != "" {
			rParts = append(rParts, stDim.Render(patch))
		}
		if a.liveSnap != nil {
			cName := a.liveSnap.Active.ChampionName
			if cName == "" {
				cName = a.liveSnap.Active.ChampionKey
			}
			live := fmt.Sprintf("● %s · %s · %s", cName, formatMatchClock(a.liveSnap.GameTime), formatGold(int(a.liveSnap.CurrentGold)))
			rParts = append(rParts, stValue.Render(live))
		} else if a.detected != "" {
			live := "● " + a.detected.DisplayName()
			if a.detectedChamp != "" {
				live += " · " + a.detectedChamp
			}
			rParts = append(rParts, stValue.Render(live))
		}
		if len(rParts) > 0 {
			right = strings.Join(rParts, stDim.Render(" · "))
		}
	}

	if a.width <= 0 {
		line := left
		if right != "" {
			line += "  " + right
		}
		return stTopBar.Render(keepPanelBG(line))
	}

	innerW := max(1, a.width-2)
	lw := lipgloss.Width(left)
	if right != "" {
		rw := lipgloss.Width(right)
		if lw+2+rw > innerW {
			// Recorta primero el lado derecho: si no cabe, se omite para
			// mantener legible el breadcrumb en una sola línea.
			right = ""
		}
	}
	if right != "" {
		gap := innerW - lw - lipgloss.Width(right)
		return stTopBar.Width(a.width).Render(keepPanelBG(left + strings.Repeat(" ", max(2, gap)) + right))
	}
	return stTopBar.Width(a.width).MaxWidth(a.width).Render(keepPanelBG(left))
}

// listMeta: contador filtrado/total, orden y píldoras clicables de rol,
// modo (SR/ARAM), rango (Elo) y favoritos debajo de la barra superior.
func (a App) listMeta() string {
	vis, total := a.list.Counts()
	wideHints := a.width == 0 || a.width >= 94
	wideModePills := a.width == 0 || a.width >= 96
	meta := stDim.Render(i18n.Pickf("   %d de %d · Orden: ", "   %d of %d · Sort: ", vis, total)) +
		stValue.Render(sortModeLabel(a.list.sortMode))
	if wideHints {
		meta += stDim.Render(" (tab)")
	}
	pill := func(label string, active bool) string {
		if active {
			return stPillActive.Render(label)
		}
		return stPillInactive.Render(label)
	}
	isLoL := a.session != nil && a.session.Game == model.GameLoL
	isARAM := isLoL && a.session.Queue.Effective() == model.QueueARAM
	var pills []string
	if isLoL && !isARAM {
		rf := a.list.RoleFilter()
		pills = append(pills, zoneMgr.Mark("list-role:ALL", pill(i18n.Pick("TODOS", "ALL"), rf == "")))
		for _, r := range model.AllRoles {
			pills = append(pills, zoneMgr.Mark("list-role:"+r.String(), pill(roleShort(r), rf == r)))
		}
	}
	if isARAM || (isLoL && wideModePills) {
		tier := a.session.Tier.Effective()
		pills = append(pills, zoneMgr.Mark("list-queue", pill(a.session.Queue.ShortLabel(), isARAM)))
		pills = append(pills, zoneMgr.Mark("list-tier", pill(tier.ShortLabel(), tier != model.TierEmeraldPlus)))
	}
	if isLoL && a.liveSnap != nil {
		pills = append(pills, zoneMgr.Mark("list-lol-live", pill("● HUD", true)))
	}
	if a.session != nil && a.session.Game == model.GameDeadlock {
		pills = append(pills, zoneMgr.Mark("list-dl-lb", pill("🏆 Top", false)))
		pills = append(pills, zoneMgr.Mark("list-dl-player", pill(i18n.Pick("👤 Perfil", "👤 Profile"), false)))
	}
	favLabel := "★"
	if a.session != nil {
		if n := len(a.cfg.FavoritesFor(string(a.session.Game))); n > 0 {
			favLabel = fmt.Sprintf("★ %d", n)
		}
	}
	pills = append(pills, zoneMgr.Mark("list-fav", pill(favLabel, a.list.FavOnly())))
	meta += stDim.Render(" │ ") + strings.Join(pills, "")
	if wideHints && isLoL && !isARAM {
		meta += stDim.Render(" (0-5/[])")
	}
	return meta
}

// hintLine: pista de primera ejecución hasta la primera apertura.
func (a App) hintLine() string {
	if a.cfg.SeenHint {
		return ""
	}
	return stHelp.Render(i18n.Pick(
		"  Pulsa ctrl+k para todas las acciones · ? ayuda · enter abre el campeón",
		"  Press ctrl+k for all actions · ? help · enter opens the champion",
	)) + "\n"
}

// footer contextual: estado (o aviso temporal), insignia compacta de
// versión y hasta 5 atajos de la pantalla actual.
func (a App) footer() string {
	leftText := a.status
	isToast := a.toast != ""
	if isToast {
		leftText = "● " + a.toast
	}
	renderLeft := func(txt string) string {
		if txt == "" {
			return ""
		}
		if isToast {
			return stValue.Render(txt)
		}
		return stStatusBar.Render(txt)
	}
	left := renderLeft(leftText)

	// Aviso de versión: compacto y persistente hasta que se descarte.
	updatePart := ""
	if a.update != nil {
		hint := " (V)"
		if a.update.URL != "" {
			hint = " (v/V)"
		}
		updatePart = stWinrateBad.Render("↑ v"+a.update.Version) + stDim.Render(hint)
	}

	buildPrefix := func(l string) string {
		var p []string
		if l != "" {
			p = append(p, l)
		}
		if updatePart != "" {
			p = append(p, updatePart)
		}
		return strings.Join(p, " ")
	}

	helpModel := a.help
	if a.width > 0 {
		helpModel.Width = a.width
	}
	short := a.shortHelp()
	fullHelp := helpModel.ShortHelpView(short)
	prefix := buildPrefix(left)

	if a.width > 0 {
		hw := lipgloss.Width(fullHelp)
		updW := lipgloss.Width(updatePart)
		sep := 0
		if updatePart != "" {
			sep = 1
		}
		if left != "" && lipgloss.Width(prefix)+2+hw > a.width {
			availLeft := a.width - hw - updW - sep - 2
			// En terminales muy estrechas (<= 80) reservamos una cuota fija para
			// no borrar por completo el estado/toast.
			if availLeft < 20 {
				availLeft = max(18, a.width*38/100)
			}
			pad := 0
			if !isToast {
				pad = 2
			}
			left = renderLeft(truncate(leftText, max(8, availLeft-pad)))
			prefix = buildPrefix(left)
		}
		pw := lipgloss.Width(prefix)
		if prefix == "" {
			helpModel.Width = a.width
		} else {
			helpModel.Width = max(12, a.width-pw-2)
		}
		helpPart := helpModel.ShortHelpView(short)
		hw = lipgloss.Width(helpPart)
		if prefix == "" {
			return helpPart
		}
		if gap := a.width - pw - hw; gap >= 2 {
			return lipgloss.JoinHorizontal(lipgloss.Top, prefix, strings.Repeat(" ", gap), helpPart)
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, prefix, " ", helpPart)
	}

	if prefix == "" {
		return fullHelp
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, prefix, " ", fullHelp)
}

// statusLine resume el origen de los datos de la sesión.
//
// El parche del pie es el del CATÁLOGO (Session.Version): el resto de la
// línea describe lo que la aplicación tiene cargado (campeones, builds).
// El parche de las estadísticas vive en la cabecera del detalle. Antes
// ambos números aparecían sin etiqueta y parecían contradecirse.
func statusLine(s *Session) string {
	src := "fixtures"
	if len(s.Builds) > 0 && s.Builds[0].Source != "" {
		src = s.Builds[0].Source
	}
	who := i18n.Pick("campeones", "champions")
	if s.Game == model.GameDeadlock {
		who = i18n.Pick("héroes", "heroes")
	}
	// En el pie no hay ancho disponible: se usa la etiqueta corta de
	// catálogo y se mantienen los dos recuentos, que son el dato útil.
	patch := footerPatchLabel(patchProvenance{CatalogPatch: s.Version}, false)
	line := fmt.Sprintf("%s · %s · %d %s · %d builds", src, patch, len(s.Champions), who, len(s.Builds))
	line += freshnessNote(s)
	if s.Omitted > 0 {
		if i18n.IsEN() {
			line += fmt.Sprintf(" · %d omitted", s.Omitted)
		} else {
			line += fmt.Sprintf(" · %d omitido", s.Omitted)
			if s.Omitted > 1 {
				line += "s"
			}
		}
	}
	return line
}

// freshnessNote avisa cuando los datos no vienen frescos de la red:
// servirlos en silencio hacía pensar que eran de ahora mismo.
func freshnessNote(s *Session) string {
	switch s.DataKind {
	case "caducado":
		return i18n.Pickf("  ⚠ datos de hace %s (sin conexión)", "  ⚠ stale data from %s ago (offline)", humanAge(s.DataAge))
	case "fixtures":
		return i18n.Pick("  ⚠ fixtures locales (sin red ni caché)", "  ⚠ local fixtures (no network or cache)")
	case "caché":
		if s.DataAge >= time.Hour {
			return i18n.Pickf("  ⚠ caché de hace %s", "  ⚠ cached %s ago", humanAge(s.DataAge))
		}
	}
	return ""
}

// humanAge comprime una antigüedad a "5 h", "3 d" o "12 min".
func humanAge(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%d d", int(d.Hours()/24))
	case d >= time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return i18n.Pick("un momento", "just now")
}

// ─── estado de los iconos de Ruta/Alt. ─────────────────────────────
//
// IDENTIDAD DEL RECURSO: lo que se descarga es
//
//	{base}/cdn/{parche}/img/item/{id}.png
//
// (ver ddragon.ItemIcon). Esa URL NO depende de las columnas ni del modo
// de render: 3, 4 y 6 columnas piden EXACTAMENTE el mismo PNG y lo único
// que cambia es cómo se representa después. Por tanto:
//
//   - La caché de arte RENDERIZADO (ItemArt) sí distingue columnas y
//     modo: cada combinación produce un string distinto.
//   - La caché de FALLOS NO puede distinguirlos: si el recurso no existe
//     (404/410), no existe para ningún ancho. Indexarla por artKey hacía
//     que cambiar de 3 a 6 columnas redescargara el mismo 404.
//
// Por eso los fallos se indexan por artResource: proveedor + id + parche.

// artResource identifica el RECURSO descargado, sin nada de la
// representación. Dos claves de arte con el mismo artResource comparten
// bytes: si uno falla, el otro también.
//
// Por qué NO se indexa por la URL real del recurso:
//
//   - La URL de un ítem sí es determinista ({base}/cdn/{v}/img/item/
//     {id}.png), pero la de una RUNA no: sale del campo `icon` de
//     runesReforged.json, así que conocerla exige leer y decodificar ese
//     JSON. Indexar por URL obligaría a resolverla antes de poder
//     consultar la caché de fallos, es decir, a hacer trabajo (y una
//     petición la primera vez) solo para saber si hay que hacer una
//     petición.
//   - Exponerla requeriría añadir un método a staticdata.Provider, lo
//     que amplía el alcance más allá de esta auditoría.
//
// La tupla de abajo identifica el recurso con la misma precisión
// práctica sin I/O: origen concreto (no el tipo), tipo de arte, id y
// parche.
type artResource struct {
	// Origin identifica la INSTANCIA del proveedor, no su tipo. Dos
	// clientes del mismo tipo con distinto baseURL son orígenes
	// distintos y no deben compartir fallos.
	Origin string
	// Kind separa ítem de runa: sus IDs viven en espacios distintos y
	// pueden coincidir numéricamente. Sin esto, un 404 de ítem
	// bloqueaba la runa con el mismo id.
	Kind  artKind
	ID    int
	Patch string
}

// artFailure explica por qué un recurso no produjo arte.
//
// La distinción es funcional, no cosmética:
//
//   - Un recurso AUSENTE (404/410) no va a aparecer reintentándolo: se
//     memoriza para no repetir la descarga.
//   - Un fallo TRANSITORIO (red, timeout, 5xx, 429) puede resolverse
//     solo: NO se memoriza.
//   - Un PNG ILEGIBLE tampoco se memoriza. La caché de Data Dragon
//     guarda el cuerpo con HTTP 200 y TTL largo, así que un truncamiento
//     no se distingue de una corrupción permanente desde aquí. Bloquearlo
//     dejaría el icono muerto para siempre; se deja reintentable para que
//     un intento explícito posterior (cambio de pestaña, de campeón o de
//     tramo de ancho) pueda recuperarlo si los bytes ya son válidos.
//
// No hay temporizadores ni reintentos autónomos: solo se reintenta
// cuando un evento de usuario relanza la precarga.
type artFailure uint8

const (
	// artFailNone: no hay fallo registrado.
	artFailNone artFailure = iota
	// artFailMissing: el CDN responde 404/410 para ese recurso.
	artFailMissing
	// artFailCorrupt: el cuerpo no se pudo decodificar como PNG. NO se
	// memoriza (ver el comentario de arriba).
	artFailCorrupt
	// artFailTransient: red, timeout, 5xx o proveedor sin datos.
	artFailTransient
)

// classifyArtError traduce un error del proveedor a su clase.
//
// Debe seguir siendo válido para cualquier staticdata.Provider: los que
// no exponen un tipo concreto (Deadlock, fixtures) caen en transitorio,
// que es la opción conservadora (permite recuperarse).
func classifyArtError(err error) artFailure {
	if err == nil {
		return artFailNone
	}
	if ddragon.IsNotFound(err) {
		return artFailMissing
	}
	// El validador de la caché rechazó el cuerpo: es un fallo del
	// CONTENIDO, no de la red. Se trata como corrupto (no memorizable):
	// si el origen empieza a servir un PNG válido, un intento explícito
	// posterior debe poder recuperarlo.
	if errors.Is(err, cache.ErrInvalidBody) {
		return artFailCorrupt
	}
	return artFailTransient
}

// artDidFail indica si el RECURSO de esa clave tiene un fallo
// DEFINITIVO registrado. Compartido entre tamaños y modos.
func (s *Session) artDidFail(key artKey) bool {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	return s.artFailed[s.resourceForLocked(key)] == artFailMissing
}

// resourceForLocked deriva el recurso de una clave de arte. Quien llama
// ya tiene el candado.
func (s *Session) resourceForLocked(key artKey) artResource {
	return artResource{
		Origin: providerOrigin(s.Provider),
		Kind:   key.Kind,
		ID:     key.ID,
		Patch:  key.Patch,
	}
}

// providerOrigin identifica la INSTANCIA del proveedor.
//
// Usa el tipo Y la dirección del valor cuando es un puntero. Solo el
// tipo no basta: dos clientes del mismo tipo con distinto baseURL
// compartirían fallos, de modo que un 404 contra un CDN dejaría sin
// icono el mismo id servido por otro.
//
// ALCANCE DE LA IDENTIDAD: vive lo que vive la instancia del proveedor
// dentro de la sesión. El diseño depende de que cada carga cree sesión y
// proveedor NUEVOS: LoadSession (app.go) construye una &Session{} con
// ItemArt, RuneArt y artFailed vacíos y le asigna l.Providers[g], y es la
// ÚNICA asignación de Provider en producción. Por tanto:
//
//   - Un cambio de parche o de juego trae sesión nueva ⇒ mapa de fallos
//     vacío ⇒ se vuelve a pedir. Correcto.
//   - Si algún día se reutilizara la sesión cambiando solo Provider, los
//     fallos de la instancia anterior ya no aplicarían (la dirección es
//     distinta), que es el comportamiento conservador deseado: un
//     proveedor nuevo puede tener el icono.
func providerOrigin(p staticdata.Provider) string {
	if p == nil {
		return "none"
	}
	tipo := fmt.Sprintf("%T", p)
	if v := reflect.ValueOf(p); v.Kind() == reflect.Ptr && !v.IsNil() {
		return fmt.Sprintf("%s@%x", tipo, v.Pointer())
	}
	return tipo
}

// markArtFailed registra un fallo DEFINITIVO para el recurso.
// Los transitorios y los PNG ilegibles se ignoran a propósito.
func (s *Session) markArtFailed(key artKey, kind artFailure) {
	if kind != artFailMissing {
		return
	}
	s.runeArtMu.Lock()
	defer s.runeArtMu.Unlock()
	if s.artFailed == nil {
		s.artFailed = map[artResource]artFailure{}
	}
	s.artFailed[s.resourceForLocked(key)] = kind
}

// pendingKeysFor devuelve todas las claves que esperan el recurso dado.
//
// Una sola descarga del recurso debe producir arte para TODAS ellas,
// cada una con su representación (columnas y modo propios). Sin esto, la
// deduplicación evitaría la descarga repetida pero dejaría sin icono a
// los anchos que no fueron el primero en reservar.
func (s *Session) pendingKeysFor(res artResource) []artKey {
	s.runeArtMu.RLock()
	defer s.runeArtMu.RUnlock()
	var out []artKey
	for k := range s.pendingKeys {
		if s.resourceForLocked(k) == res {
			out = append(out, k)
		}
	}
	return out
}

// markArtFailedForResource registra el fallo para TODAS las claves que
// esperan el recurso de key, no solo para key.
//
// La descarga es única por recurso: si falla, fallan todas las
// representaciones que la esperaban. Dejar las demás sin marcar haría que
// el siguiente evento las volviera a pedir de inmediato.
func (s *Session) markArtFailedForResource(key artKey, kind artFailure) {
	s.markArtFailed(key, kind)
	if kind != artFailMissing {
		return
	}
	res := s.resourceForLocked(key)
	s.runeArtMu.RLock()
	var otras []artKey
	for k := range s.pendingKeys {
		if k != key && s.resourceForLocked(k) == res {
			otras = append(otras, k)
		}
	}
	s.runeArtMu.RUnlock()
	for _, k := range otras {
		s.markArtFailed(k, kind)
	}
}
