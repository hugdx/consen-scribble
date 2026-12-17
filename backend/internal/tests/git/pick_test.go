package gittests

import (
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

type mergeFix struct {
	r                  *Runner
	base, side1, side2 string
	main1, merge       string
}

// mergeRepo: base (m.txt); side: side1 (s.txt), side2 (append); main: main1 (n.txt); merge M.
func mergeRepo(t *testing.T) mergeFix {
	t.Helper()
	r := newTestRepo(t)
	f := mergeFix{r: r}
	f.base = commitFile(t, r, "m.txt", "m\n", "base")
	mustGit(t, r, "switch", "-q", "-c", "side")
	f.side1 = commitFile(t, r, "s.txt", "s\n", "side1")
	f.side2 = commitFile(t, r, "s.txt", "s\ns2\n", "side2")
	mustGit(t, r, "switch", "-q", "main")
	f.main1 = commitFile(t, r, "n.txt", "n\n", "main1")
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	f.merge = mustGit(t, r, "rev-parse", "HEAD")
	return f
}

func subject(t *testing.T, r *Runner, rev string) string {
	t.Helper()
	return mustGit(t, r, "log", "-1", "--format=%s", rev)
}

func TestCherryPickOptions(t *testing.T) {
	f := mergeRepo(t)
	r := f.r
	mustGit(t, r, "checkout", "-q", "-b", "t", f.main1)
	res, err := r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{f.side1, f.side2}, RecordOrigin: true})
	if err != nil || !res.Success {
		t.Fatalf("pick: %+v %v", res, err)
	}
	if got := mustGit(t, r, "log", "-2", "--format=%s"); got != "side2\nside1" {
		t.Fatalf("order: %q", got)
	}
	if body := mustGit(t, r, "log", "-1", "--format=%B"); !strings.Contains(body, "(cherry picked from commit "+f.side2+")") {
		t.Fatalf("no -x line: %q", body)
	}

	mustGit(t, r, "reset", "-q", "--hard", f.main1)
	if _, err := r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{f.merge}}); err == nil || !strings.Contains(err.Error(), "no -m option") {
		t.Fatalf("merge without mainline: %v", err)
	}
	mustGit(t, r, "reset", "-q", "--hard", f.main1)
	res, err = r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{f.merge}, Mainline: 1})
	if err != nil || !res.Success {
		t.Fatalf("mainline: %+v %v", res, err)
	}
	if !exists(r, "s.txt") || subject(t, r, "HEAD") != "merge side" {
		t.Fatal("mainline pick result wrong")
	}
	mustGit(t, r, "reset", "-q", "--hard", f.main1)
	if _, err := r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{f.merge}, Mainline: 3}); err == nil || !strings.Contains(err.Error(), "parent 3") {
		t.Fatalf("mainline 3: %v", err)
	}
	mustGit(t, r, "reset", "-q", "--hard", f.main1)

	head := mustGit(t, r, "rev-parse", "HEAD")
	res, err = r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{f.side1}, NoCommit: true})
	if err != nil || !res.Success || res.InProgress {
		t.Fatalf("no-commit: %+v %v", res, err)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != head {
		t.Fatal("HEAD moved")
	}
	if findChange(mustStatus(t, r).Staged, "s.txt") == nil {
		t.Fatal("s.txt not staged")
	}

	for _, o := range []CherryPickOptions{
		{},
		{Commits: []string{"-x"}},
		{Commits: []string{f.side1}, Mainline: -1},
	} {
		if _, err := r.CherryPickWith(bctx, o); err == nil {
			t.Fatalf("expected error for %+v", o)
		}
	}
}

