package settingstests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"consen-scribble/internal/git"
	. "consen-scribble/internal/settings"
)

// isolateConfigDir points os.UserConfigDir at a temp dir on every OS.
func isolateConfigDir(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustWrite(t *testing.T, path string, data []byte, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, perm); err != nil {
		t.Fatal(err)
	}
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.json")
	return NewStore(p), p
}

func TestDefaultPathInConfigDir(t *testing.T) {
	dir := isolateConfigDir(t)
	want := filepath.Join(dir, "consen-scribble", "settings.json")
	if got := DefaultPath(); got != want {
		t.Fatalf("DefaultPath = %q, want %q", got, want)
	}
}

func assertDefaults(t *testing.T, f File) {
	t.Helper()
	if f.Version != 1 {
		t.Fatalf("Version = %d", f.Version)
	}
	if f.Values == nil || len(f.Values) != 0 || f.Scripts == nil || len(f.Scripts) != 0 ||
		f.Dashboard.Categories == nil || len(f.Dashboard.Categories) != 0 ||
		f.Dashboard.Pinned == nil || len(f.Dashboard.Pinned) != 0 {
		t.Fatalf("defaults must be non-nil and empty: %+v", f)
	}
}

func TestLoadMissing(t *testing.T) {
	s, _ := newStore(t)
	res, err := s.Load()
	if err != nil || res.Exists {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	assertDefaults(t, res.File)
}

func TestSaveAndLoadValues(t *testing.T) {
	s, p := newStore(t)
	if err := s.SaveValues(map[string]json.RawMessage{"theme": raw(`"light"`), "tabSize": raw("4")}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Load()
	if err != nil || !res.Exists {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	if string(res.File.Values["theme"]) != `"light"` || string(res.File.Values["tabSize"]) != "4" {
		t.Fatalf("values = %v", res.File.Values)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), `"version": 1`) {
		t.Fatalf("file lacks indented version: %s", data)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(p)
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", st.Mode().Perm())
		}
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".*.consen-*.tmp"))
	if len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestSectionsDoNotClobber(t *testing.T) {
	s, _ := newStore(t)
	if err := s.SaveScripts([]Script{{ID: "a", Name: "A", Command: "x", Mode: "progress"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"k": raw("1")}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDashboard(Dashboard{Pinned: []string{"/r"}}); err != nil {
		t.Fatal(err)
	}
	res, _ := s.Load()
	f := res.File
	if len(f.Scripts) != 1 || f.Scripts[0].ID != "a" || string(f.Values["k"]) != "1" ||
		len(f.Dashboard.Pinned) != 1 || f.Dashboard.Pinned[0] != "/r" {
		t.Fatalf("clobbered: %+v", f)
	}
}

func TestLoadCorruptMovesAside(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte("{not json"), 0o600)
	res, err := s.Load()
	if err != nil || res.Exists {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	m, _ := filepath.Glob(p + ".corrupt-*")
	if len(m) != 1 {
		t.Fatalf("backups = %v", m)
	}
	if !strings.Contains(res.Warning, "could not be read") || !strings.Contains(res.Warning, m[0]) {
		t.Fatalf("warning = %q", res.Warning)
	}
	if b, _ := os.ReadFile(m[0]); string(b) != "{not json" {
		t.Fatalf("backup bytes = %q", b)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("s.json still exists")
	}
	assertDefaults(t, res.File)
}

func TestCorruptBackupsAreUnique(t *testing.T) {
	s, p := newStore(t)
	for i := 0; i < 3; i++ {
		mustWrite(t, p, []byte("{bad"+string(rune('a'+i))), 0o600)
		if _, err := s.Load(); err != nil {
			t.Fatal(err)
		}
	}
	m, _ := filepath.Glob(p + ".corrupt-*")
	if len(m) != 3 {
		t.Fatalf("backups = %v", m)
	}
}

func TestPeekDoesNotMoveCorrupt(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte("{not json"), 0o600)
	f, err := s.Peek()
	if err == nil {
		t.Fatal("Peek of a corrupt file must return an error")
	}
	assertDefaults(t, f)
	if b, _ := os.ReadFile(p); string(b) != "{not json" {
		t.Fatalf("file changed: %q", b)
	}
	if m, _ := filepath.Glob(p + ".corrupt-*"); len(m) != 0 {
		t.Fatalf("backups = %v", m)
	}
}

func TestPeekMissingAndNoPath(t *testing.T) {
	s, _ := newStore(t)
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	assertDefaults(t, f)
	f, err = NewStore("").Peek()
	if err != nil {
		t.Fatal(err)
	}
	assertDefaults(t, f)
}

func TestSaveOverCorruptKeepsBackup(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte("{not json"), 0o600)
	if err := s.SaveValues(map[string]json.RawMessage{"a": raw("1")}); err != nil {
		t.Fatal(err)
	}
	m, _ := filepath.Glob(p + ".corrupt-*")
	if len(m) != 1 {
		t.Fatalf("backups = %v", m)
	}
	res, _ := s.Load()
	if string(res.File.Values["a"]) != "1" {
		t.Fatalf("values = %v", res.File.Values)
	}
}

func TestNewerVersionIsReadOnly(t *testing.T) {
	s, p := newStore(t)
	orig := `{"version": 2, "values": {"a": 1}, "scripts": [{"id":"s","name":"S"}], "dashboard": {"pinned": ["/r"]}}`
	mustWrite(t, p, []byte(orig), 0o600)
	res, err := s.Load()
	if err != nil || !res.ReadOnly || string(res.File.Values["a"]) != "1" {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	pf, err := s.Peek()
	if err != nil || string(pf.Values["a"]) != "1" {
		t.Fatalf("Peek = %+v, %v", pf, err)
	}
	if len(res.File.Scripts) != 1 || len(res.File.Dashboard.Pinned) != 1 || res.File.Dashboard.Pinned[0] != "/r" {
		t.Fatalf("Load lost sections: %+v", res.File)
	}
	if len(pf.Scripts) != 1 || len(pf.Dashboard.Pinned) != 1 || pf.Dashboard.Pinned[0] != "/r" {
		t.Fatalf("Peek lost sections: %+v", pf)
	}
	for _, e := range []error{
		s.SaveValues(map[string]json.RawMessage{"a": raw("2")}),
		s.SaveScripts(nil),
		s.SaveDashboard(Dashboard{}),
	} {
		if !errors.Is(e, ErrNewerVersion) {
			t.Fatalf("err = %v", e)
		}
	}
	if b, _ := os.ReadFile(p); string(b) != orig {
		t.Fatalf("file changed: %s", b)
	}
}

func TestVersionZeroIsOne(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte(`{"values": {"a": true}}`), 0o600)
	res, err := s.Load()
	if err != nil || res.ReadOnly || res.File.Version != 1 {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"a": raw("false")}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), `"version": 1`) {
		t.Fatalf("file = %s", b)
	}
}

