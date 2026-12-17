package gittests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

// slowUploads makes every upload-pack in this test sleep 30 s before packing,
// so a clone stays in its network phase until it is cancelled. It must be
// called after all fixtures are built.
func slowUploads(t *testing.T) (marker string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell hook")
	}
	tmp := t.TempDir()
	hook := filepath.Join(tmp, "slow.sh")
	marker = filepath.Join(tmp, "started")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ntouch '"+filepath.ToSlash(marker)+"'\nsleep 30\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[uploadpack]\n\tpackObjectsHook = " + filepath.ToSlash(hook) + "\n[protocol \"file\"]\n\tallow = always\n"
	if err := os.WriteFile(filepath.Join(tmp, ".gitconfig"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return marker
}

// cancelOnStart returns a context cancelled 300 ms after the upload hook
// created marker (so the cancel lands inside the clone), or after 20 s.
func cancelOnStart(t *testing.T, marker string) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		for i := 0; i < 400; i++ {
			if _, err := os.Stat(marker); err == nil {
				time.Sleep(300 * time.Millisecond)
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		cancel()
	}()
	return ctx
}

// noHook undoes slowUploads (the TestMain environment still allows file).
func noHook(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(tmp, "none"))
}

func collector() (func(string), *[]string) {
	var lines []string
	return func(l string) { lines = append(lines, l) }, &lines
}

func configMissing(t *testing.T, r *Runner) {
	t.Helper()
	if out, err := r.RunString(context.Background(), "config", "--get-regexp", `^submodule\.`); err == nil {
		t.Errorf("submodule config left behind: %q", out)
	}
}

func TestAddSubmoduleThenUpdateInFreshClone(t *testing.T) {
	ctx := context.Background()
	top := oneCommit(t)
	_, lib, _ := superWithSub(t)
	libHead := mustGit(t, lib, "rev-parse", "HEAD")
	collect, lines := collector()
	if err := top.AddSubmodule(ctx, AddSubmoduleOptions{URL: lib.Dir, Path: "libs/lib ố", Branch: "main"}, collect); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, top, "config", "-f", ".gitmodules", "submodule.libs/lib ố.branch"); got != "main" {
		t.Errorf("branch = %q", got)
	}
	st := mustStatus(t, top)
	states := map[string]FileState{}
	for _, c := range st.Staged {
		states[c.Path] = c.State
	}
	if _, ok := states[".gitmodules"]; !ok {
		t.Errorf("staged = %+v", st.Staged)
	}
	if states["libs/lib ố"] != StateAdded {
		t.Errorf("staged = %+v", st.Staged)
	}
	mustGit(t, top, "commit", "-q", "-m", "add lib")

	c := cloneOf(t, top.Dir)
	l := mustSubs(t, c)
	if len(l) != 1 || l[0].Status != SubUninitialized {
		t.Fatalf("fresh clone list = %+v", l)
	}
	collect2, lines2 := collector()
	if err := c.UpdateSubmodules(ctx, UpdateSubmodulesOptions{Init: true, Recursive: true}, collect2); err != nil {
		t.Fatal(err)
	}
	l = mustSubs(t, c)
	if len(l) != 2 || l[0].Status != SubClean || l[1].Status != SubClean {
		t.Fatalf("after update = %+v", l)
	}
	if l[0].Hash != libHead {
		t.Errorf("hash = %s, want %s", l[0].Hash, libHead)
	}
	if len(*lines) == 0 && len(*lines2) == 0 {
		t.Error("no progress line received")
	}
	if len(*lines2) == 0 {
		t.Error("update: no progress line received")
	}
}