func TestRevertOptions(t *testing.T) {
	f := mergeRepo(t)
	res, err := f.r.RevertWith(bctx, RevertOptions{Commits: []string{f.merge}, Mainline: 1})
	if err != nil || !res.Success {
		t.Fatalf("revert merge: %+v %v", res, err)
	}
	if subject(t, f.r, "HEAD") != `Revert "merge side"` || exists(f.r, "s.txt") {
		t.Fatal("revert merge result wrong")
	}

	lin := func() (*Runner, string, string) {
		r := newTestRepo(t)
		commitFile(t, r, "a.txt", "a\n", "c1")
		c2 := commitFile(t, r, "b.txt", "b\n", "c2")
		c3 := commitFile(t, r, "c.txt", "c\n", "c3")
		return r, c2, c3
	}
	r, c2, c3 := lin()
	if res, err := r.RevertWith(bctx, RevertOptions{Commits: []string{c3, c2}}); err != nil || !res.Success {
		t.Fatalf("revert two: %+v %v", res, err)
	}
	if got := mustGit(t, r, "log", "-2", "--format=%s"); got != "Revert \"c2\"\nRevert \"c3\"" {
		t.Fatalf("order: %q", got)
	}

	r, _, c3 = lin()
	head := mustGit(t, r, "rev-parse", "HEAD")
	if res, err := r.RevertWith(bctx, RevertOptions{Commits: []string{c3}, NoCommit: true}); err != nil || !res.Success {
		t.Fatalf("no-commit: %+v %v", res, err)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != head {
		t.Fatal("HEAD moved")
	}
	c := findChange(mustStatus(t, r).Staged, "c.txt")
	if c == nil || c.State != StateDeleted {
		t.Fatalf("c.txt: %+v", c)
	}
}

func TestPickRefusesDuringOperation(t *testing.T) {
	r := setupConflict(t)
	res, err := r.Merge(bctx, MergeOptions{Branch: "feature"})
	if err != nil || res.Success {
		t.Fatalf("merge should conflict: %+v %v", res, err)
	}
	const want = "while a merge is in progress"
	if _, err := r.CherryPickWith(bctx, CherryPickOptions{Commits: []string{"main"}}); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("cherry-pick: %v", err)
	}
	if _, err := r.RevertWith(bctx, RevertOptions{Commits: []string{"main"}}); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("revert: %v", err)
	}
	if _, err := r.Merge(bctx, MergeOptions{Branch: "feature"}); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("merge: %v", err)
	}
}

func TestResetModes(t *testing.T) {
	setup := func() (*Runner, string, string) {
		r := newTestRepo(t)
		writeFile(t, r, "b.txt", "1")
		commitFile(t, r, "a.txt", "1", "c1")
		mustGit(t, r, "add", "b.txt")
		mustGit(t, r, "commit", "-q", "--amend", "--no-edit")
		c1 := mustGit(t, r, "rev-parse", "HEAD")
		c2 := commitFile(t, r, "a.txt", "2", "c2")
		return r, c1, c2
	}
	// (1) keep with unrelated local change
	r, c1, c2 := setup()
	writeFile(t, r, "b.txt", "local")
	if err := r.ResetTo(bctx, c1, "keep"); err != nil {
		t.Fatal(err)
	}
	if readFile(t, r, "a.txt") != "1" || readFile(t, r, "b.txt") != "local" {
		t.Fatal("keep result wrong")
	}
	// (2) keep with conflicting local change
	r, c1, c2 = setup()
	writeFile(t, r, "a.txt", "local")
	if err := r.ResetTo(bctx, c1, "keep"); err == nil {
		t.Fatal("keep should fail")
	}
	if mustGit(t, r, "rev-parse", "HEAD") != c2 {
		t.Fatal("HEAD moved")
	}
	// (3) merge keeps unstaged
	r, c1, _ = setup()
	writeFile(t, r, "b.txt", "local")
	if err := r.ResetTo(bctx, c1, "merge"); err != nil {
		t.Fatal(err)
	}
	if readFile(t, r, "b.txt") != "local" {
		t.Fatal("merge lost local change")
	}
	// (4) soft / mixed / hard
	r, c1, _ = setup()
	if err := r.ResetTo(bctx, c1, "soft"); err != nil {
		t.Fatal(err)
	}
	if findChange(mustStatus(t, r).Staged, "a.txt") == nil {
		t.Fatal("soft: a.txt not staged")
	}
	r, c1, _ = setup()
	if err := r.ResetTo(bctx, c1, "mixed"); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if findChange(st.Unstaged, "a.txt") == nil || findChange(st.Staged, "a.txt") != nil {
		t.Fatal("mixed: a.txt should be unstaged")
	}
	r, c1, _ = setup()
	if err := r.ResetTo(bctx, c1, "hard"); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); len(st.Staged)+len(st.Unstaged) != 0 {
		t.Fatalf("hard: not clean: %+v", st)
	}
	if err := r.ResetTo(bctx, c1, "bogus"); err == nil {
		t.Fatal("bogus mode accepted")
	}
	if err := r.ResetTo(bctx, "-x", "soft"); err == nil {
		t.Fatal("-x accepted")
	}
}

func TestMergeStrategyOption(t *testing.T) {
	r := setupConflict(t)
	res, err := r.Merge(bctx, MergeOptions{Branch: "feature", StrategyOption: "theirs"})
	if err != nil || !res.Success {
		t.Fatalf("theirs: %+v %v", res, err)
	}
	if readFile(t, r, "f.txt") != "feature\n" {
		t.Fatalf("f.txt = %q", readFile(t, r, "f.txt"))
	}
	r = setupConflict(t)
	for _, v := range []string{"-x", "a b"} {
		if _, err := r.Merge(bctx, MergeOptions{Branch: "feature", StrategyOption: v}); err == nil {
			t.Fatalf("%q accepted", v)
		}
		if st, _ := r.RepoState(bctx); st != RepoClean {
			t.Fatalf("state after %q: %v", v, st)
		}
	}
}
