package gittests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

// lfsIsolate keeps `git lfs install` away from the real global and system config.
func lfsIsolate(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func TestParseLfsTrack(t *testing.T) {
	in := "Listing tracked patterns\n    *.psd (.gitattributes)\n    sp[[:space:]]ố/*.dat (.gitattributes)\n    *.png [lockable] (sub/.gitattributes)\nListing excluded patterns\n    *.tmp (.gitattributes)\n"
	got := ParseLfsTrack(in)
	want := []LfsPattern{
		{Pattern: "*.psd", Source: ".gitattributes"},
		{Pattern: "sp[[:space:]]ố/*.dat", Source: ".gitattributes"},
		{Pattern: "*.png", Source: "sub/.gitattributes", Lockable: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if e := ParseLfsTrack(""); e == nil || len(e) != 0 {
		t.Errorf("empty input = %#v", e)
	}
	nested := ParseLfsTrack("Listing tracked patterns\n    sub/*.zip (sub/.gitattributes)\nListing excluded patterns\n")
	if len(nested) != 1 || nested[0].Pattern != "sub/*.zip" || nested[0].Source != "sub/.gitattributes" {
		t.Errorf("nested = %+v", nested)
	}
	// A pattern containing parentheses and spaces parses from the right.
	odd := ParseLfsTrack("Listing tracked patterns\n    a (b) c.bin [lockable] (.gitattributes)\n")
	if len(odd) != 1 || odd[0].Pattern != "a (b) c.bin" || !odd[0].Lockable || odd[0].Source != ".gitattributes" {
		t.Errorf("odd = %+v", odd)
	}
}

func TestParseLfsLocks(t *testing.T) {
	locks, err := ParseLfsLocks([]byte(`[{"id":"1","path":"a ố.psd","owner":{"name":"ann"},"locked_at":"2026-01-01T00:00:00Z"}]`))
	want := LfsLock{ID: "1", Path: "a ố.psd", Owner: "ann", LockedAt: "2026-01-01T00:00:00Z"}
	if err != nil || len(locks) != 1 || locks[0] != want {
		t.Fatalf("locks = %+v, %v", locks, err)
	}
	empty, err := ParseLfsLocks([]byte(`[]`))
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty = %#v, %v", empty, err)
	}
	if _, err := ParseLfsLocks([]byte("x")); err == nil {
		t.Error("garbage should fail")
	}
}

func TestLfsTrackUntrack(t *testing.T) {
	lfsIsolate(t)
	ctx := context.Background()
	r := newTestRepo(t)

	info, err := r.LfsInfo(ctx)
	if err != nil || !info.Available || !strings.HasPrefix(info.Version, "git-lfs/") || info.Installed || info.Patterns == nil {
		t.Fatalf("info = %+v, %v", info, err)
	}
	if err := r.LfsInstall(ctx); err != nil {
		t.Fatal(err)
	}
	if info, _ = r.LfsInfo(ctx); !info.Installed {
		t.Fatalf("not installed: %+v", info)
	}

	if err := r.LfsTrack(ctx, []string{"*.psd", "-x.bin", "sp ố/*.dat"}, false); err != nil {
		t.Fatal(err)
	}
	attrs, _ := os.ReadFile(filepath.Join(r.Dir, ".gitattributes"))
	if !strings.Contains(string(attrs), "-x.bin filter=lfs") {
		t.Errorf(".gitattributes = %q", attrs)
	}
	info, _ = r.LfsInfo(ctx)
	if len(info.Patterns) != 3 {
		t.Fatalf("patterns = %+v", info.Patterns)
	}
	found := false
	for _, p := range info.Patterns {
		found = found || p.Pattern == "sp[[:space:]]ố/*.dat"
	}
	if !found {
		t.Errorf("patterns = %+v", info.Patterns)
	}

	if err := r.LfsTrack(ctx, []string{"*.png"}, true); err != nil {
		t.Fatal(err)
	}
	info, _ = r.LfsInfo(ctx)
	lockable := false
	for _, p := range info.Patterns {
		if p.Pattern == "*.png" {
			lockable = p.Lockable
		}
	}
	if !lockable {
		t.Errorf("*.png not lockable: %+v", info.Patterns)
	}

	if err := r.LfsUntrack(ctx, []string{"sp[[:space:]]ố/*.dat", "-x.bin"}); err != nil {
		t.Fatal(err)
	}
	info, _ = r.LfsInfo(ctx)
	if len(info.Patterns) != 2 {
		t.Errorf("after untrack = %+v", info.Patterns)
	}

	if err := r.LfsTrack(ctx, nil, false); err == nil || err.Error() != "enter a pattern" {
		t.Errorf("track nil = %v", err)
	}
	if err := r.LfsUntrack(ctx, []string{}); err == nil || err.Error() != "enter a pattern" {
		t.Errorf("untrack empty = %v", err)
	}
}

func TestLfsFetchPullLocalRemote(t *testing.T) {
	lfsIsolate(t)
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "c1")
	bare := newBare(t)
	mustGit(t, r, "remote", "add", "origin", bare)
	mustGit(t, r, "push", "-q", "origin", "main")
	if err := r.LfsInstall(ctx); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"fetch":     func() error { return r.LfsFetch(ctx, false, func(string) {}) },
		"fetch all": func() error { return r.LfsFetch(ctx, true, nil) },
		"pull":      func() error { return r.LfsPull(ctx, nil) },
	} {
		if err := run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLfsInfoWithoutLfs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in is Unix-only")
	}
	r := newTestRepo(t)
	fake := filepath.Join(t.TempDir(), "fakegit")
	script := "#!/bin/sh\necho \"git: 'lfs' is not a git command.\" >&2\nexit 1\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	nr := &Runner{Dir: r.Dir, GitPath: fake}
	info, err := nr.LfsInfo(context.Background())
	if err != nil || info.Available || info.Patterns == nil {
		t.Fatalf("info = %+v, %v", info, err)
	}
}
