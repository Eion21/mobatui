package main

// Pruebas de `--version` / `-version` sobre el binario real.
//
// Se compila el programa y se ejecuta como subproceso con un HOME y un
// XDG_CACHE_HOME apuntando a un directorio vacío y de solo lectura, para
// demostrar que consultar la versión NO crea caché, NO carga datos y NO
// toca la red (si lo hiciera, fallaría o tardaría).

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

var stableTagRE = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// buildMobatuiArgs compila el binario con argumentos extra de `go build`.
func buildMobatuiArgs(t *testing.T, extra ...string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "mobatui")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	args := append([]string{"build", "-o", exe}, extra...)
	args = append(args, ".")
	cmd := exec.Command("go", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

// buildMobatui compila el binario en un directorio temporal.
func buildMobatui(t *testing.T, ldflags ...string) string {
	t.Helper()
	var extra []string
	if len(ldflags) > 0 {
		extra = append(extra, "-ldflags", strings.Join(ldflags, " "))
	}
	return buildMobatuiArgs(t, extra...)
}

// runIsolated ejecuta el binario con un HOME limpio y sin caché previa.
func runIsolated(t *testing.T, exe string, args ...string) (string, time.Duration) {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command(exe, args...)
	cmd.Env = []string{
		"HOME=" + home,
		"XDG_CACHE_HOME=" + filepath.Join(home, "cache"),
		"PATH=" + os.Getenv("PATH"),
		// Que un fallo de red sea inmediato y visible.
		"HTTP_PROXY=http://127.0.0.1:9",
		"HTTPS_PROXY=http://127.0.0.1:9",
	}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", exe, args, err, out)
	}
	// Nada debe haberse escrito en el HOME del usuario.
	if entries, err := os.ReadDir(home); err == nil && len(entries) > 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("--version creó archivos en HOME: %v", names)
	}
	return string(out), elapsed
}

// TestVersionFlagNoInicializaNada: las tres formas de pedir la versión
// deben responder sin arrancar la TUI ni crear caché.
func TestVersionFlagNoInicializaNada(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t)

	for _, flag := range []string{"--version", "-version"} {
		t.Run(flag, func(t *testing.T) {
			out, elapsed := runIsolated(t, exe, flag)
			if !strings.HasPrefix(out, "mobatui ") {
				t.Fatalf("salida inesperada:\n%s", out)
			}
			for _, want := range []string{"source:", "commit:", "go:", "platform:"} {
				if !strings.Contains(out, want) {
					t.Errorf("falta %q en la salida:\n%s", want, out)
				}
			}
			// Sin TUI ni red: debe ser casi instantáneo.
			if elapsed > 5*time.Second {
				t.Errorf("tardó %v: parece que hizo trabajo de más", elapsed)
			}
		})
	}
}

// TestVersionReleaseInyectada: con ldflags, la versión de release manda.
func TestVersionReleaseInyectada(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t,
		"-X", "github.com/Eion21/mobatui/internal/version.injected=0.2.0")

	out, _ := runIsolated(t, exe, "--version")
	if !strings.HasPrefix(out, "mobatui 0.2.0\n") {
		t.Fatalf("la versión inyectada no se usó:\n%s", out)
	}
	if !strings.Contains(out, "source:   ldflags") {
		t.Errorf("la fuente debía ser ldflags:\n%s", out)
	}
}

