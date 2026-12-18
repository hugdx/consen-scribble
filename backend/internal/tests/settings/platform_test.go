package settingstests

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	. "consen-scribble/internal/settings"
)

func TestPlatformDefaults(t *testing.T) {
	dir := isolateConfigDir(t)
	s := NewStore(filepath.Join(dir, "consen-scribble", "settings.json"))
	res, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if res.File.Terminal.Shell != "" || res.File.Terminal.Args == nil || len(res.File.Terminal.Args) != 0 {
		t.Fatalf("terminal = %+v, want empty shell and non-nil empty args", res.File.Terminal)
	}
	if res.File.Updates != (UpdatePrefs{Mode: "ask"}) {
		t.Fatalf("updates = %+v", res.File.Updates)
	}
}

func TestPlatformNormalizedOnRead(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte(`{"version":1,"terminal":{"shell":""},"updates":{"mode":""}}`), 0o600)
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if f.Terminal.Args == nil || f.Updates.Mode != "ask" {
		t.Fatalf("not normalized: %+v %+v", f.Terminal, f.Updates)
	}
	mustWrite(t, p, []byte(`{"version":1,"updates":{"mode":"bogus","lastCheck":7}}`), 0o600)
	f, err = s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if f.Updates.Mode != "ask" || f.Updates.LastCheck != 7 {
		t.Fatalf("unknown mode not normalized: %+v", f.Updates)
	}
	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Skipped = "1.0"; return nil }); err != nil {
		t.Fatalf("save after hand-edited mode: %v", err)
	}
}

func TestValidateTerminalTable(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "sh")
	cases := []struct {
		name string
		in   TerminalPrefs
		want TerminalPrefs
		err  string
	}{
		{"empty", TerminalPrefs{}, TerminalPrefs{Args: []string{}}, ""},
		{"path and args", TerminalPrefs{Shell: "  " + abs + " ", Args: []string{"--login", "-i"}}, TerminalPrefs{Shell: abs, Args: []string{"--login", "-i"}}, ""},
		{"relative", TerminalPrefs{Shell: "bash"}, TerminalPrefs{}, "terminal shell must be an absolute path"},
		{"too long", TerminalPrefs{Shell: "/" + strings.Repeat("a", 1024)}, TerminalPrefs{}, "terminal shell path is too long"},
		{"control", TerminalPrefs{Shell: "/tmp/a\nb"}, TerminalPrefs{}, "terminal shell contains a control character"},
		{"17 args", TerminalPrefs{Args: make([]string, 17)}, TerminalPrefs{}, "at most 16 shell arguments"},
		{"nul arg", TerminalPrefs{Args: []string{"a", "b", "c\x00"}}, TerminalPrefs{}, "shell argument 3 is invalid"},
		{"long arg", TerminalPrefs{Args: []string{"a", "b", strings.Repeat("x", 513)}}, TerminalPrefs{}, "shell argument 3 is invalid"},
		{"newline arg", TerminalPrefs{Args: []string{"a", "b", "c\n"}}, TerminalPrefs{}, "shell argument 3 is invalid"},
		{"escape arg", TerminalPrefs{Args: []string{"a", "b", "c\x1b"}}, TerminalPrefs{}, "shell argument 3 is invalid"},
		{"512 arg ok", TerminalPrefs{Args: []string{strings.Repeat("x", 512)}}, TerminalPrefs{Args: []string{strings.Repeat("x", 512)}}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ValidateTerminal(c.in)
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf("err = %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestSaveTerminalKeepsOtherSections(t *testing.T) {
	s, _ := newStore(t)
	if err := s.SaveScripts([]Script{{ID: "a", Name: "A"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"k": raw(`"1"`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIntegrations(func(i *Integrations) error { i.Avatars.Provider = "gravatar"; return nil }); err != nil {
		t.Fatal(err)
	}
	sh := filepath.Join(t.TempDir(), "zsh")
	if err := s.SaveTerminal(TerminalPrefs{Shell: sh, Args: []string{"-l"}}); err != nil {
		t.Fatal(err)
	}
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Scripts) != 1 || string(f.Values["k"]) != `"1"` || f.Integrations.Avatars.Provider != "gravatar" {
		t.Fatalf("other sections lost: %+v", f)
	}
	if f.Terminal.Shell != sh || !reflect.DeepEqual(f.Terminal.Args, []string{"-l"}) || f.Version != 1 {
		t.Fatalf("terminal = %+v version %d", f.Terminal, f.Version)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"k": raw(`"2"`)}); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Peek()
	if f.Terminal.Shell != sh || !reflect.DeepEqual(f.Terminal.Args, []string{"-l"}) {
		t.Fatalf("terminal changed by SaveValues: %+v", f.Terminal)
	}
}

func TestSaveTerminalRejectsInvalid(t *testing.T) {
	s, p := newStore(t)
	if err := s.SaveTerminal(TerminalPrefs{Shell: "bash"}); err == nil {
		t.Fatal("want an error")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file must not be written: %v", err)
	}
}

func TestSaveUpdates(t *testing.T) {
	s, p := newStore(t)
	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "on"; u.LastCheck = 5; return nil }); err != nil {
		t.Fatal(err)
	}
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if f.Updates != (UpdatePrefs{Mode: "on", LastCheck: 5}) {
		t.Fatalf("updates = %+v", f.Updates)
	}
	before, _ := os.ReadFile(p)

	err = s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "maybe"; return nil })
	if err == nil || err.Error() != "update mode must be ask, on or off" {
		t.Fatalf("err = %v", err)
	}
	err = s.SaveUpdates(func(u *UpdatePrefs) error { u.Skipped = strings.Repeat("v", 65); return nil })
	if err == nil || err.Error() != "skipped version is too long" {
		t.Fatalf("err = %v", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Fatal("file changed by a rejected save")
	}

	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = ""; u.Skipped = "1.2.3"; return nil }); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Peek()
	if f.Updates != (UpdatePrefs{Mode: "ask", LastCheck: 5, Skipped: "1.2.3"}) {
		t.Fatalf("updates = %+v", f.Updates)
	}
}

