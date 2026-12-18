package openfiletests

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	. "consen-scribble/internal/openfile"
)

func TestRunnable(t *testing.T) {
	const pathext = ".COM;.EXE;.BAT;.CMD;.VBS;.JS;.WSF;.MSC;.CPL;.PY"
	cases := []struct {
		name string
		mode fs.FileMode
		goos string
		want bool
	}{
		{"setup.EXE", 0o644, "windows", true},
		{"run.bat", 0o644, "windows", true},
		{"notes.js", 0o644, "windows", true},
		{"tool.py", 0o644, "windows", true}, // from PATHEXT
		{"docs/setup.hta", 0o644, "windows", true},
		{"link.lnk", 0o644, "windows", true},
		{"site.url", 0o644, "windows", true},
		{"script.ps1", 0o644, "windows", true},
		{"install.msi", 0o644, "windows", true},
		{"README.md", 0o644, "windows", false},
		{"photo.png", 0o755, "windows", false}, // no exec bit on Windows
		{"build.command", 0o644, "darwin", true},
		{"x.terminal", 0o644, "darwin", true},
		{"Tool.app", 0o644, "darwin", true},
		{"gradlew", 0o755, "darwin", true}, // executable: `open` runs it in Terminal
		{"main.go", 0o644, "darwin", false},
		{"app.desktop", 0o644, "linux", true},
		{"tool.AppImage", 0o644, "linux", true},
		{"run.sh", 0o755, "linux", true},
		{"run.sh", 0o644, "linux", false},
		{"setup.exe", 0o644, "linux", true}, // may be run by Wine
		{"image.svg", 0o644, "linux", false},
		{"notes.js", 0o644, "linux", false}, // opens in an editor there
		{"notes.js", 0o644, "darwin", false},
		{"script.ps1", 0o644, "darwin", false},
		{"app.desktop", 0o644, "freebsd", true},
	}
	for _, c := range cases {
		if got := Runnable(c.name, c.mode, c.goos, pathext); got != c.want {
			t.Errorf("Runnable(%q, %v, %s) = %v, want %v", c.name, c.mode, c.goos, got, c.want)
		}
	}
	// Without PATHEXT the built-in Windows list still applies.
	if !Runnable("a.cmd", 0o644, "windows", "") || Runnable("a.py", 0o644, "windows", "") {
		t.Error("default Windows list")
	}
}

func TestTempDirsPrivateAndRemoved(t *testing.T) {
	var d TempDirs
	a, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two calls gave the same folder")
	}
	if filepath.Dir(a) != filepath.Dir(b) {
		t.Errorf("folders not under one session folder: %s %s", a, b)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{filepath.Dir(a), a, b} {
			st, err := os.Lstat(p)
			if err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
				t.Errorf("%s: %v %v, want a 0700 folder", p, st.Mode(), err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(a, "f.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := filepath.Dir(a)
	d.RemoveAll()
	if _, err := os.Lstat(session); !os.IsNotExist(err) {
		t.Errorf("session folder still there: %v", err)
	}
	// Usable again after RemoveAll.
	c, err := d.New()
	if err != nil {
		t.Fatal(err)
	}
	defer d.RemoveAll()
	if _, err := os.Stat(c); err != nil {
		t.Fatal(err)
	}
}
