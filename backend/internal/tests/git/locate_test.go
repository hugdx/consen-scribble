package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLocateWindowsCandidates(t *testing.T) {
	c := GitCandidates("windows", envMap(map[string]string{
		"ProgramFiles": `C:\Program Files`, "LocalAppData": `C:\U\AppData\Local`,
		"UserProfile": `C:\U`, "ProgramData": `C:\PD`,
	}), "", nil)
	want := []string{
		`C:\Program Files\Git\cmd\git.exe`,
		`C:\U\AppData\Local\Programs\Git\cmd\git.exe`,
		`C:\U\scoop\apps\git\current\cmd\git.exe`,
		`C:\PD\chocolatey\bin\git.exe`,
	}
	if strings.Join(c, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v", c)
	}
}

func TestLocateDarwinShimGated(t *testing.T) {
	has := func(c []string, s string) bool {
		for _, x := range c {
			if x == s {
				return true
			}
		}
		return false
	}
	c := GitCandidates("darwin", envMap(nil), "/h", func(string) bool { return false })
	if c[0] != "/opt/homebrew/bin/git" || has(c, "/usr/bin/git") {
		t.Fatalf("got %v", c)
	}
	c = GitCandidates("darwin", envMap(nil), "/h", func(string) bool { return true })
	if !has(c, "/usr/bin/git") {
		t.Fatalf("shim missing: %v", c)
	}
}

func TestLocateLinuxCandidates(t *testing.T) {
	c := GitCandidates("linux", envMap(nil), "/home/u", nil)
	if c[0] != "/usr/bin/git" || c[len(c)-1] != filepath.Join("/home/u", ".nix-profile", "bin", "git") {
		t.Fatalf("got %v", c)
	}
}

func TestPathEnrich(t *testing.T) {
	got := EnrichPath("/usr/bin:/bin", []string{"/opt/homebrew/bin", "/usr/bin", "/opt/homebrew/bin"}, ":", false)
	if got != "/usr/bin:/bin:/opt/homebrew/bin" {
		t.Fatalf("got %q", got)
	}
	if got := EnrichPath("", []string{"/a"}, ":", false); got != "/a" {
		t.Fatalf("got %q", got)
	}
	if got := EnrichPath(`C:\Git\cmd`, []string{`c:\git\cmd`, `D:\x`}, ";", true); got != `C:\Git\cmd;D:\x` {
		t.Fatalf("got %q", got)
	}
}

func TestPathEnrichedKeepsCurrent(t *testing.T) {
	cur := "/some/dir" + string(os.PathListSeparator) + "/other"
	if got := EnrichedPath(cur); !strings.HasPrefix(got, cur) {
		t.Fatalf("got %q", got)
	}
}

func TestGitFallbackIsExecutableOrEmpty(t *testing.T) {
	p := FindGitFallback()
	if p != "" && !IsExecutableFile(p) {
		t.Fatalf("not executable: %s (%s)", p, runtime.GOOS)
	}
}