// exactStableHeadTags devuelve los tags estables (vMAJOR.MINOR.PATCH)
// que apuntan exactamente a HEAD cuando el árbol de trabajo está limpio.
func exactStableHeadTags(t *testing.T) []string {
	t.Helper()
	statusOut, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil || strings.TrimSpace(string(statusOut)) != "" {
		return nil
	}
	tagOut, err := exec.Command("git", "tag", "--points-at", "HEAD").Output()
	if err != nil {
		return nil
	}
	var tags []string
	for _, line := range strings.Split(strings.TrimSpace(string(tagOut)), "\n") {
		tag := strings.TrimSpace(line)
		if stableTagRE.MatchString(tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// TestVersionGoInstallBuildInfo: sin ldflags, la versión del módulo
// (la que fija `go install ...@vX.Y.Z` o un checkout limpio de un tag
// estable) se usa si existe; en otro caso cae a desarrollo.
func TestVersionGoInstallBuildInfo(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t)
	out, _ := runIsolated(t, exe, "--version")

	if !strings.HasPrefix(out, "mobatui ") {
		t.Fatalf("salida inesperada:\n%s", out)
	}
	if !strings.Contains(out, "commit:   ") {
		t.Errorf("falta el commit:\n%s", out)
	}
	if strings.Contains(out, "(unknown)") {
		t.Errorf("se esperaba un commit conocido:\n%s", out)
	}
	if strings.Contains(out, "source:   ldflags") {
		t.Errorf("sin ldflags no debía usar fuente ldflags:\n%s", out)
	}

	if tags := exactStableHeadTags(t); len(tags) > 0 {
		if !strings.Contains(out, "source:   buildinfo") {
			t.Errorf("en commit etiquetado limpio (%v) la fuente debía ser buildinfo:\n%s", tags, out)
		}
		matched := false
		for _, tag := range tags {
			if strings.HasPrefix(out, "mobatui "+strings.TrimPrefix(tag, "v")+"\n") {
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("la versión no coincide con los tags estables en HEAD (%v):\n%s", tags, out)
		}
		return
	}

	// En un build local sin tag exacto limpio debe caer al marcador de
	// desarrollo con el commit, no anunciar una versión inventada.
	if !strings.Contains(out, "(devel)") {
		t.Fatalf("se esperaba marcador de desarrollo:\n%s", out)
	}
	if !strings.Contains(out, "source:   (devel)") {
		t.Errorf("la fuente debía ser (devel):\n%s", out)
	}
}

// TestVersionSinVCSDaDevel garantiza que el fallback de desarrollo se
// verifique siempre, incluso cuando HEAD está en un tag estable limpio.
func TestVersionSinVCSDaDevel(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatuiArgs(t, "-buildvcs=false")
	out, _ := runIsolated(t, exe, "--version")

	if !strings.HasPrefix(out, "mobatui (devel)\n") {
		t.Fatalf("sin VCS se esperaba mobatui (devel):\n%s", out)
	}
	if !strings.Contains(out, "source:   (devel)") {
		t.Errorf("la fuente debía ser (devel):\n%s", out)
	}
	if !strings.Contains(out, "commit:   (unknown)") {
		t.Errorf("sin VCS el commit debía ser (unknown):\n%s", out)
	}
}

// TestHelpMuestraVersion: --help debe anunciar la versión y las opciones.
func TestHelpMuestraVersion(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t)
	home := t.TempDir()
	cmd := exec.Command(exe, "--help")
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	// --help de flag sale con código 0 en Go 1.17+ (ErrHelp).
	if err != nil && !strings.Contains(string(out), "Usage:") {
		t.Fatalf("--help: %v\n%s", err, out)
	}
	text := string(out)
	for _, want := range []string{"mobatui ", "Usage:", "Options:", "-lang", "-version", "-offline", "-data"} {
		if !strings.Contains(text, want) {
			t.Errorf("--help no menciona %q:\n%s", want, text)
		}
	}
}

func TestVersionAndHelpSpanish(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t)

	// Via -lang es flag.
	out, _ := runIsolated(t, exe, "-lang", "es", "--version")
	for _, want := range []string{"fuente:", "plataforma:"} {
		if !strings.Contains(out, want) {
			t.Errorf("-lang es --version missing %q:\n%s", want, out)
		}
	}

	home := t.TempDir()
	helpCmd := exec.Command(exe, "-lang", "es", "--help")
	helpCmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	helpOut, _ := helpCmd.CombinedOutput()
	for _, want := range []string{"Uso:", "Opciones:"} {
		if !strings.Contains(string(helpOut), want) {
			t.Errorf("-lang es --help missing %q:\n%s", want, helpOut)
		}
	}

	// Via LANG=es_ES.UTF-8 env var.
	envCmd := exec.Command(exe, "--version")
	envCmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=es_ES.UTF-8"}
	envOut, err := envCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("LANG=es_ES.UTF-8 --version: %v\n%s", err, envOut)
	}
	for _, want := range []string{"fuente:", "plataforma:"} {
		if !strings.Contains(string(envOut), want) {
			t.Errorf("LANG=es_ES.UTF-8 --version missing %q:\n%s", want, envOut)
		}
	}
}

func TestInvalidLangFlagExitsNonZero(t *testing.T) {
	if testing.Short() {
		t.Skip("compila un binario: fuera de -short")
	}
	exe := buildMobatui(t)
	home := t.TempDir()
	cmd := exec.Command(exe, "-lang", "zz", "--version")
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected non-zero exit for -lang zz, got output:\n%s", out)
	}
	if !strings.Contains(string(out), "invalid language") {
		t.Errorf("expected invalid language message, got:\n%s", out)
	}
}
