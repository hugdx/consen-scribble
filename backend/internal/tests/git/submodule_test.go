package gittests

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func mustSubs(t *testing.T, r *Runner) []Submodule {
	t.Helper()
	l, err := r.ListSubmodules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if l == nil {
		t.Fatal("ListSubmodules returned nil")
	}
	return l
}

func wantSub(t *testing.T, got Submodule, want Submodule) {
	t.Helper()
	got.FullPath = ""
	if got != want {
		t.Errorf("submodule = %+v, want %+v", got, want)
	}
}

// gitPathIn returns the absolute `rev-parse --git-path name` of r.
func gitPathIn(t *testing.T, r *Runner, name string) string {
	t.Helper()
	p := mustGit(t, r, "rev-parse", "--git-path", name)
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.Dir, p)
	}
	return p
}

func present(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestListSubmodulesStatuses(t *testing.T) {
	top, lib, inner := superWithSub(t)
	libHead := mustGit(t, lib, "rev-parse", "HEAD")
	innerHead := mustGit(t, inner, "rev-parse", "HEAD")

	l := mustSubs(t, top)
	if len(l) != 2 {
		t.Fatalf("list = %+v", l)
	}
	wantSub(t, l[0], Submodule{Name: "sub ố", Path: "sub ố", URL: lib.Dir, Hash: libHead, Status: SubClean})
	samePath(t, l[0].FullPath, top.Dir+"/sub ố")
	wantSub(t, l[1], Submodule{Name: "nest ố", Path: "sub ố/nest ố", Parent: "sub ố", URL: inner.Dir, Hash: innerHead, Status: SubClean})
	samePath(t, l[1].FullPath, top.Dir+"/sub ố/nest ố")

	writeFile(t, top, "sub ố/nest ố/u.txt", "u\n")
	l = mustSubs(t, top)
	if l[1].Status != SubModified || !l[1].Dirty {
		t.Errorf("nested = %+v", l[1])
	}
	if l[0].Status != SubModified {
		t.Errorf("parent of a dirty nested submodule = %+v", l[0])
	}
	if err := os.Remove(filepath.Join(top.Dir, "sub ố", "nest ố", "u.txt")); err != nil {
		t.Fatal(err)
	}

	sub := &Runner{Dir: top.Dir + "/sub ố"}
	commitFile(t, sub, "b.txt", "b\n", "b")
	l = mustSubs(t, top)
	if l[0].Status != SubOutOfDate || l[0].Dirty {
		t.Errorf("out of date = %+v", l[0])
	}
	if l[1].Status != SubClean {
		t.Errorf("nested = %+v", l[1])
	}
}

func TestListSubmodulesUninitialized(t *testing.T) {
	top, lib, _ := superWithSub(t)
	c := cloneOf(t, top.Dir)
	l := mustSubs(t, c)
	if len(l) != 1 {
		t.Fatalf("list = %+v", l)
	}
	wantSub(t, l[0], Submodule{Name: "sub ố", Path: "sub ố", URL: lib.Dir,
		Hash: mustGit(t, lib, "rev-parse", "HEAD"), Status: SubUninitialized})
}

func TestListSubmodulesConflict(t *testing.T) {
	top, _, _ := superWithSub(t)
	sub := &Runner{Dir: top.Dir + "/sub ố"}
	base := mustGit(t, sub, "rev-parse", "HEAD")
	mustGit(t, sub, "checkout", "-q", "-b", "x")
	x := commitFile(t, sub, "x.txt", "x\n", "x")
	mustGit(t, sub, "checkout", "-q", "-b", "y", base)
	y := commitFile(t, sub, "y.txt", "y\n", "y")

	mustGit(t, top, "checkout", "-q", "-b", "bx")
	mustGit(t, sub, "checkout", "-q", x)
	mustGit(t, top, "add", "--", "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "bx")
	mustGit(t, top, "checkout", "-q", "main")
	mustGit(t, sub, "checkout", "-q", y)
	mustGit(t, top, "add", "--", "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "by")
	if _, err := top.RunString(context.Background(), "merge", "bx"); err == nil {
		t.Fatal("merge should conflict")
	}
	l := mustSubs(t, top)
	if len(l) == 0 || l[0].Path != "sub ố" || l[0].Status != SubConflict {
		t.Errorf("list = %+v", l)
	}
}

func TestListSubmodulesNone(t *testing.T) {
	l := mustSubs(t, oneCommit(t))
	if len(l) != 0 {
		t.Errorf("list = %+v", l)
	}
}

func TestListSubmodulesBranchAndOddPath(t *testing.T) {
	lib := oneCommit(t)
	top := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", "-b", "main", "--name", "libname", "--", lib.Dir, "dir (x)/ố (y)")
	mustGit(t, top, "commit", "-q", "-m", "add")
	l := mustSubs(t, top)
	if len(l) != 1 {
		t.Fatalf("list = %+v", l)
	}
	wantSub(t, l[0], Submodule{Name: "libname", Path: "dir (x)/ố (y)", URL: lib.Dir, Branch: "main",
		Hash: mustGit(t, lib, "rev-parse", "HEAD"), Status: SubClean})

	c := cloneOf(t, top.Dir)
	l = mustSubs(t, c)
	if len(l) != 1 || l[0].Name != "libname" || l[0].Path != "dir (x)/ố (y)" || l[0].Status != SubUninitialized {
		t.Errorf("clone list = %+v", l)
	}
}

func TestInitSyncSubmodules(t *testing.T) {
	ctx := context.Background()
	top, lib, _ := superWithSub(t)
	c := cloneOf(t, top.Dir)
	if err := c.InitSubmodules(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, c, "config", "submodule.sub ố.url"); got != lib.Dir {
		t.Errorf("url after init = %q", got)
	}
	if l := mustSubs(t, c); l[0].Status != SubUninitialized {
		t.Errorf("init does not clone: %+v", l[0])
	}

	other := t.TempDir()
	mustGit(t, top, "config", "-f", ".gitmodules", "submodule.sub ố.url", other)
	if err := top.SyncSubmodules(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, top, "config", "submodule.sub ố.url"); got != other {
		t.Errorf("url after sync = %q", got)
	}
	if got := mustGit(t, &Runner{Dir: top.Dir + "/sub ố"}, "remote", "get-url", "origin"); got != other {
		t.Errorf("remote after sync = %q", got)
	}
	if err := top.InitSubmodules(ctx, []string{"-x"}); err == nil || !strings.Contains(err.Error(), "invalid path") {
		t.Errorf("init -x: %v", err)
	}
	if err := top.SyncSubmodules(ctx, []string{"-x"}); err == nil || !strings.Contains(err.Error(), "invalid path") {
		t.Errorf("sync -x: %v", err)
	}
}

func TestRemoveSubmoduleCleansModules(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	modules := gitPathIn(t, top, "modules/sub ố")
	if !present(modules) {
		t.Fatalf("fixture: %s missing", modules)
	}
	if err := top.RemoveSubmodule(ctx, "sub ố", false); err != nil {
		t.Fatal(err)
	}
	if present(modules) {
		t.Errorf("%s still exists", modules)
	}
	if present(filepath.Join(top.Dir, "sub ố")) {
		t.Error("folder still exists")
	}
	if _, err := top.RunString(ctx, "config", "-f", ".gitmodules", "--get-regexp", `^submodule\.`); err == nil {
		t.Error(".gitmodules still has a submodule section")
	}
	st := mustStatus(t, top)
	if c := findChange(st.Staged, "sub ố"); c == nil || c.State != StateDeleted {
		t.Errorf("staged = %+v", st.Staged)
	}
	if c := findChange(st.Staged, ".gitmodules"); c == nil || c.State != StateModified {
		t.Errorf("staged = %+v", st.Staged)
	}
	if l := mustSubs(t, top); len(l) != 0 {
		t.Errorf("list = %+v", l)
	}

	// local modifications: refused without force, removed with it
	top, _, _ = superWithSub(t)
	writeFile(t, top, "sub ố/a.txt", "changed\n")
	err := top.RemoveSubmodule(ctx, "sub ố", false)
	if err == nil || !strings.Contains(err.Error(), "local modifications") {
		t.Fatalf("dirty remove: %v", err)
	}
	if !present(filepath.Join(top.Dir, "sub ố")) {
		t.Error("folder removed despite refusal")
	}
	if err := top.RemoveSubmodule(ctx, "sub ố", true); err != nil {
		t.Fatal(err)
	}
	if present(filepath.Join(top.Dir, "sub ố")) {
		t.Error("forced: folder still exists")
	}

	// an operation in progress folds the staged removal into its commit
	top, _, _ = superWithSub(t)
	mustGit(t, top, "checkout", "-q", "-b", "side")
	commitFile(t, top, "s.txt", "s\n", "side")
	mustGit(t, top, "checkout", "-q", "main")
	mustGit(t, top, "merge", "--no-ff", "--no-commit", "side")
	err = top.RemoveSubmodule(ctx, "sub ố", false)
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("remove during merge: %v", err)
	}
	if !present(filepath.Join(top.Dir, "sub ố")) {
		t.Error("folder removed during merge")
	}
}

func TestRemoveSubmoduleNestedRefused(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	if err := top.RemoveSubmodule(ctx, "sub ố/nest ố", false); err == nil || !strings.Contains(err.Error(), "open sub ố") {
		t.Errorf("nested: %v", err)
	}
	if err := top.RemoveSubmodule(ctx, "a.txt", false); err == nil || !strings.Contains(err.Error(), "not a submodule") {
		t.Errorf("file: %v", err)
	}
	if err := top.RemoveSubmodule(ctx, "-x", false); err == nil {
		t.Error("leading dash accepted")
	}
}

func TestRemoveSubmoduleGlobName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("'*' is not valid in a Windows file name")
	}
	ctx := context.Background()
	lib := oneCommit(t)
	top := oneCommit(t)
	for _, p := range []string{"x*", "xy"} {
		mustGit(t, top, "--literal-pathspecs", "submodule", "add", "-q", "--", lib.Dir, p)
	}
	mustGit(t, top, "commit", "-q", "-m", "subs")
	if err := top.RemoveSubmodule(ctx, "x*", false); err != nil {
		t.Fatal(err)
	}
	l := mustSubs(t, top)
	if len(l) != 1 || l[0].Path != "xy" || l[0].Status != SubClean {
		t.Errorf("list = %+v", l)
	}
	if !present(filepath.Join(top.Dir, "xy", "a.txt")) {
		t.Error("xy was removed too")
	}
}

