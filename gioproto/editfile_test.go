package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A repository can hold a symbolic link pointing anywhere; the editor must
// neither read nor write through it.
func TestEditableFileRefusesLinksOutOfTheRepo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Symlink(secret, filepath.Join(root, "link")))
	must(os.Symlink(outside, filepath.Join(root, "dir")))
	must(os.Symlink("ok.txt", filepath.Join(root, "inner")))

	if full, err := editableFile(root, "ok.txt"); err != nil || full != filepath.Join(root, "ok.txt") {
		t.Errorf("ok.txt: %q %v", full, err)
	}
	for _, p := range []string{"link", "dir/secret", "inner", "../x", "/etc/passwd"} {
		if full, err := editableFile(root, p); err == nil {
			t.Errorf("%s: accepted as %s", p, full)
		}
	}
}
