package gittests

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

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
	paren := ParseLfsTrack("Listing tracked patterns\n    My Folder (old)/*.zip (My Folder (old)/.gitattributes)\n    My Folder (old)/*.psd [lockable] (My Folder (old)/.gitattributes)\n")
	if len(paren) != 2 || paren[0].Pattern != "My Folder (old)/*.zip" || paren[0].Source != "My Folder (old)/.gitattributes" || paren[0].Lockable ||
		paren[1].Pattern != "My Folder (old)/*.psd" || paren[1].Source != "My Folder (old)/.gitattributes" || !paren[1].Lockable {
		t.Errorf("paren = %+v", paren)
	}
	unbal := ParseLfsTrack("Listing tracked patterns\n    x(/*.bin (x(/.gitattributes)\n    y)/*.bin (y)/.gitattributes)\n    a(b*.bin (.gitattributes)\n    *.psd\n    z.bin [lockable] (.git/info/attributes)\n")
	wantU := []LfsPattern{
		{Pattern: "x(/*.bin", Source: "x(/.gitattributes"},
		{Pattern: "y)/*.bin", Source: "y)/.gitattributes"},
		{Pattern: "a(b*.bin", Source: ".gitattributes"},
		{Pattern: "z.bin", Source: ".git/info/attributes", Lockable: true},
	}
	if !reflect.DeepEqual(unbal, wantU) {
		t.Errorf("unbalanced = %+v", unbal)
	}
	// Item 14: ".git/" inside a pattern or a directory name is not the info/attributes source.
	gitDir := ParseLfsTrack("Listing tracked patterns\n    a (.git/*.bin (a (.git/.gitattributes)\n    z.bin (.git/info/attributes)\n")
	if len(gitDir) != 2 || gitDir[0].Pattern != "a (.git/*.bin" || gitDir[0].Source != "a (.git/.gitattributes" ||
		gitDir[1].Pattern != "z.bin" || gitDir[1].Source != ".git/info/attributes" {
		t.Errorf("gitDir = %+v", gitDir)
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
	for _, in := range []string{"", " \n"} {
		if l, err := ParseLfsLocks([]byte(in)); err != nil || l == nil || len(l) != 0 {
			t.Errorf("blank %q = %#v, %v", in, l, err)
		}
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
	if info, err = r.LfsInfo(ctx); err != nil || !info.Installed {
		t.Fatalf("not installed: %+v", info)
	}

	if err := r.LfsTrack(ctx, []string{"*.psd", "-x.bin", "sp ố/*.dat"}, false); err != nil {
		t.Fatal(err)
	}
	attrs, _ := os.ReadFile(filepath.Join(r.Dir, ".gitattributes"))
	if !strings.Contains(string(attrs), "-x.bin filter=lfs") {
		t.Errorf(".gitattributes = %q", attrs)
	}
	info, err = r.LfsInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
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
	info, err = r.LfsInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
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
	info, err = r.LfsInfo(ctx)
	if err != nil {
		t.Fatal(err)
	}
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

func TestLfsFetchPullSmokeLocalRemote(t *testing.T) {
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
	var lines []string
	for name, run := range map[string]func() error{
		"fetch":     func() error { return r.LfsFetch(ctx, false, func(l string) { lines = append(lines, l) }) },
		"fetch all": func() error { return r.LfsFetch(ctx, true, nil) },
		"pull":      func() error { return r.LfsPull(ctx, nil) },
	} {
		if err := run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, l := range lines {
		if low := strings.ToLower(l); strings.Contains(low, "error") || strings.Contains(low, "fatal") {
			t.Errorf("error line in output: %q", l)
		}
	}
}

func TestLfsCancelledMidRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in is Unix-only")
	}
	fake := filepath.Join(t.TempDir(), "fakegit")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runner{GitPath: fake}
	for name, run := range map[string]func(ctx context.Context) error{
		"fetch": func(ctx context.Context) error { return r.LfsFetch(ctx, false, nil) },
		"lock":  func(ctx context.Context) error { return r.LfsLock(ctx, "a.psd") },
	} {
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(200*time.Millisecond, cancel)
		start := time.Now()
		err := run(ctx)
		cancel()
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("%s: %v, want ErrCancelled", name, err)
		}
		if time.Since(start) > 4*time.Second {
			t.Errorf("%s: not stopped by cancel", name)
		}
	}
}

func TestLfsCancelled(t *testing.T) {
	lfsIsolate(t)
	r := newTestRepo(t)
	if err := r.LfsInstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	checks := map[string]error{
		"fetch":  r.LfsFetch(ctx, false, nil),
		"pull":   r.LfsPull(ctx, nil),
		"lock":   r.LfsLock(ctx, "a.psd"),
		"unlock": r.LfsUnlock(ctx, "a.psd", false),
	}
	_, checks["locks"] = r.LfsLocks(ctx)
	for name, err := range checks {
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("%s: %v, want ErrCancelled", name, err)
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
	if nr.LfsAvailable(context.Background()) {
		t.Error("LfsAvailable = true without git-lfs")
	}
}

// Item 27: the menu probe is just the cached version check.
func TestLfsAvailable(t *testing.T) {
	lfsIsolate(t)
	r := newTestRepo(t)
	if !r.LfsAvailable(context.Background()) {
		t.Skip("git-lfs is not installed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !r.LfsAvailable(ctx) { // the version is cached: no process needed
		t.Error("cached LfsAvailable should not depend on ctx")
	}
}