func TestSaveUpdatesNewerVersion(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte(`{"version":2}`), 0o600)
	err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "on"; return nil })
	if !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v, want ErrNewerVersion", err)
	}
	if err := s.SaveTerminal(TerminalPrefs{}); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v, want ErrNewerVersion", err)
	}
}

func TestSaveUpdatesRejectsControlInSkipped(t *testing.T) {
	s, _ := newStore(t)
	err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Skipped = "1.0\n"; return nil })
	if err == nil || err.Error() != "skipped version contains a control character" {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveUpdatesFnErrorKeepsFile(t *testing.T) {
	s, p := newStore(t)
	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "on"; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	boom := errors.New("boom")
	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "off"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Fatal("file changed")
	}
}

func TestTerminalAndUpdatesKeepEachOther(t *testing.T) {
	s, _ := newStore(t)
	sh := filepath.Join(t.TempDir(), "sh")
	if err := s.SaveTerminal(TerminalPrefs{Shell: sh, Args: []string{"-l"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "off"; u.LastCheck = 9; return nil }); err != nil {
		t.Fatal(err)
	}
	f, _ := s.Peek()
	if f.Terminal.Shell != sh || !reflect.DeepEqual(f.Terminal.Args, []string{"-l"}) {
		t.Fatalf("SaveUpdates changed terminal: %+v", f.Terminal)
	}
	if err := s.SaveTerminal(TerminalPrefs{}); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Peek()
	if f.Updates != (UpdatePrefs{Mode: "off", LastCheck: 9}) {
		t.Fatalf("SaveTerminal changed updates: %+v", f.Updates)
	}
}

func TestSaveUpdatesConcurrentFields(t *testing.T) {
	s, _ := newStore(t)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Mode = "on"; return nil }); err != nil {
			t.Error(err)
		}
	}()
	go func() {
		defer wg.Done()
		if err := s.SaveUpdates(func(u *UpdatePrefs) error { u.Skipped = "2.0.0"; return nil }); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	f, _ := s.Peek()
	if f.Updates.Mode != "on" || f.Updates.Skipped != "2.0.0" {
		t.Fatalf("lost a field: %+v", f.Updates)
	}
}