func TestRemoveSubmoduleLinkedWorktree(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	wt := mustAddWorktree(t, top, AddWorktreeOptions{Path: filepath.Join(t.TempDir(), "wt"), Detach: true})
	wtr := &Runner{Dir: wt}
	mustGit(t, wtr, "submodule", "update", "-q", "--init")
	wtModules := gitPathIn(t, wtr, "modules/sub ố")
	if !present(wtModules) {
		t.Fatalf("fixture: %s missing", wtModules)
	}
	if err := wtr.RemoveSubmodule(ctx, "sub ố", false); err != nil {
		t.Fatal(err)
	}
	if present(wtModules) {
		t.Errorf("%s still exists", wtModules)
	}
	if !present(gitPathIn(t, top, "modules/sub ố")) {
		t.Error("main worktree's repository copy was removed")
	}
	if l := mustSubs(t, top); len(l) == 0 || l[0].Status != SubClean {
		t.Errorf("main list = %+v", l)
	}
}

func TestRemoveSubmoduleKeepsOtherWorktree(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	wt := mustAddWorktree(t, top, AddWorktreeOptions{Path: filepath.Join(t.TempDir(), "wt"), Detach: true})
	wtr := &Runner{Dir: wt}
	mustGit(t, wtr, "submodule", "update", "-q", "--init")
	if err := top.RemoveSubmodule(ctx, "sub ố", false); err != nil {
		t.Fatal(err)
	}
	if present(gitPathIn(t, top, "modules/sub ố")) {
		t.Error("main repository copy still exists")
	}
	l := mustSubs(t, wtr)
	if len(l) == 0 || l[0].Path != "sub ố" || l[0].Status != SubClean {
		t.Errorf("linked list = %+v", l)
	}
	if !present(filepath.Join(wt, "sub ố", "a.txt")) {
		t.Error("linked worktree's submodule folder is gone")
	}
}