func TestAddSubmoduleErrors(t *testing.T) {
	ctx := context.Background()
	top := oneCommit(t)
	_, lib, _ := superWithSub(t)
	wantErr := func(o AddSubmoduleOptions, sub string) {
		t.Helper()
		err := top.AddSubmodule(ctx, o, nil)
		if err == nil || !strings.Contains(err.Error(), sub) {
			t.Errorf("%+v: err = %v, want %q", o, err, sub)
		}
	}
	wantErr(AddSubmoduleOptions{Path: "x"}, "repository URL")
	wantErr(AddSubmoduleOptions{URL: lib.Dir}, "enter a path")
	wantErr(AddSubmoduleOptions{URL: lib.Dir, Path: "-x"}, "invalid path")
	wantErr(AddSubmoduleOptions{URL: lib.Dir, Path: t.TempDir() + "/out"}, "outside the repository")
	wantErr(AddSubmoduleOptions{URL: lib.Dir, Path: "ok", Branch: "-b"}, "-b")

	if err := top.AddSubmodule(ctx, AddSubmoduleOptions{URL: lib.Dir, Path: top.Dir + "/abs ố"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, top, "config", "-f", ".gitmodules", "submodule.abs ố.path"); got != "abs ố" {
		t.Errorf("path = %q", got)
	}

	// a failing clone leaves nothing behind
	top2 := oneCommit(t)
	missing := filepath.Join(t.TempDir(), "missing")
	if err := top2.AddSubmodule(ctx, AddSubmoduleOptions{URL: missing, Path: "m"}, nil); err == nil {
		t.Fatal("clone of a missing repository succeeded")
	}
	if present(filepath.Join(top2.Dir, "m")) || present(gitPathIn(t, top2, "modules/m")) || present(filepath.Join(top2.Dir, ".gitmodules")) {
		t.Error("leftovers after a failed add")
	}
	if out := mustGit(t, top2, "status", "--porcelain"); out != "" {
		t.Errorf("status = %q", out)
	}
	configMissing(t, top2)

	// not during a merge
	top3 := oneCommit(t)
	mustGit(t, top3, "checkout", "-q", "-b", "side")
	commitFile(t, top3, "b.txt", "b\n", "side")
	mustGit(t, top3, "checkout", "-q", "main")
	commitFile(t, top3, "c.txt", "c\n", "main2")
	mustGit(t, top3, "merge", "--no-ff", "--no-commit", "side")
	err := top3.AddSubmodule(ctx, AddSubmoduleOptions{URL: lib.Dir, Path: "n"}, nil)
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Errorf("during merge: err = %v", err)
	}
}

func TestAddSubmoduleCancelCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell hook")
	}
	top := oneCommit(t)
	lib := oneCommit(t)
	ctx := cancelOnStart(t, slowUploads(t))
	start := time.Now()
	err := top.AddSubmodule(ctx, AddSubmoduleOptions{URL: fileURL(lib.Dir), Path: "s"}, nil)
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
	if time.Since(start) > 15*time.Second {
		t.Errorf("cancel took %v", time.Since(start))
	}
	if present(filepath.Join(top.Dir, "s")) || present(gitPathIn(t, top, "modules/s")) ||
		present(gitPathIn(t, top, "index.lock")) || present(filepath.Join(top.Dir, ".gitmodules")) {
		t.Error("leftovers after a cancelled add")
	}
	if out := mustGit(t, top, "status", "--porcelain"); out != "" {
		t.Errorf("status = %q", out)
	}
	configMissing(t, top)
}

func TestUpdateSubmodulesCancelCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell hook")
	}
	top := oneCommit(t)
	lib := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", fileURL(lib.Dir), "s")
	mustGit(t, top, "commit", "-q", "-m", "sub")
	c := cloneOf(t, top.Dir)
	ctx := cancelOnStart(t, slowUploads(t))
	start := time.Now()
	err := c.UpdateSubmodules(ctx, UpdateSubmodulesOptions{Init: true}, nil)
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
	if time.Since(start) > 15*time.Second {
		t.Errorf("cancel took %v", time.Since(start))
	}
	if present(gitPathIn(t, c, "modules/s")) || present(filepath.Join(c.Dir, "s", ".git")) || present(gitPathIn(t, c, "index.lock")) {
		t.Error("leftovers after a cancelled update")
	}
	entries, rerr := os.ReadDir(filepath.Join(c.Dir, "s"))
	if rerr != nil || len(entries) != 0 {
		t.Errorf("folder s: %v, %v", entries, rerr)
	}
	if l := mustSubs(t, c); len(l) != 1 || l[0].Status != SubUninitialized {
		t.Errorf("list = %+v", l)
	}

	noHook(t)
	if err := c.UpdateSubmodules(context.Background(), UpdateSubmodulesOptions{Init: true}, nil); err != nil {
		t.Fatal(err)
	}
	if l := mustSubs(t, c); len(l) != 1 || l[0].Status != SubClean {
		t.Errorf("after retry = %+v", l)
	}
}

