// Package i18n centralizes bilingual (Spanish/English) selection and
// lightweight string lookup for CLI output and the Bubble Tea UI.
//
// The package defaults to Spanish at init time so existing unit tests
// outside main remain deterministic, while main resolves the effective
// language from -lang, config.json, environment variables, and defaults
// to English when no supported locale is configured.
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Lang identifies a supported UI language.
type Lang string

const (
	ES Lang = "es"
	EN Lang = "en"
)

// activeLang stores 0 for ES (default at package init) and 1 for EN.
var activeLang atomic.Int32

// Current returns the active language.
func Current() Lang {
	if activeLang.Load() == 1 {
		return EN
	}
	return ES
}

// Set updates the active language atomically. Any value other than EN
// falls back to ES.
func Set(l Lang) {
	if l == EN {
		activeLang.Store(1)
		return
	}
	activeLang.Store(0)
}

// IsEN reports whether the active language is English.
func IsEN() bool {
	return activeLang.Load() == 1
}

// Pick returns en when English is active, otherwise es.
func Pick(es, en string) string {
	if IsEN() {
		return en
	}
	return es
}

// Pickf formats either esFmt or enFmt depending on the active language.
func Pickf(esFmt, enFmt string, args ...any) string {
	return fmt.Sprintf(Pick(esFmt, enFmt), args...)
}

// Parse normalizes a locale string (such as "en_US.UTF-8", "es-CR", or
// "ES@euro") to a supported Lang.
func Parse(s string) (Lang, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "", false
	}
	if i := strings.IndexAny(s, "_-.@"); i >= 0 {
		s = s[:i]
	}
	switch s {
	case "es":
		return ES, true
	case "en":
		return EN, true
	default:
		return "", false
	}
}

// Detect inspects locale environment variables in priority order and
// returns the first supported language, defaulting to EN.
func Detect(getenv func(string) string) Lang {
	if getenv == nil {
		return EN
	}
	for _, key := range []string{"MOBATUI_LANG", "LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		val := strings.TrimSpace(getenv(key))
		if val == "" {
			continue
		}
		if key == "LANGUAGE" {
			for _, part := range strings.Split(val, ":") {
				if l, ok := Parse(part); ok {
					return l
				}
			}
			continue
		}
		if l, ok := Parse(val); ok {
			return l
		}
	}
	return EN
}

// Resolve picks the effective language using precedence:
// -lang flag > config.json "lang" > environment detection (default EN).
func Resolve(flagVal, cfgVal string, getenv func(string) string) (Lang, error) {
	f := strings.TrimSpace(flagVal)
	if f != "" && !strings.EqualFold(f, "auto") {
		l, ok := Parse(f)
		if !ok {
			return "", fmt.Errorf("invalid language %q: use en, es, or auto", flagVal)
		}
		return l, nil
	}
	c := strings.TrimSpace(cfgVal)
	if c != "" && !strings.EqualFold(c, "auto") {
		if l, ok := Parse(c); ok {
			return l, nil
		}
	}
	return Detect(getenv), nil
}

// DefaultDataDragonLocale returns the matching Data Dragon locale code.
func DefaultDataDragonLocale(l Lang) string {
	if l == ES {
		return "es_ES"
	}
	return "en_US"
}
