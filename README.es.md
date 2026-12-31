# MOBA TUI

```text
 __  __  ___  ____    _    _____ _   _ ___
|  \/  |/ _ \| __ )  / \  |_   _| | | |_ _|
| |\/| | | | |  _ \ / _ \   | | | | | || |
| |  | | |_| | |_) / ___ \  | | | |_| || |
|_|  |_|\___/|____/_/   \_\ |_|  \___/|___|
```

**Builds, runas y estadísticas para League of Legends y Deadlock — directo en tu terminal.**
Sin Overwolf, sin Electron y sin anuncios: arranque instantáneo, caché offline-first y estadísticas conservadoras que no mienten con win rates inflados.

[![Última release](https://img.shields.io/github/v/release/Eion21/mobatui)](https://github.com/Eion21/mobatui/releases/latest)
[![CI](https://github.com/Eion21/mobatui/actions/workflows/ci.yml/badge.svg)](https://github.com/Eion21/mobatui/actions/workflows/ci.yml)
[![Licencia: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) · **Español**

Desarrollada en Go con [Bubble Tea](https://github.com/charmbracelet/bubbletea) y [Lip Gloss](https://github.com/charmbracelet/lipgloss).

---

## Capturas de pantalla

### Demo (`v0.3.0`)
> Consulta rápida por CLI (`mobatui lol ahri`), vista previa lateral en vivo, paleta de comandos `ctrl+k`, build de Ahri y runas adaptables en 2 paneles.

![Demo en terminal de MOBA TUI v0.3.0](docs/screenshots/demo.gif)

### Builds, runas y tarjetas por fase

| Deadlock (tarjetas híbridas por fase + pestaña `Community`) | League of Legends (7 pestañas + runas en 2 paneles) |
| --- | --- |
| ![Vista de build e ítems en Deadlock](docs/screenshots/deadlock-build.png) | ![Vista de build y runas adaptables en League of Legends](docs/screenshots/lol-build.png) |

### Selector de juego y lista con vista previa en vivo

| Menú principal (acciones `ctrl+k` y monitor) | Lista filtrable con píldoras de rol/modo/Elo y vista previa |
| --- | --- |
| ![Menú principal y monitor activo](docs/screenshots/game-select.png) | ![Lista filtrable con panel de vista previa en vivo](docs/screenshots/hero-list.png) |

---

## ¿Por qué MOBA TUI?

- **Cero bloat:** Un único binario estático en Go en tu terminal — sin suites en segundo plano, sin el consumo de Electron, sin anuncios ni ventanas emergentes.
- **Honestidad estadística:** Los rankings usan la cota inferior de Wilson y evaluación posterior Beta-Binomial. Cada recomendación muestra fuente, parche, tamaño de muestra y confianza (*alta / moderada / baja*) — nunca presentada como «probabilidad de ganar».
- **Arte truecolor adaptable + paleta `ctrl+k`:** Iconos de ítems, árboles de runas y retratos que se ajustan al ancho del terminal, con vista previa lateral en vivo (`>= 100` columnas) y paleta difusa `ctrl+k` para acceder a cada función al instante.
- **HUD en vivo + caché offline-first:** Caché en disco con TTL, degradación controlada (stale-if-error) y fixtures incluidos. En League of Legends consulta la *Live Client Data API* local de Riot (`127.0.0.1:2999/liveclientdata/allgamedata`) para seguir ítems comprados vs siguiente, oro restante y matchups rivales.
- **Bilingüe (`en` / `es`):** Detecta el idioma del sistema, usa inglés por defecto si no coincide y empareja automáticamente el `locale` de Data Dragon.
- **Aviso de versión sin autoactualizarse:** `mobatui --version` muestra versión, commit, Go y plataforma. Al arrancar consulta GitHub Releases en segundo plano y avisa si hay una versión nueva (se desactiva con `-no-update-check` o `-offline`).

---

## Instalación rápida

**Requisitos:**
- Una **terminal con soporte Truecolor** (Kitty, Alacritty, WezTerm, Ghostty, Windows Terminal, iTerm2, etc.) para visualizar iconos y retratos.
- **Plataformas:** Linux es la plataforma principal; macOS y Windows están soportados en código y CI.

### Homebrew (macOS / Linux)

```bash
brew install --cask eion21/tap/mobatui
```

Actualiza después con `brew upgrade --cask mobatui`.

> **Primer arranque en macOS:** los binarios de release no están firmados ni notarizados por Apple, así que macOS mostrará un aviso de Gatekeeper la primera vez que ejecutes `mobatui`. Permítelo una vez desde *Ajustes del Sistema → Privacidad y seguridad → «Abrir igualmente»*. No hace falta desactivar Gatekeeper.

### Scoop (Windows)

```powershell
scoop bucket add eion21 https://github.com/Eion21/scoop-bucket
scoop install eion21/mobatui
```

Actualiza después con `scoop update mobatui`.

### Binarios precompilados

Descarga el archivo de tu plataforma desde [GitHub Releases](https://github.com/Eion21/mobatui/releases/latest):

| Plataforma | Archivo |
| --- | --- |
| Linux x86-64 | `mobatui_<versión>_linux_amd64.tar.gz` |
| Linux ARM64 | `mobatui_<versión>_linux_arm64.tar.gz` |
| macOS Apple Silicon | `mobatui_<versión>_darwin_arm64.tar.gz` |
| macOS Intel | `mobatui_<versión>_darwin_amd64.tar.gz` |
| Windows x86-64 | `mobatui_<versión>_windows_amd64.zip` |

```bash
tar -xzf mobatui_*_linux_amd64.tar.gz
./mobatui
```

También hay paquetes `.deb` para Debian/Ubuntu y `.rpm` para Fedora/RHEL.

### Con Go

Requiere **Go 1.27** o superior:

```bash
go install github.com/Eion21/mobatui@latest
mobatui
```

### Compilar desde el código fuente

```bash
git clone https://github.com/Eion21/mobatui
cd mobatui
go build -o mobatui .
./mobatui
```

La caché se guarda en el directorio de caché del usuario (`~/.cache/mobatui` en Linux) y la configuración en `~/.config/mobatui/config.json` (configurable mediante `MOBATUI_CONFIG`). No se escriben archivos dentro del repositorio.

> **Estado de WinGet:** los manifiestos de **`Eion21.MOBATUI`** están preparados y validados en local, pero **todavía no se han enviado** a `microsoft/winget-pkgs`. En Windows, instala mediante **Scoop** arriba o usando el `.zip` de GitHub Releases.

---

## Funciones por juego

### Deadlock (vía [deadlock-api.com](https://deadlock-api.com))
- **Generador híbrido de builds:** Combina estadística por ítem con un motor de progresión que respeta cadenas de mejora, consumo de componentes y límites de inventario.
- **Fases y contexto:** Rutas divididas en **EARLY / MID / LATE**, extensiones para partidas largas e ítems **situacionales** agrupados por función (anticuración, defensa física/espiritual, resistencia a CC, supervivencia y daño extra).
- **Builds comunitarias (pestaña `Comunidad` / `mobatui deadlock builds`):** Explora las builds más votadas con búsqueda, categorías saneadas y prioridad de habilidades, con caché bajo demanda y resiliencia ante `429`/`502`/`503`/`504`.
- **Leaderboards y perfiles (`L` / `P`):** Rankings regionales y por héroe (`na`, `eu`, `asia`, `sa`, `oce`) y consulta de jugador por SteamID3, `[U:1:...]`, SteamID64 o búsqueda por nombre.
- **Habilidades reales y meta:** Orden de subida mapeado a las teclas reales (`signature1..4`), tendencia de win rate entre parches, matchups y sinergias.

### League of Legends (vía [lolalytics.com](https://lolalytics.com))
- **ARAM, rangos de Elo y builds counter:** Cambia entre Ranked y Howling Abyss (`--aram`), filtra Elo (`all` hasta `challenger` con `--tier`) y carga builds dedicadas contra un rival (`b` en TUI o `vs`/`--vs` en CLI) con diff frente a la build estándar.
- **HUD en vivo (`L` / `mobatui lol live`):** Consulta la *Live Client Data API* local de Riot (`127.0.0.1:2999/liveclientdata/allgamedata`) para ver ítems comprados vs siguiente, oro restante descontando componentes, KDA/matchup del equipo rival y barra compacta dentro de la vista del campeón.
- **Todo en un lugar:** Builds de objetos, páginas de runas adaptables (una columna bajo 90 cols, dos paneles desde 90+), ruta de compra (`Ruta`), alternativas por función (`Alt.`), orden de habilidades y hechizos de invocador — todo ordenado por cota inferior de Wilson.
- **Flujo de trabajo y exportación:** Favoritos persistentes (`*`/`f`/`ctrl+f`), filtro de carril (`0`-`5`/`[` `]`), comparación lado a lado (`=`/`c`/`compare`), búsqueda inversa de ítems (`:`/`w`/`item`), exportación oficial de Item Set JSON (`--itemset`, mapa 11/12), Markdown/portapapeles (`--md`/`y`) y autocompletado para shell.

---

## Idioma y flags de CLI

MOBA TUI resuelve el idioma de la interfaz en este orden exacto:

1. Flag `-lang en|es|auto`
2. Campo `"lang"` en `config.json` (p. ej. `{ "lang": "es" }`)
3. Variables de entorno: `MOBATUI_LANG`, `LC_ALL`, `LC_MESSAGES`, `LANGUAGE`, `LANG`
4. Valor por defecto: **inglés (`en`)**

Si omites `-locale`, Data Dragon de Riot sigue automáticamente al idioma activo (`en` → `en_US`, `es` → `es_ES`).

### CLI rápido y salto directo

Consulta una build directo en la terminal (omite renderizado de iconos y usa carga selectiva bajo demanda para un campeón o `compare`), exporta Item Sets oficiales de LoL o Markdown, compara enfrentamientos, busca quién usa un ítem o salta directo a la TUI interactiva:

```bash
mobatui lol ahri                           # Resumen plano/con color (sin ANSI si se redirige o con NO_COLOR)
mobatui lol "lee sin" jungle               # Nombre con espacio y rol explícito
mobatui lol ahri --aram                    # Build de ARAM (Abismo de los Lamentos, mapa 12 al exportar Item Set)
mobatui lol ahri mid --tier diamond+       # Filtrar por Elo (all, gold+, plat+, emerald+, diamond+, master+, challenger)
mobatui lol ahri mid vs yasuo              # Build contra rival dedicada con diff frente a la estándar (o --vs yasuo)
mobatui lol live                           # HUD en vivo desde la API local 127.0.0.1:2999 (--json / --tui)
mobatui lol ahri --itemset --out ahri.json # Exporta el JSON oficial de Item Set de LoL
mobatui lol ahri --md                      # Resumen en Markdown listo para Discord/notas
mobatui compare lol ahri vs syndra         # Comparación lado a lado (admite --json / --out)
mobatui item lol zhonya                    # Búsqueda inversa: qué campeones usan un ítem
mobatui completion zsh                     # Script de autocompletado (bash, zsh, fish, powershell)
mobatui deadlock abrams --json             # Reporte JSON estructurado de la build
mobatui deadlock builds abrams --limit 5   # Builds comunitarias desde deadlock-api.com (admite --search)
mobatui deadlock leaderboard na abrams     # Leaderboard regional/héroe (na, eu, asia, sa, oce; alias: lb)
mobatui deadlock player 399289886          # Perfil de jugador por SteamID3/SteamID64 o nombre
mobatui lol --json                         # Lista JSON ordenada por cota inferior de Wilson
mobatui lol                                # Abre la TUI directo en la lista de LoL
mobatui --aram                             # Abre la TUI directo en modo ARAM de LoL
mobatui lol ahri --tui                     # Salta directo a la vista de detalle de Ahri
```

Los flags funcionan tanto antes como después de los argumentos posicionales.

| Flag | Por defecto | Descripción |
| --- | --- | --- |
| `-version` / `--version` | — | Muestra versión, commit, Go y plataforma, y sale sin tocar caché ni red |
| `-lang` | `""` (`auto`) | Idioma de la interfaz: `en`, `es` o `auto` |
| `-locale` | según `-lang` | Fuerza el idioma de Data Dragon para League of Legends (p. ej. `en_US`, `es_ES`, `ko_KR`) |
| `-aram` | `false` | Usa el modo ARAM de League of Legends (nunca cae a fixtures de la Grieta) |
| `-tier` | `""` (`emerald+`) | Rango de Elo en LoL: `all`, `gold+`, `plat+`, `emerald+`, `diamond+`, `master+`, `challenger` |
| `-vs` | `""` | Rival para build contra matchup de LoL Ranked (alternativa al `vs` posicional) |
| `-limit` | `10` | Máximo de filas para `deadlock builds` / `deadlock leaderboard` |
| `-search` | `""` | Filtrar `deadlock builds` por nombre |
| `-json` | `false` | Imprime la salida rápida, `compare`, `item`, `live` o comunidad en formato JSON |
| `-itemset` | `false` | Exporta una build de LoL como JSON oficial de Item Set |
| `-md` | `false` | Imprime un resumen de la build en formato Markdown limpio |
| `-out` | `""` | Escribe la salida CLI de forma atómica en un archivo |
| `-tui` | `false` | Abre directamente la TUI interactiva en el juego/campeón/pantalla indicada |
| `-no-color` | `false` | Desactiva colores ANSI en modo CLI rápido (también respeta `NO_COLOR` y salidas no-TTY) |
| `-data` | `~/.cache/mobatui` | Directorio para la caché en tiempo de ejecución |
| `-offline` | `false` | Modo sin red: usa únicamente caché local y fixtures (también desactiva el aviso de versión) |
| `-no-update-check` | `false` | No comprobar si hay una versión nueva en GitHub |
| `-refresh` | `false` | Invalida la caché estática antes de iniciar |
| `-ugg` | `testdata/ugg` | Directorio de datos/dumps de u.gg |
| `-deadlock` | `testdata/deadlock/builds` | Directorio de fixtures/builds de Deadlock |

---

## Controles

| Tecla | Acción |
| --- | --- |
| `ctrl+k` | **Paleta de acciones** — busca y ejecuta cualquier acción (incluye `SR`/`ARAM`, rangos de Elo, builds contra rival, HUD en vivo, Leaderboards y Perfil) |
| `1` / `2`, `←` `→` | Seleccionar juego (`1` League of Legends, `2` Deadlock) |
| `enter` | Abrir héroe/campeón, detalle del ítem o saltar desde Matchups / Leaderboard / Perfil |
| `escribir` | Filtrar la lista de héroes/campeones en tiempo real |
| `0`-`5` / `[` `]` | Filtrar la lista de LoL Ranked por rol (`TODOS`, `TOP`, `JG`, `MID`, `ADC`, `SUP`) — píldoras clicables junto a `SR`/`ARAM`, Elo, `● HUD`, `🏆 Top` y `👤 Perfil` |
| `*` / `f` / `ctrl+f` | Marcar favorito (`*` en lista, `f`/`*` en detalle) / mostrar solo favoritos (`ctrl+f` o clic en `★` en lista) |
| `b` | LoL Ranked build contra rival / Deadlock abrir pestaña `Comunidad` |
| `L` / `P` | LoL **HUD en vivo** (`L` en selector/detalle) · Deadlock **Leaderboard** (`L`) y **Perfil de jugador** (`P`) |
| `=` / `c` | Comparación lado a lado (`=` en lista, `c` en detalle; dentro: `r`/`R` rol izq, `[`/`]` rol der, `x` intercambiar, `y` copiar) |
| `:` / `w` | Búsqueda inversa de ítem — quién lo usa (`:` en lista, `w` dentro del popup de ítem) |
| `y` / `e` | Copiar build en Markdown (`y`, incluye ajustes vs rival) / exportar Item Set de LoL (mapa 11 o 12 en ARAM) o JSON de Deadlock (`e`) |
| `tab` | Cambiar criterio de orden en la lista / cambiar pestaña en detalle o perfil / cambiar ítem coincidente en búsqueda |
| `1`-`7` | Saltar directamente a una pestaña (LoL: `Ítems`, `Ruta`, `Alt.`, `Resumen`, `Runas`, `Habil.`, `Match.`; Deadlock: `Ítems`, `Resumen`, `Matchups`, `Habilidades`, `Comunidad`) |
| `←↑↓→`, `hjkl` | Mover selección entre tarjetas o filas (también en columnas navegables de Matchups) |
| `r` / `R` | Forzar recarga (o rotar rol adelante/atrás en vista de detalle) |
| `u` | Plegar o desplegar tarjetas de mejora (Deadlock) |
| `M` | Conmutar el inventario de BOTTOM entre antes y después de la misión |
| `v` / `V` | Abrir la release nueva en el navegador / descartar el aviso (fuera de campos de texto) |
| `a` | Cambiar modo de retrato |
| `m` | Activar o desactivar el monitor de juego (en el selector de juego) |
| `?` | Mostrar u ocultar la ayuda de atajos |
| `q` / `ctrl+c` | Salir (`q` en selector o carga; `ctrl+c` desde cualquier pantalla) |
| `esc` | Cerrar popup, limpiar filtro, volver al campeón anterior desde Matchups o retroceder |
| `rueda del ratón` | Desplazar vista |

---

## ¿Cómo se calculan las builds?

El generador es deliberadamente conservador respecto a lo que afirma:

```text
┌──────────────┐      ┌──────────────┐      ┌──────────────────┐
│  APIs / HTML │ ───▶ │ Caché local  │ ───▶ │  Bubble Tea TUI  │
│  (red/fix)   │      │ TTL + stale  │      │ vistas + tarjetas│
└──────────────┘      └──────────────┘      └──────────────────┘
        │                     ▲                        │
        └──── fallback ───────┘                        ▼
                                   Selección → builds, skills, stats
```

1. **Ruta observada:** Secuencias de compra extraídas de partidas reales, ordenadas por precedencia de consenso.
2. **Evaluación estadística:** Cada ítem candidato se evalúa según popularidad, frecuencia ajustada por fase, rendimiento ajustado, tamaño muestral, incertidumbre estadística y consistencia (mediante distribución posterior Beta-Binomial y cota inferior de Wilson).
3. **Motor de progresión:** Valida que la secuencia sea mecánicamente comprable en partida (existencia de cadenas de mejora en el catálogo, consumo real de componentes, límite de ranuras de inventario y ausencia de ciclos).
4. **Build híbrida:** Combina el respaldo estadístico con la validez mecánica, registrando el motivo de inclusión o exclusión de cada objeto.

> **Nota sobre el Win Rate:** Un porcentaje de victoria alto **no** se interpreta como causalidad. Los ítems caros comprados cuando un equipo ya va ganando tienen win rates inflados; el sistema corrige este sesgo en lugar de premiarlo.

### Ruta sugerida y alternativas (League of Legends)

La pestaña **`Ruta`** muestra el orden de compra y el inventario final; la pestaña **`Alt.`** agrupa candidatos por función.

> **Importante — ruta compuesta, no secuencia observada.** Lolalytics publica `item1..item5` como *posiciones de compra independientes*: "qué se compra primero", "qué se compra segundo", etc. Cada paso es el objeto más frecuente en esa posición, pero **la ruta resultante no es la secuencia de ninguna partida real**. Por eso se rotula *"basada en compras observadas"*.

Las combinaciones de tres objetos (`builtBootSet3`) se mantienen **fuera** del planificador: publican el mismo conjunto en varias permutaciones y su semántica no está demostrada, así que no se usan para inferir orden.

**Reglas de inventario y misión (temporada 2026):**

| Rol | Ranura de misión | Efecto |
| --- | --- | --- |
| BOTTOM | Botas | Antes de completarla las botas ocupan un espacio principal; después pasan a la ranura y quedan 6 espacios principales |
| SUPPORT | Guardianes de control | El objeto de soporte y las botas ocupan espacios principales; **no** hereda la ranura de botas de BOTTOM |
| MID | — | La misión mejora las botas Tier 2 a Tier 3, pero no libera espacio |
| TOP / JUNGLE | — | Inventario normal de 6 espacios |

La tecla `M` conmuta la vista de BOTTOM entre antes y después de la misión. Es una **preferencia de vista**: la app no deduce el estado real de la partida. Cuando falta evidencia para el sexto objeto, el plan se declara **incompleto** con el motivo, en lugar de inventarlo.

### Fuentes y fallback

- **Lolalytics** es la fuente principal: aporta posiciones de compra, botas, combinaciones y hechizos.
- **u.gg** actúa de respaldo cuando Lolalytics no está disponible. **No publica tablas por posición**, así que con u.gg no se reconstruye la ruta: se muestran las estadísticas disponibles y se indica el motivo.
- Un catálogo incompleto o un parche que no cuadra se informan por separado: *"parche incompatible"* (ningún ID del catálogo) frente a *"N objetos no están en el catálogo"* (IDs sueltos ausentes).
- Los objetos de misión de soporte se identifican por ID y se marcan como tales: **no se les inventa un minuto de compra**.

### Niveles de confianza

- **Alta:** Muestra grande, intervalo de incertidumbre estrecho y consistencia en los datos.
- **Moderada:** Datos utilizables, pero sin volumen suficiente para afirmaciones categóricas.
- **Baja:** Se muestra por completitud; debe tomarse solo como referencia.

---

## Limitaciones conocidas

- **Consenso estadístico, no juego óptimo:** Las builds reflejan qué funciona en el agregado de partidas, no una garantía de victoria en una partida concreta.
- **Cobertura de héroes en Deadlock:** El catálogo incluye 65 héroes; 44 cuentan con suficientes partidas en caché para generar rutas completas (el resto muestra estadísticas generales sin orden de compra, y 2 héroes en desarrollo aún no tienen kit publicado).
- **Etiquetas situacionales:** Se derivan de propiedades verificables del objeto (nombre y categoría), no de un análisis causal contra héroes específicos.
- **Dependencia de marcado en LoL:** Los datos de League of Legends se extraen del HTML renderizado de Lolalytics; cambios en su estructura web pueden requerir actualizar el parser.
- **Ruta de LoL compuesta:** La ruta se construye con las posiciones de compra más frecuentes por separado; no representa una partida real. Con u.gg (respaldo) no hay posiciones y no se reconstruye ruta.
- **Estado de misión manual en BOTTOM:** La app no puede conocer si completaste la misión; `M` es una preferencia de vista para alternar antes/después.
- **Aviso de versión, no autoactualización:** La comprobación solo informa de que existe una release nueva; nunca descarga ni reemplaza el binario.
- **Rutas de Deadlock y HTTP 504:** La API de muestras puede devolver error temporal. En ese caso se conservan las estadísticas generales y la ruta se reintenta al reabrir el héroe.
- **Secuencia de habilidades de Kai'Sa:** Lolalytics publica una secuencia con seis puntos en Q y seis en E, imposible con el máximo de cinco. Se rechaza esa secuencia y se conserva la prioridad Q > E > W, que la fuente sirve aparte.

---

## Desarrollo

```bash
go test ./...                           # Suite completa (sin conexión a internet)
go vet ./...                            # Análisis estático
gofmt -l .                              # Verificación de formato (debe salir vacío)
go run ./cmd/render deadlock            # Renderizado en texto plano (español por defecto)
MOBATUI_LANG=en go run ./cmd/render lol # Renderizado en texto plano (inglés)
```

### Estructura del proyecto

```text
.
├── main.go             # Punto de entrada, flags de CLI y resolución de i18n
├── cmd/
│   └── render/         # Renderizador de texto/fixtures para pruebas de layout
├── docs/
│   └── screenshots/    # Capturas usadas en los README
├── internal/
│   ├── i18n/           # Selección y búsqueda bilingüe (en/es)
│   ├── deadlock/       # Cliente API, rutas, evaluación y generador híbrido
│   ├── progression/    # Catálogo, cadenas de mejora y simulación de inventario
│   ├── lolalytics/     # Cliente de estadísticas de LoL
│   ├── lolbuild/       # Planificador de ruta de LoL y reglas de misión 2026
│   ├── ddragon/        # Datos estáticos e imágenes de Data Dragon (validadas)
│   ├── clean/          # Puntuación de Wilson y limpieza de builds
│   ├── procmon/        # Monitor de procesos y sonda Live Client Data de LoL
│   ├── ui/             # Vistas Bubble Tea, tarjetas y navegación
│   └── cache/          # Caché en disco (TTL, stale-if-error)
└── testdata/           # Fixtures para tests y modo offline
```

---

## Fuentes de datos y créditos

- **Deadlock:** [deadlock-api.com](https://deadlock-api.com) (API comunitaria). Los datos e imágenes pertenecen a Valve.
- **League of Legends:** [lolalytics.com](https://lolalytics.com) para estadísticas y [Data Dragon](https://developer.riotgames.com/docs/lol#data-dragon) para nombres e iconos.
- **Live Client Data API** (`127.0.0.1:2999`) para detectar el campeón activo en partida.

*Deadlock es una marca registrada de Valve Corporation. League of Legends y Riot Games son marcas registradas de Riot Games, Inc. Este proyecto no está afiliado, respaldado ni patrocinado por ninguna de las dos compañías.*

## Licencia

MIT — consulta el archivo [LICENSE](LICENSE). Los datos y recursos visuales de los juegos siguen siendo propiedad de sus respectivos dueños.
