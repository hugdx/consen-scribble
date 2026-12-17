package recenttests

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"consen-scribble/internal/recent"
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

func TestRecentUsesNewConfigDir(t *testing.T) {
	dir := isolateConfigDir(t)
	recent.Add("/a")
	recent.Add("/b")
	if got, want := recent.Load(), []string{"/b", "/a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("loadRecent = %v, want %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen-scribble", "recent.json")); err != nil {
		t.Fatalf("recent.json not in consen-scribble dir: %v", err)
	}
}

func TestRecentMigratesFromLegacyDir(t *testing.T) {
	dir := isolateConfigDir(t)
	legacy := filepath.Join(dir, "gitext", "recent.json")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte(`["/old1","/old2"]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := recent.Load(), []string{"/old1", "/old2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy fallback = %v, want %v", got, want)
	}
	recent.Add("/new")
	if got, want := recent.Load(), []string{"/new", "/old1", "/old2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after addRecent = %v, want %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "consen-scribble", "recent.json")); err != nil {
		t.Fatalf("not saved in new dir: %v", err)
	}
}

func TestRemoveRecent(t *testing.T) {
	isolateConfigDir(t)
	recent.Add("/a")
	recent.Add("/b")
	recent.Add("/c")
	recent.Remove("/b")
	recent.Remove("/missing")
	if got, want := recent.Load(), []string{"/c", "/a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after removeRecent = %v, want %v", got, want)
	}
}