func TestModulesDirConfinement(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	victim := filepath.Join(gitPathIn(t, top, "modules"), "..", "victim")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", ".", "..", "../victim", "a/../../victim", "a//b", "/abs", "a/", "a/./b"} {
		if d, err := top.ModulesDir(ctx, name); err == nil {
			t.Errorf("ModulesDir(%q) = %q, want an error", name, d)
		}
	}
	if d, err := top.ModulesDir(ctx, "sub ố"); err != nil {
		t.Errorf("ModulesDir(sub ố): %v", err)
	} else {
		samePath(t, d, gitPathIn(t, top, "modules/sub ố"))
	}

	// git itself rejects a crafted name in .gitmodules; nothing is deleted
	mustGit(t, top, "config", "-f", ".gitmodules", "--rename-section", "submodule.sub ố", "submodule.../../victim")
	if err := top.RemoveSubmodule(ctx, "sub ố", true); err == nil {
		t.Error("crafted name accepted")
	}
	if !present(victim) || !present(filepath.Join(top.Dir, "sub ố")) {
		t.Error("something was deleted")
	}
}

func TestModulesDirPrefixSibling(t *testing.T) {
	ctx := context.Background()
	lib := oneCommit(t)
	top := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", "--name", "a/b", "--", lib.Dir, "p2")
	mustGit(t, top, "submodule", "add", "-q", "--name", "zz", "--", lib.Dir, "p1")
	mustGit(t, top, "commit", "-q", "-m", "subs")
	// git refuses to create "a" next to "a/b"; a crafted .gitmodules in a clone does not
	mustGit(t, top, "config", "-f", ".gitmodules", "--rename-section", "submodule.zz", "submodule.a")
	if d, err := top.ModulesDir(ctx, "a"); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Errorf("ModulesDir(a) = %q, %v, want a refusal (a/b lives inside)", d, err)
	}
	if d, err := top.ModulesDir(ctx, "a/b"); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Errorf("ModulesDir(a/b) = %q, %v, want a refusal (a is listed)", d, err)
	}
	if err := top.RemoveSubmodule(ctx, "p1", false); err == nil {
		t.Error("RemoveSubmodule(p1) must refuse")
	}
	if !present(filepath.Join(top.Dir, "p1")) || !present(gitPathIn(t, top, "modules/a/b")) {
		t.Error("something was deleted")
	}
}

