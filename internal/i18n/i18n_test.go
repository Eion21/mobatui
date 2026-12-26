package i18n

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in     string
		want   Lang
		wantOK bool
	}{
		{"es", ES, true},
		{"ES", ES, true},
		{"es_ES.UTF-8", ES, true},
		{"es-CR", ES, true},
		{"es@euro", ES, true},
		{"en", EN, true},
		{"en_US.UTF-8", EN, true},
		{"  en-GB  ", EN, true},
		{"", "", false},
		{"C", "", false},
		{"POSIX", "", false},
		{"fr_FR.UTF-8", "", false},
		{"auto", "", false},
	}
	for _, tc := range cases {
		got, ok := Parse(tc.in)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("Parse(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestDetect(t *testing.T) {
	envOf := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name string
		env  map[string]string
		want Lang
	}{
		{"unset defaults to EN", map[string]string{}, EN},
		{"LANG=C defaults to EN", map[string]string{"LANG": "C"}, EN},
		{"LANG=es_ES.UTF-8", map[string]string{"LANG": "es_ES.UTF-8"}, ES},
		{"LANGUAGE list first supported", map[string]string{"LANGUAGE": "fr:es_CR:en"}, ES},
		{"LANGUAGE skips unsupported", map[string]string{"LANGUAGE": "de:en_US:es"}, EN},
		{"LC_MESSAGES beats LANG", map[string]string{"LC_MESSAGES": "es_MX", "LANG": "en_US.UTF-8"}, ES},
		{"LC_ALL beats LC_MESSAGES", map[string]string{"LC_ALL": "en_US.UTF-8", "LC_MESSAGES": "es_ES"}, EN},
		{"MOBATUI_LANG beats LC_ALL", map[string]string{"MOBATUI_LANG": "es", "LC_ALL": "en_US.UTF-8"}, ES},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Detect(envOf(tc.env)); got != tc.want {
				t.Errorf("Detect() = %q, want %q", got, tc.want)
			}
		})
	}
	if got := Detect(nil); got != EN {
		t.Errorf("Detect(nil) = %q, want %q", got, EN)
	}
}

func TestResolve(t *testing.T) {
	esEnv := func(k string) string {
		if k == "LANG" {
			return "es_ES.UTF-8"
		}
		return ""
	}
	enEnv := func(k string) string {
		if k == "LANG" {
			return "en_US.UTF-8"
		}
		return ""
	}

	if got, err := Resolve("en", "es", esEnv); err != nil || got != EN {
		t.Errorf("flag wins: got (%q, %v), want (%q, nil)", got, err, EN)
	}
	if got, err := Resolve("auto", "es", enEnv); err != nil || got != ES {
		t.Errorf("auto falls back to config: got (%q, %v), want (%q, nil)", got, err, ES)
	}
	if got, err := Resolve("", "auto", esEnv); err != nil || got != ES {
		t.Errorf("config auto falls back to env: got (%q, %v), want (%q, nil)", got, err, ES)
	}
	if got, err := Resolve("", "invalid", enEnv); err != nil || got != EN {
		t.Errorf("invalid config falls back to env: got (%q, %v), want (%q, nil)", got, err, EN)
	}
	if _, err := Resolve("zz", "", enEnv); err == nil || !strings.Contains(err.Error(), "invalid language") {
		t.Errorf("invalid flag should error, got %v", err)
	}
}

func TestSetCurrentPickAndLocale(t *testing.T) {
	t.Cleanup(func() { Set(ES) })

	Set(ES)
	if Current() != ES || IsEN() {
		t.Fatalf("expected ES, got %q", Current())
	}
	if got := Pick("hola", "hello"); got != "hola" {
		t.Errorf("Pick ES = %q", got)
	}
	if got := Pickf("paso %d", "step %d", 3); got != "paso 3" {
		t.Errorf("Pickf ES = %q", got)
	}
	if got := DefaultDataDragonLocale(ES); got != "es_ES" {
		t.Errorf("DefaultDataDragonLocale(ES) = %q", got)
	}

	Set(EN)
	if Current() != EN || !IsEN() {
		t.Fatalf("expected EN, got %q", Current())
	}
	if got := Pick("hola", "hello"); got != "hello" {
		t.Errorf("Pick EN = %q", got)
	}
	if got := Pickf("paso %d", "step %d", 3); got != "step 3" {
		t.Errorf("Pickf EN = %q", got)
	}
	if got := DefaultDataDragonLocale(EN); got != "en_US" {
		t.Errorf("DefaultDataDragonLocale(EN) = %q", got)
	}
}
