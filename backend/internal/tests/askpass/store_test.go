package askpasstests

import (
	. "consen-scribble/internal/askpass"

	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestSessionCache(t *testing.T) {
	var c SessionCache
	if _, err := c.Get("/k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	c.Set("/x/../k", "pw")
	if got, err := c.Get("/k"); err != nil || got != "pw" {
		t.Fatalf("got %q, %v", got, err)
	}
	c.Delete("/k")
	if _, err := c.Get("/k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestSessionCacheListClear(t *testing.T) {
	var c SessionCache
	if got := c.List(); got == nil || len(got) != 0 {
		t.Fatalf("empty List must be non-nil and empty, got %#v", got)
	}
	c.Set("/x/../y/k", "p")
	c.Set("/b", "p")
	c.Set("/a", "p")
	want := []string{"/a", "/b", "/y/k"}
	for i := range want {
		want[i] = NormalizeKeyPath(want[i])
	}
	if got := c.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	c.Delete("/a")
	if got := c.List(); !reflect.DeepEqual(got, want[1:]) {
		t.Fatalf("after delete got %v", got)
	}
	c.Clear()
	if got := c.List(); got == nil || len(got) != 0 {
		t.Fatalf("after clear got %#v", got)
	}
}

func TestNormalizeKeyPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("absolute path form differs on windows")
	}
	got := NormalizeKeyPath(filepath.FromSlash("/x/../y/k"))
	if want := filepath.FromSlash("/y/k"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