func TestLocationSubmodule(t *testing.T) {
	ctx := context.Background()
	top, _, _ := superWithSub(t)
	s := &Runner{Dir: top.Dir + "/sub ố"}
	fi, err := os.Lstat(s.Dir + "/.git")
	if err != nil || !fi.Mode().IsRegular() {
		t.Fatalf(".git of a submodule: %v %v", fi, err)
	}
	loc, err := s.Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, loc.Superproject, top.Dir)
	samePath(t, loc.GitDir, top.Dir+"/.git/modules/sub ố")
	if loc.CommonDir != loc.GitDir || loc.LinkedWorktree {
		t.Errorf("location = %+v", loc)
	}
	// `submodule add` leaves the submodule on its branch; `update` in a
	// fresh clone detaches it. Both read through the submodule's .git file.
	if st := mustStatus(t, s); st.Detached || st.Branch != "main" {
		t.Errorf("added submodule status = %+v", st)
	}
	c := cloneOf(t, top.Dir)
	mustGit(t, c, "submodule", "update", "-q", "--init")
	if !mustStatus(t, &Runner{Dir: c.Dir + "/sub ố"}).Detached {
		t.Error("updated submodule should be detached")
	}
	if st, err := s.RepoState(ctx); err != nil || st != RepoClean {
		t.Errorf("state = %v %v", st, err)
	}
	wl, err := s.ListWorktrees(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(wl) != 1 || !wl[0].Main || !wl[0].Current {
		t.Fatalf("worktrees = %+v", wl)
	}
	samePath(t, wl[0].Path, top.Dir+"/sub ố")
}

// A submodule named "a/objects" would resolve to the object store of
// submodule "a"; removing it must not wipe repository "a".
func TestRemoveSubmoduleInsideOtherGitDir(t *testing.T) {
	ctx := context.Background()
	lib := oneCommit(t)
	top := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", "--name", "z1", "--", lib.Dir, "p1")
	mustGit(t, top, "submodule", "add", "-q", "--name", "z2", "--", lib.Dir, "p2")
	mustGit(t, top, "config", "-f", ".gitmodules", "--rename-section", "submodule.z1", "submodule.a")
	mustGit(t, top, "config", "-f", ".gitmodules", "--rename-section", "submodule.z2", "submodule.a/objects")
	mustGit(t, top, "add", ".gitmodules")
	mustGit(t, top, "commit", "-q", "-m", "crafted")
	c := cloneOf(t, top.Dir)
	mustGit(t, c, "submodule", "update", "-q", "--init", "--", "p1")
	mod := gitPathIn(t, c, "modules/a")
	if !present(filepath.Join(mod, "HEAD")) {
		t.Fatalf("fixture: %s has no HEAD", mod)
	}

	err := c.RemoveSubmodule(ctx, "p2", false)
	if err == nil || !strings.Contains(err.Error(), "overlaps another submodule's repository") {
		t.Fatalf("RemoveSubmodule(p2) = %v", err)
	}
	for _, f := range []string{"HEAD", "objects"} {
		if !present(filepath.Join(mod, f)) {
			t.Errorf("%s/%s was deleted", mod, f)
		}
	}
	if _, err := (&Runner{Dir: c.Dir + "/p1"}).RunString(ctx, "log", "-1"); err != nil {
		t.Errorf("git log in p1: %v", err)
	}
	if !present(filepath.Join(c.Dir, "p2")) {
		t.Error("p2 folder was removed")
	}
}
