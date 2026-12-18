package terminaltests

import (
	"strings"
	"testing"

	. "consen-scribble/internal/terminal"
)

func envMap(t *testing.T, env []string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		if _, dup := m[k]; dup {
			t.Errorf("name %q appears twice", k)
		}
		m[k] = v
	}
	return m
}

func appendExtra(p string) string { return p + ":/extra" }

func TestEnvironTable(t *testing.T) {
	base := []string{"TERM=dumb", "CONSEN_ASKPASS_SOCK=/x", "CONSEN_EDITOR_TOKEN=t", "PATH=/usr/bin", "HOME=/h"}

	t.Run("linux", func(t *testing.T) {
		m := envMap(t, Environ(base, "linux", "1.2.0", appendExtra))
		want := map[string]string{
			"TERM": "xterm-256color", "COLORTERM": "truecolor", "TERM_PROGRAM": "consen-scribble",
			"TERM_PROGRAM_VERSION": "1.2.0", "PATH": "/usr/bin:/extra", "HOME": "/h", "LANG": "C.UTF-8",
		}
		for k, v := range want {
			if m[k] != v {
				t.Errorf("%s = %q, want %q", k, m[k], v)
			}
		}
		for k := range m {
			if strings.HasPrefix(k, "CONSEN_") {
				t.Errorf("%s leaked", k)
			}
		}
		if len(m) != len(want) {
			t.Errorf("unexpected entries: %v", m)
		}
	})
	t.Run("darwin locale", func(t *testing.T) {
		if got := envMap(t, Environ(base, "darwin", "1", appendExtra))["LANG"]; got != "en_US.UTF-8" {
			t.Errorf("LANG = %q", got)
		}
	})
	t.Run("existing locale kept", func(t *testing.T) {
		m := envMap(t, Environ(append([]string{"LC_ALL=de_DE.UTF-8"}, base...), "linux", "1", appendExtra))
		if _, ok := m["LANG"]; ok {
			t.Errorf("LANG added despite LC_ALL")
		}
		if m["LC_ALL"] != "de_DE.UTF-8" {
			t.Errorf("LC_ALL lost")
		}
	})
	t.Run("windows", func(t *testing.T) {
		m := envMap(t, Environ([]string{`Path=C:\a`, "TERM_PROGRAM=x", "term=old"}, "windows", "1", func(p string) string { return p + `;C:\b` }))
		if m["Path"] != `C:\a;C:\b` {
			t.Errorf("Path = %q", m["Path"])
		}
		if _, ok := m["PATH"]; ok {
			t.Errorf("a second PATH entry was added")
		}
		if _, ok := m["LANG"]; ok {
			t.Errorf("LANG on windows")
		}
		if m["TERM"] != "xterm-256color" {
			t.Errorf("TERM = %q", m["TERM"])
		}
		if _, ok := m["term"]; ok {
			t.Errorf("case-variant term kept")
		}
	})
	t.Run("missing PATH", func(t *testing.T) {
		m := envMap(t, Environ([]string{"HOME=/h"}, "linux", "1", appendExtra))
		if m["PATH"] != ":/extra" {
			t.Errorf("PATH = %q", m["PATH"])
		}
	})
	t.Run("duplicates collapse", func(t *testing.T) {
		m := envMap(t, Environ([]string{"A=1", "A=2", "PATH=/p"}, "linux", "1", appendExtra))
		if m["A"] != "2" {
			t.Errorf("A = %q, want last value", m["A"])
		}
	})
}
