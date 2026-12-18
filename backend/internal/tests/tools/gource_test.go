package toolstests

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"consen-scribble/internal/tools"
)

func TestGourceArgs(t *testing.T) {
	got := tools.GourceArgs("/r/my repo", " -s 0.5  --hide filenames ")
	want := []string{"--title", "my repo", "-s", "0.5", "--hide", "filenames", "/r/my repo"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := tools.GourceArgs("/r/x", ""); !reflect.DeepEqual(got, []string{"--title", "x", "/r/x"}) {
		t.Fatalf("no extra: %q", got)
	}
}

func TestFindGource(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script lookup test is Unix-only")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "gource")
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := tools.FindGource(); got != p {
		t.Fatalf("FindGource = %q, want %q", got, p)
	}
	// A non-executable file is not found.
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := tools.FindGource(); got == p {
		t.Fatalf("non-executable file returned: %q", got)
	}
	t.Setenv("PATH", "")
	if got := tools.FindGource(); got != "" {
		if st, err := os.Stat(got); err != nil || !st.Mode().IsRegular() {
			t.Fatalf("FindGource = %q, not an existing file", got)
		}
	}
}

// A relative PATH entry is resolved against the app's folder by the lookup
// but against the repository when run: never use one.
func TestFindGourceSkipsRelativePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("script lookup test is Unix-only")
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "gource"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", "bin")
	if got := tools.FindGource(); got != "" && !filepath.IsAbs(got) {
		t.Fatalf("FindGource = %q, a relative path", got)
	}
}
