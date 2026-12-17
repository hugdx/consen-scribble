package gittests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func mustAddWorktree(t *testing.T, r *Runner, o AddWorktreeOptions) string {
	t.Helper()
	p, err := r.AddWorktree(context.Background(), o)
	if err != nil {
		t.Fatalf("AddWorktree(%+v): %v", o, err)
	}
	return p
}

func mustList(t *testing.T, r *Runner) []Worktree {
	t.Helper()
	l, err := r.ListWorktrees(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func wantErr(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), sub) {
		t.Errorf("error = %v, want containing %q", err, sub)
	}
}

func TestListWorktrees(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	wt := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(base, "-wt ố"), Branch: "feat", NewBranch: true})
	if wt != filepath.Join(base, "-wt ố") {
		t.Errorf("AddWorktree returned %q", wt)
	}
	det := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(base, "det"), Detach: true})
	mustGit(t, r, "worktree", "lock", "--reason", "usb drive", "--", det)

	list := mustList(t, r)
	if len(list) != 3 {
		t.Fatalf("got %d worktrees: %+v", len(list), list)
	}
	head := mustGit(t, r, "rev-parse", "HEAD")
	if !list[0].Main || !list[0].Current || list[0].Branch != "main" {
		t.Errorf("main entry = %+v", list[0])
	}
	samePath(t, list[0].Path, r.Dir)
	var feat, d *Worktree
	for i := range list {
		switch filepath.Base(list[i].Path) {
		case "-wt ố":
			feat = &list[i]
		case "det":
			d = &list[i]
		}
	}
	if feat == nil || d == nil {
		t.Fatalf("missing entries: %+v", list)
	}
	if feat.Branch != "feat" || feat.Detached || feat.Head != head || feat.Main || feat.Current {
		t.Errorf("feat entry = %+v", *feat)
	}
	if !d.Detached || d.Branch != "" {
		t.Errorf("det entry = %+v", *d)
	}
	if r.VersionAtLeast(ctx, 2, 31) && (!d.Locked || d.LockReason != "usb drive") {
		t.Errorf("det lock = %v %q", d.Locked, d.LockReason)
	}
	for _, w := range list {
		if !filepath.IsAbs(w.Path) || w.Path != filepath.Clean(w.Path) {
			t.Errorf("path %q is not absolute and clean", w.Path)
		}
	}

	in := mustList(t, &Runner{Dir: wt})
	if in[0].Current {
		t.Errorf("main must not be current from a linked worktree")
	}
	cur := 0
	for _, w := range in {
		if w.Current {
			cur++
			samePath(t, w.Path, wt)
		}
	}
	if cur != 1 {
		t.Errorf("current entries = %d", cur)
	}
}

func TestAddWorktreeModes(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	c1 := mustGit(t, r, "rev-parse", "HEAD")
	mustGit(t, r, "branch", "side")

	p := mustAddWorktree(t, r, AddWorktreeOptions{Path: "../side-wt", Branch: "side"})
	if want := filepath.Join(filepath.Dir(r.Dir), "side-wt"); p != want {
		t.Errorf("relative path resolved to %q, want %q", p, want)
	}
	t.Cleanup(func() { os.RemoveAll(p) })
	if got := mustGit(t, &Runner{Dir: p}, "symbolic-ref", "--short", "HEAD"); got != "side" {
		t.Errorf("branch = %q", got)
	}

	nb := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/nb", Branch: "nb", NewBranch: true, StartPoint: c1})
	if got := mustGit(t, r, "rev-parse", "nb"); got != c1 {
		t.Errorf("nb at %q, want %q", got, c1)
	}
	_ = nb

	cases := []struct {
		o   AddWorktreeOptions
		msg string
	}{
		{AddWorktreeOptions{Path: base + "/x", Branch: "y", NewBranch: true, Detach: true}, "choose either a new branch or a detached HEAD"},
		{AddWorktreeOptions{Path: base + "/x", NewBranch: true}, "enter a branch name"},
		{AddWorktreeOptions{Path: base + "/x"}, "choose a branch"},
		{AddWorktreeOptions{Branch: "side"}, "empty path"},
		{AddWorktreeOptions{Path: base + "/x", Detach: true, StartPoint: "-x"}, "invalid revision"},
		{AddWorktreeOptions{Path: base + "/x", Branch: "-b"}, "invalid revision"},
		{AddWorktreeOptions{Path: base + "/y", Branch: "main"}, "already"},
	}
	for _, c := range cases {
		_, err := r.AddWorktree(ctx, c.o)
		wantErr(t, err, c.msg)
	}
	if _, err := os.Stat(base + "/y"); err == nil {
		t.Errorf("base/y exists after failed add")
	}
}