func TestUpdateSubmodulesRemoteAndForce(t *testing.T) {
	ctx := context.Background()
	top, lib, _ := superWithSub(t)
	recorded := mustGit(t, lib, "rev-parse", "HEAD")
	l2 := commitFile(t, lib, "a.txt", "remote\n", "l2")
	sub := &Runner{Dir: top.Dir + "/sub ố"}

	if err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{Remote: true, Paths: []string{"sub ố"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, sub, "rev-parse", "HEAD"); got != l2 {
		t.Errorf("--remote: HEAD = %s, want %s", got, l2)
	}
	if l := mustSubs(t, top); l[0].Status != SubOutOfDate {
		t.Errorf("status = %s", l[0].Status)
	}
	if err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, sub, "rev-parse", "HEAD"); got != recorded {
		t.Errorf("HEAD = %s, want recorded %s", got, recorded)
	}
	if l := mustSubs(t, top); l[0].Status != SubClean {
		t.Errorf("status = %s", l[0].Status)
	}

	mustGit(t, sub, "checkout", "-q", l2)
	writeFile(t, sub, "a.txt", "local\n")
	if err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{}, nil); err == nil {
		t.Error("update over local changes succeeded")
	}
	if b, _ := os.ReadFile(filepath.Join(sub.Dir, "a.txt")); string(b) != "local\n" {
		t.Errorf("a.txt = %q", b)
	}
	if err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{Force: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, sub, "rev-parse", "HEAD"); got != recorded {
		t.Errorf("forced HEAD = %s, want %s", got, recorded)
	}
	if b, _ := os.ReadFile(filepath.Join(sub.Dir, "a.txt")); string(b) != "a\n" {
		t.Errorf("a.txt = %q", b)
	}
}

func TestUpdateSubmodulesPathsValidation(t *testing.T) {
	top := oneCommit(t)
	for paths, want := range map[string]string{"-x": "invalid path", "": "empty path"} {
		err := top.UpdateSubmodules(context.Background(), UpdateSubmodulesOptions{Paths: []string{paths}}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", paths, err, want)
		}
	}
}

func TestUpdateSubmodulesCancelAfterInitCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell hook")
	}
	top := oneCommit(t)
	lib := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", fileURL(lib.Dir), "s")
	mustGit(t, top, "commit", "-q", "-m", "sub")
	c := cloneOf(t, top.Dir)
	if err := c.InitSubmodules(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	ctx := cancelOnStart(t, slowUploads(t))
	err := c.UpdateSubmodules(ctx, UpdateSubmodulesOptions{}, nil) // no Init: git clones anyway
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
	if present(gitPathIn(t, c, "modules/s")) || present(filepath.Join(c.Dir, "s", ".git")) || present(gitPathIn(t, c, "index.lock")) {
		t.Error("leftovers after a cancelled update")
	}
	entries, rerr := os.ReadDir(filepath.Join(c.Dir, "s"))
	if rerr != nil || len(entries) != 0 {
		t.Errorf("folder s: %v, %v", entries, rerr)
	}
	if l := mustSubs(t, c); len(l) != 1 || l[0].Status != SubUninitialized {
		t.Errorf("list = %+v", l)
	}
	noHook(t)
	if err := c.UpdateSubmodules(context.Background(), UpdateSubmodulesOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if l := mustSubs(t, c); len(l) != 1 || l[0].Status != SubClean {
		t.Errorf("after retry = %+v", l)
	}
}

func TestSubmoduleJobsAlreadyCancelled(t *testing.T) {
	top := oneCommit(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := top.AddSubmodule(ctx, AddSubmoduleOptions{URL: "x", Path: "p"}, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("AddSubmodule: %v", err)
	}
	if err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{}, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("UpdateSubmodules: %v", err)
	}
}

// A failed `update --init` of a submodule whose repository copy survived a
// deinit leaves only the .git file in the folder: it must be emptied again so
// the submodule is uninitialized, not "+" with every file deleted.
func TestUpdateSubmodulesFailureEmptiesFolderWithExistingModules(t *testing.T) {
	ctx := context.Background()
	top, lib, _ := superWithSub(t)
	mustGit(t, top, "submodule", "deinit", "-q", "-f", "--", "sub ố") // the modules dir stays
	commitFile(t, lib, "new.txt", "n\n", "newer")
	newSha := mustGit(t, lib, "rev-parse", "HEAD")
	mustGit(t, top, "update-index", "--cacheinfo", "160000,"+newSha+",sub ố")
	mustGit(t, top, "commit", "-q", "-m", "record a commit the modules copy lacks")
	gone := lib.Dir + "-gone"
	if err := os.Rename(lib.Dir, gone); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(gone) })

	err := top.UpdateSubmodules(ctx, UpdateSubmodulesOptions{Init: true, Paths: []string{"sub ố"}}, nil)
	if err == nil {
		t.Fatal("update must fail: the recorded commit is unreachable")
	}
	list, lerr := top.ListSubmodules(ctx)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if len(list) != 1 || list[0].Status != SubUninitialized {
		t.Errorf("list = %+v, want one uninitialized submodule", list)
	}
	entries, _ := os.ReadDir(filepath.Join(top.Dir, "sub ố"))
	if len(entries) != 0 {
		t.Errorf("folder holds %d entries, want it empty", len(entries))
	}
}
