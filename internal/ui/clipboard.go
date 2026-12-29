package ui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/Eion21/mobatui/internal/i18n"
)

var clipboardFn = systemClipboard

func copyToClipboard(text string) (string, error) {
	return clipboardFn(text)
}

func systemClipboard(text string) (string, error) {
	var (
		bin  string
		args []string
	)
	switch runtime.GOOS {
	case "darwin":
		if p, err := exec.LookPath("pbcopy"); err == nil {
			bin = p
		}
	case "windows":
		if p, err := exec.LookPath("clip.exe"); err == nil {
			bin = p
		}
	default:
		switch {
		case hasCmd("wl-copy"):
			bin = "wl-copy"
		case hasCmd("xclip"):
			bin = "xclip"
			args = []string{"-selection", "clipboard"}
		case hasCmd("xsel"):
			bin = "xsel"
			args = []string{"--clipboard", "--input"}
		}
	}
	if bin == "" {
		return "", fmt.Errorf("%s", i18n.Pick(
			"sin utilidad de portapapeles (instala wl-copy, xclip o xsel)",
			"no clipboard utility found (install wl-copy, xclip, or xsel)",
		))
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return bin, err
	}
	return bin, nil
}

func hasCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
