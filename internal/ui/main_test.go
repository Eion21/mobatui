package ui

import (
	"os"
	"testing"

	"github.com/Eion21/mobatui/internal/i18n"
)

// TestMain aísla las preferencias persistentes de los tests: ningún
// test debe leer ni escribir la configuración real del usuario.
func TestMain(m *testing.M) {
	i18n.Set(i18n.ES)
	f, err := os.CreateTemp("", "mobatui-test-config-*.json")
	if err != nil {
		os.Exit(1)
	}
	os.Setenv("MOBATUI_CONFIG", f.Name())
	os.Exit(m.Run())
}
