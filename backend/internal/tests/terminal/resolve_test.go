package terminaltests

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	. "consen-scribble/internal/terminal"
)

func TestResolveShell(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "sh-ok")
	plain := filepath.Join(dir, "sh-plain")
	for p, mode := range map[string]os.FileMode{exe: 0o755, plain: 0o644} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	l := OSLookup()

	t.Run("empty picks the default shell", func(t *testing.T) {
		wantShell, wantArgs := DefaultShell(runtime.GOOS, l)
		shell, args, err := ResolveShell("", []string{"ignored"}, runtime.GOOS, l)
		if err != nil || shell != wantShell || !reflect.DeepEqual(args, wantArgs) {
			t.Fatalf("got %q %v %v, want %q %v", shell, args, err, wantShell, wantArgs)
		}
	})
	t.Run("an executable file is used with its arguments", func(t *testing.T) {
		shell, args, err := ResolveShell(exe, []string{"-l", "-i"}, runtime.GOOS, l)
		if err != nil || shell != exe || !reflect.DeepEqual(args, []string{"-l", "-i"}) {
			t.Fatalf("got %q %v %v", shell, args, err)
		}
	})
	t.Run("an unset Stat falls back to the file system", func(t *testing.T) {
		shell, _, err := ResolveShell(exe, nil, runtime.GOOS, Lookup{})
		if err != nil || shell != exe {
			t.Fatalf("got %q %v", shell, err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		p := filepath.Join(dir, "nope")
		_, _, err := ResolveShell(p, nil, runtime.GOOS, l)
		if err == nil || err.Error() != "terminal shell "+p+" was not found" {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("a folder counts as missing", func(t *testing.T) {
		_, _, err := ResolveShell(dir, nil, runtime.GOOS, l)
		if err == nil || err.Error() != "terminal shell "+dir+" was not found" {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("not executable", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("no execute bit on Windows")
		}
		_, _, err := ResolveShell(plain, nil, runtime.GOOS, l)
		if err == nil || err.Error() != "terminal shell "+plain+" is not executable" {
			t.Fatalf("got %v", err)
		}
	})
}

type fakeInfo struct {
	fs.FileInfo
	mode fs.FileMode
}

func (f fakeInfo) Mode() fs.FileMode { return f.mode }

func TestResolveShellModesByOS(t *testing.T) {
	l := Lookup{Stat: func(p string) (fs.FileInfo, error) { return fakeInfo{mode: 0o644}, nil }}
	if _, _, err := ResolveShell(`C:\x\pwsh.exe`, nil, "windows", l); err != nil {
		t.Fatalf("windows ignores the execute bit: %v", err)
	}
	if _, _, err := ResolveShell("/x/sh", nil, "linux", l); err == nil {
		t.Fatal("linux must refuse a 0644 shell")
	}
}