func TestRemoveWorktreeGuards(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	w := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/w", Branch: "w", NewBranch: true})
	wr := &Runner{Dir: w}

	wantErr(t, r.RemoveWorktree(ctx, r.Dir, false), "main working tree")
	wantErr(t, wr.RemoveWorktree(ctx, w, false), "is open")
	if _, err := os.Stat(w); err != nil {
		t.Fatalf("open worktree folder is gone: %v", err)
	}

	// a worktree whose folder contains the open one
	outer := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/outer", Branch: "outer", NewBranch: true})
	inner := mustAddWorktree(t, r, AddWorktreeOptions{Path: outer + "/inner", Branch: "inner", NewBranch: true})
	wantErr(t, (&Runner{Dir: inner}).RemoveWorktree(ctx, outer, true), "is open")
	if _, err := os.Stat(inner); err != nil {
		t.Fatalf("inner worktree folder is gone: %v", err)
	}

	if err := r.LockWorktree(ctx, w, "keep"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, r.RemoveWorktree(ctx, w, true), "locked")
	if err := r.UnlockWorktree(ctx, w); err != nil {
		t.Fatal(err)
	}
	writeFile(t, wr, "new.txt", "x")
	wantErr(t, r.RemoveWorktree(ctx, w, false), "--force")
	if err := r.RemoveWorktree(ctx, w, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w); err == nil {
		t.Errorf("worktree folder still exists")
	}
	// main + outer (+ inner is nested in outer): w is gone
	for _, e := range mustList(t, r) {
		if filepath.Base(e.Path) == "w" {
			t.Errorf("w still listed")
		}
	}
}

func TestMoveLockUnlockWorktree(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	w := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/w", Branch: "w", NewBranch: true})
	moved := filepath.Join(base, "moved ố")
	if err := r.MoveWorktree(ctx, w, moved); err != nil {
		t.Fatal(err)
	}
	var names []string
	var mv *Worktree
	list := mustList(t, r)
	for i, e := range list {
		names = append(names, filepath.Base(e.Path))
		if filepath.Base(e.Path) == "moved ố" {
			mv = &list[i]
		}
	}
	if mv == nil || len(list) != 2 {
		t.Fatalf("list after move: %v", names)
	}
	_ = mv

	if err := r.LockWorktree(ctx, moved, ""); err != nil {
		t.Fatal(err)
	}
	find := func() Worktree {
		for _, e := range mustList(t, r) {
			if filepath.Base(e.Path) == "moved ố" {
				return e
			}
		}
		t.Fatal("moved worktree not listed")
		return Worktree{}
	}
	v31 := r.VersionAtLeast(ctx, 2, 31)
	if e := find(); v31 && (!e.Locked || e.LockReason != "") {
		t.Errorf("after lock: %+v", e)
	}
	wantErr(t, r.MoveWorktree(ctx, moved, base+"/m2"), "locked")
	if err := r.UnlockWorktree(ctx, moved); err != nil {
		t.Fatal(err)
	}
	if e := find(); v31 && e.Locked {
		t.Errorf("after unlock: %+v", e)
	}
	wantErr(t, (&Runner{Dir: moved}).MoveWorktree(ctx, moved, base+"/m3"), "is open")
	wantErr(t, r.MoveWorktree(ctx, r.Dir, base+"/m4"), "main working tree")
}

func TestPruneWorktrees(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	g := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/gone/g", Branch: "g", NewBranch: true})
	_ = g
	if err := os.RemoveAll(base + "/gone"); err != nil {
		t.Fatal(err)
	}
	out, err := r.PruneWorktrees(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || !strings.Contains(out[0], "worktrees/g") {
		t.Fatalf("dry run output = %q", out)
	}
	l := mustList(t, r)
	if len(l) != 2 {
		t.Fatalf("dry run removed an entry: %+v", l)
	}
	if r.VersionAtLeast(ctx, 2, 33) {
		for _, e := range l {
			if !e.Main && !e.Prunable {
				t.Errorf("entry not prunable: %+v", e)
			}
		}
	}
	if _, err := r.PruneWorktrees(ctx, false); err != nil {
		t.Fatal(err)
	}
	if l := mustList(t, r); len(l) != 1 {
		t.Fatalf("after prune: %+v", l)
	}
	out, err = r.PruneWorktrees(ctx, true)
	if err != nil || out == nil || len(out) != 0 {
		t.Errorf("empty prune = %#v, %v", out, err)
	}
}

func TestListWorktreesQuotedLockReason(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	if !r.VersionAtLeast(ctx, 2, 31) {
		t.Skip("git before 2.31 does not print lock reasons")
	}
	wt := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(t.TempDir(), "q"), Detach: true})
	mustGit(t, r, "worktree", "lock", "--reason=say \"hi\"", "--", wt)
	for _, w := range mustList(t, r) {
		if filepath.Base(w.Path) == "q" && (!w.Locked || w.LockReason != `say "hi"`) {
			t.Errorf("lock = %v %q, want the unquoted reason", w.Locked, w.LockReason)
		}
	}
}

// git before 2.31 prints no locked line; ApplyLockFiles reads the lock files.
func TestApplyLockFiles(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	locked := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(base, "l"), Detach: true})
	bare := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(base, "free"), Detach: true})
	noReason := mustAddWorktree(t, r, AddWorktreeOptions{Path: filepath.Join(base, "nr"), Detach: true})
	mustGit(t, r, "worktree", "lock", "--reason=usb drive", "--", locked)
	mustGit(t, r, "worktree", "lock", "--", noReason)
	_ = bare

	want := mustList(t, r)
	got := mustList(t, r)
	for i := range got {
		got[i].Locked, got[i].LockReason = false, ""
	}
	loc, err := r.Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ApplyLockFiles(loc.CommonDir, got)
	for i := range got {
		if got[i].Locked != want[i].Locked || got[i].LockReason != want[i].LockReason {
			t.Errorf("%s: lock files give %v %q, git list gives %v %q", got[i].Path,
				got[i].Locked, got[i].LockReason, want[i].Locked, want[i].LockReason)
		}
	}
	n := 0
	for _, w := range got {
		if w.Locked {
			n++
		}
	}
	if n != 2 {
		t.Errorf("locked entries = %d, want 2", n)
	}
}