func TestNoConfigDir(t *testing.T) {
	s := NewStore("")
	res, err := s.Load()
	if err != nil || res.Exists {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	assertDefaults(t, res.File)
	if err := s.SaveValues(map[string]json.RawMessage{"a": raw("1")}); !errors.Is(err, ErrNoConfigDir) {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateDashboard(t *testing.T) {
	_, err := ValidateDashboard(Dashboard{Categories: []Category{{Name: " A ", Repos: []string{"/x", ""}}, {Name: "a", Repos: []string{"/y"}}}})
	if err == nil || err.Error() != `a category named "a" exists` {
		t.Fatalf("err = %v", err)
	}
	d, err := ValidateDashboard(Dashboard{Categories: []Category{{Name: "A", Repos: []string{"/x"}}, {Name: "B", Repos: []string{"/x", "/y"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Categories[0].Repos) != 1 || len(d.Categories[1].Repos) != 1 || d.Categories[1].Repos[0] != "/y" {
		t.Fatalf("d = %+v", d)
	}
	if d.Pinned == nil {
		t.Fatal("Pinned nil")
	}
	d, err = ValidateDashboard(Dashboard{Categories: []Category{{Name: " A ", Repos: []string{"", "/x"}}}})
	if err != nil || d.Categories[0].Name != "A" || len(d.Categories[0].Repos) != 1 {
		t.Fatalf("d = %+v, %v", d, err)
	}
	if _, err = ValidateDashboard(Dashboard{Categories: []Category{{Name: "  ", Repos: nil}}}); err == nil || err.Error() != "category name is required" {
		t.Fatalf("err = %v", err)
	}
	if _, err = ValidateDashboard(Dashboard{Categories: []Category{{Name: strings.Repeat("a", 101), Repos: nil}}}); err == nil || err.Error() != "category name is too long" {
		t.Fatalf("err = %v", err)
	}
	// R24: the limit counts characters, not bytes.
	if _, err = ValidateDashboard(Dashboard{Categories: []Category{{Name: strings.Repeat("ế", 100), Repos: nil}}}); err != nil {
		t.Fatalf("100 runes must pass: %v", err)
	}
	if _, err = ValidateDashboard(Dashboard{Categories: []Category{{Name: strings.Repeat("ế", 101), Repos: nil}}}); err == nil {
		t.Fatal("101 runes must fail")
	}
}

func TestSaveDashboardValidates(t *testing.T) {
	s, _ := newStore(t)
	if err := s.SaveDashboard(Dashboard{Categories: []Category{{Name: "", Repos: nil}}}); err == nil {
		t.Fatal("want validation error")
	}
	if err := s.SaveDashboard(Dashboard{Categories: []Category{{Name: "A", Repos: []string{"/x"}}, {Name: "B", Repos: []string{"/x"}}}}); err != nil {
		t.Fatal(err)
	}
	res, _ := s.Load()
	if len(res.File.Dashboard.Categories[1].Repos) != 0 {
		t.Fatalf("cleaned value not saved: %+v", res.File.Dashboard)
	}
}

func TestRepoSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := SaveRepo(dir, map[string]json.RawMessage{"tabSize": raw("8")}); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRepo(dir)
	if err != nil || string(r.Values["tabSize"]) != "8" {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen.json")); err != nil {
		t.Fatal(err)
	}
	if err := SaveRepo(dir, map[string]json.RawMessage{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen.json")); !os.IsNotExist(err) {
		t.Fatal("file should be removed")
	}
	if err := SaveRepo(dir, nil); err != nil {
		t.Fatalf("removing a missing file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen.json")); !os.IsNotExist(err) {
		t.Fatal("SaveRepo(nil) created the file")
	}
	r, err = LoadRepo(dir)
	if err != nil || r.Values == nil || len(r.Values) != 0 {
		t.Fatalf("missing = %+v, %v", r, err)
	}
}

func TestRepoSettingsCorrupt(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "consen.json"), []byte("{bad"), 0o644)
	r, err := LoadRepo(dir)
	if err != nil || r.Values == nil || len(r.Values) != 0 {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
	if !strings.Contains(r.Warning, "consen.json.corrupt-") {
		t.Fatalf("warning = %q", r.Warning)
	}
	assertRepoBackup(t, dir)
}

func assertRepoBackup(t *testing.T, dir string) {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(dir, "consen.json.corrupt-*"))
	if len(m) != 1 {
		t.Fatalf("backups = %v", m)
	}
	if b, _ := os.ReadFile(m[0]); string(b) != "{bad" {
		t.Fatalf("backup bytes = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen.json")); !os.IsNotExist(err) {
		t.Fatal("consen.json still exists")
	}
}

func TestSaveRepoOverCorrupt(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "consen.json"), []byte("{bad"), 0o644)
	if err := SaveRepo(dir, map[string]json.RawMessage{"tabSize": raw("4")}); err != nil {
		t.Fatal(err)
	}
	m, _ := filepath.Glob(filepath.Join(dir, "consen.json.corrupt-*"))
	if len(m) != 1 {
		t.Fatalf("backups = %v", m)
	}
	if b, _ := os.ReadFile(m[0]); string(b) != "{bad" {
		t.Fatalf("backup bytes = %q", b)
	}
	r, err := LoadRepo(dir)
	if err != nil || string(r.Values["tabSize"]) != "4" {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
}

func TestNewerVersionWithUnknownShapeIsNotCorrupt(t *testing.T) {
	s, p := newStore(t)
	orig := `{"version":2,"dashboard":{"pinned":[{"path":"/r"}]}}`
	mustWrite(t, p, []byte(orig), 0o600)
	res, err := s.Load()
	if err != nil || !res.ReadOnly || res.Warning == "" {
		t.Fatalf("Load = %+v, %v", res, err)
	}
	if _, err := s.Peek(); err != nil {
		t.Fatalf("Peek: %v", err)
	}
	for _, e := range []error{s.SaveValues(nil), s.SaveScripts(nil), s.SaveDashboard(Dashboard{})} {
		if !errors.Is(e, ErrNewerVersion) {
			t.Fatalf("err = %v", e)
		}
	}
	if m, _ := filepath.Glob(p + ".corrupt-*"); len(m) != 0 {
		t.Fatalf("backups = %v", m)
	}
	if b, _ := os.ReadFile(p); string(b) != orig {
		t.Fatalf("file changed: %s", b)
	}

	dir := t.TempDir()
	rp := filepath.Join(dir, "consen.json")
	rorig := `{"version":2,"values":[1]}`
	mustWrite(t, rp, []byte(rorig), 0o644)
	r, err := LoadRepo(dir)
	if err != nil || !r.ReadOnly || r.Values == nil {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
	if err := SaveRepo(dir, map[string]json.RawMessage{"a": raw("1")}); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v", err)
	}
	if m, _ := filepath.Glob(rp + ".corrupt-*"); len(m) != 0 {
		t.Fatalf("backups = %v", m)
	}
	if b, _ := os.ReadFile(rp); string(b) != rorig {
		t.Fatalf("file changed: %s", b)
	}
}

func TestConcurrentLoadRepoCorrupt(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "consen.json"), []byte("{bad"), 0o644)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := LoadRepo(dir)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	assertRepoBackup(t, dir)
}

func TestRepoSettingsNewerVersion(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "consen.json")
	mustWrite(t, p, []byte(`{"version": 3, "values": {"tabSize": 2}}`), 0o644)
	r, err := LoadRepo(dir)
	if err != nil || !r.ReadOnly || string(r.Values["tabSize"]) != "2" {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
	if err := SaveRepo(dir, map[string]json.RawMessage{"tabSize": raw("4")}); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v", err)
	}
}

func TestWriteAtomicReplaces(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "f")
	if err := WriteAtomic(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "two" {
		t.Fatalf("got %q", b)
	}
}

func gitEnv(t *testing.T) {
	t.Helper()
	isolateConfigDir(t)
	h := os.Getenv("HOME")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(h, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func resolved(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRepoSettingsLinkedWorktreeAndSubmodule(t *testing.T) {
	gitEnv(t)
	root := t.TempDir()
	main := filepath.Join(root, "main")
	lib := filepath.Join(root, "libsrc")
	for _, d := range []string{main, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, d, "init", "-q")
		run(t, d, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "c")
	}
	wt := filepath.Join(root, "wt")
	run(t, main, "worktree", "add", "-q", wt, "-b", "w")
	ctx := context.Background()
	locM, err := (&git.Runner{Dir: main}).Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	locW, err := (&git.Runner{Dir: wt}).Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if resolved(t, locW.CommonDir) != resolved(t, locM.CommonDir) {
		t.Fatalf("common dirs differ: %q vs %q", locW.CommonDir, locM.CommonDir)
	}
	if err := SaveRepo(locW.CommonDir, map[string]json.RawMessage{"tabSize": raw("2")}); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRepo(locM.CommonDir)
	if err != nil || string(r.Values["tabSize"]) != "2" {
		t.Fatalf("LoadRepo = %+v, %v", r, err)
	}
	run(t, main, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "--", lib, "lib")
	locS, err := (&git.Runner{Dir: filepath.Join(main, "lib")}).Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(locS.CommonDir, filepath.Join("modules", "lib")) {
		t.Fatalf("submodule CommonDir = %q", locS.CommonDir)
	}
	if resolved(t, locS.CommonDir) == resolved(t, locM.CommonDir) {
		t.Fatal("submodule shares the main common dir")
	}
}

func TestBuildDashboardViewNeverNil(t *testing.T) {
	v := BuildDashboardView(File{}, nil, nil, func(s string) string { return s })
	if v.Recent == nil || v.Paths == nil || v.Dashboard.Categories == nil || v.Dashboard.Pinned == nil {
		t.Fatalf("nil slice in %+v", v)
	}
	b, _ := json.Marshal(v.Recent)
	if string(b) != "[]" {
		t.Fatalf("recent = %s", b)
	}
	if v.ReadOnly || v.Warning != "" {
		t.Fatalf("unexpected %+v", v)
	}
}

func TestBuildDashboardViewUnionKeepsOrderOnce(t *testing.T) {
	f := File{Dashboard: Dashboard{Pinned: []string{"/c", ""}, Categories: []Category{{Name: "W", Repos: []string{"/b", "/d"}}}}}
	v := BuildDashboardView(f, nil, []string{"/a", "/b", "/c"}, func(s string) string { return s })
	want := []string{"/a", "/b", "/c", "/d"}
	if strings.Join(v.Paths, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %v, want %v", v.Paths, want)
	}
}

func TestBuildDashboardViewDamagedIsReadOnlyAndRedacted(t *testing.T) {
	err := errors.New("settings file https://user:secret@example.com/x is damaged")
	f := File{Dashboard: Dashboard{Pinned: []string{"/leak"}}}
	v := BuildDashboardView(f, err, []string{"/a"}, git.RedactURL)
	if !v.ReadOnly {
		t.Fatal("a damaged file must be read-only")
	}
	if strings.Contains(v.Warning, "secret") || !strings.Contains(v.Warning, "damaged") {
		t.Fatalf("warning = %q", v.Warning)
	}
	if len(v.Dashboard.Pinned) != 0 || len(v.Dashboard.Categories) != 0 || v.Dashboard.Pinned == nil {
		t.Fatalf("dashboard should be the empty defaults: %+v", v.Dashboard)
	}
	if strings.Join(v.Paths, ",") != "/a" {
		t.Fatalf("paths = %v", v.Paths)
	}
}

func TestBuildDashboardViewNewerVersionIsReadOnly(t *testing.T) {
	f := File{Version: Version + 1, Dashboard: Dashboard{Pinned: []string{"/p"}}}
	v := BuildDashboardView(f, nil, nil, func(s string) string { return s })
	if !v.ReadOnly || v.Warning != ErrNewerVersion.Error() {
		t.Fatalf("got %+v", v)
	}
	if strings.Join(v.Dashboard.Pinned, ",") != "/p" || strings.Join(v.Paths, ",") != "/p" {
		t.Fatalf("content lost: %+v", v)
	}
}
