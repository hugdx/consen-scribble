package gittests

import (
	. "consen-scribble/internal/git"

	"strings"
	"testing"
)

func TestRepoStateSequencer(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f", "0", "base")
	mustGit(t, r, "switch", "-q", "-c", "side")
	s1 := commitFile(t, r, "f", "1", "s1")
	s2 := commitFile(t, r, "g", "g", "s2")
	s3 := commitFile(t, r, "h", "h", "s3")
	mustGit(t, r, "switch", "-q", "main")
	commitFile(t, r, "f", "x", "m1")

	if _, err := r.Run(bctx, nil, "cherry-pick", s1, s2, s3); err == nil {
		t.Fatal("cherry-pick of s1 should conflict")
	}
	if st, _ := r.RepoState(bctx); st != RepoCherryPick {
		t.Fatalf("state = %q, want cherry-picking", st)
	}
	writeFile(t, r, "f", "1")
	mustGit(t, r, "add", "f")
	mustGit(t, r, "commit", "-q", "--no-edit")
	if exists(r, ".git/CHERRY_PICK_HEAD") {
		t.Fatal("CHERRY_PICK_HEAD should be gone")
	}
	if st, _ := r.RepoState(bctx); st != RepoCherryPick {
		t.Fatalf("state after manual commit = %q, want cherry-picking", st)
	}
	op, err := r.Operation(bctx)
	if err != nil {
		t.Fatal(err)
	}
	if op.Remaining < 2 {
		t.Fatalf("Remaining = %d, want >= 2", op.Remaining)
	}
	res, err := r.ContinueOperation(bctx)
	if err != nil || !res.Success {
		t.Fatalf("continue: %+v %v", res, err)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state = %q, want normal", st)
	}
	if got := strings.Join(strings.Fields(mustGit(t, r, "log", "-4", "--format=%s")), " "); got != "s3 s2 s1 m1" {
		t.Fatalf("log = %q", got)
	}
}

func TestRepoStateSequencerRevert(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "1", "c1")
	c2 := commitFile(t, r, "f.txt", "2", "c2")
	commitFile(t, r, "f.txt", "3", "c3")
	c4 := commitFile(t, r, "g.txt", "g", "c4")

	if _, err := r.Run(bctx, nil, "revert", "--no-edit", c2, c4); err == nil {
		t.Fatal("revert of c2 should conflict")
	}
	writeFile(t, r, "f.txt", "1")
	mustGit(t, r, "add", "f.txt")
	mustGit(t, r, "commit", "-q", "--no-edit")
	if exists(r, ".git/REVERT_HEAD") {
		t.Fatal("REVERT_HEAD should be gone")
	}
	if st, _ := r.RepoState(bctx); st != RepoReverting {
		t.Fatalf("state = %q, want reverting", st)
	}
	res, err := r.ContinueOperation(bctx)
	if err != nil || !res.Success {
		t.Fatalf("continue: %+v %v", res, err)
	}
	if exists(r, "g.txt") {
		t.Fatal("g.txt should be reverted away")
	}
}

func TestOpResultInProgress(t *testing.T) {
	t.Run("empty pick", func(t *testing.T) {
		r := newTestRepo(t)
		commitFile(t, r, "a.txt", "1", "c1")
		mustGit(t, r, "switch", "-q", "-c", "b")
		e := commitFile(t, r, "a.txt", "2", "change a")
		mustGit(t, r, "switch", "-q", "main")
		commitFile(t, r, "a.txt", "2", "same change on main")
		res, err := r.CherryPick(bctx, e)
		if err != nil {
			t.Fatal(err)
		}
		if res.Success || !res.InProgress || len(res.Conflicts) != 0 {
			t.Fatalf("result = %+v", res)
		}
		op, err := r.Operation(bctx)
		if err != nil {
			t.Fatal(err)
		}
		want := OperationInfo{Kind: RepoCherryPick, Action: "pick", Hash: e, Subject: "change a"}
		if op.Kind != want.Kind || op.Action != want.Action || op.Hash != want.Hash || op.Subject != want.Subject {
			t.Fatalf("op = %+v, want %+v", op, want)
		}
	})
	t.Run("merge no-commit", func(t *testing.T) {
		r := newTestRepo(t)
		commitFile(t, r, "a.txt", "1", "c1")
		mustGit(t, r, "switch", "-q", "-c", "f")
		commitFile(t, r, "b.txt", "b", "fb")
		mustGit(t, r, "switch", "-q", "main")
		res, err := r.Merge(bctx, MergeOptions{Branch: "f", NoCommit: true, NoFF: true})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Success || !res.InProgress {
			t.Fatalf("result = %+v", res)
		}
		op, _ := r.Operation(bctx)
		if op.Kind != RepoMerging {
			t.Fatalf("kind = %q", op.Kind)
		}
	})
	t.Run("rebase conflict", func(t *testing.T) {
		r := setupConflict(t)
		mustGit(t, r, "switch", "-q", "feature")
		res, err := r.Rebase(bctx, "main")
		if err != nil {
			t.Fatal(err)
		}
		if res.Success || !res.InProgress || len(res.Conflicts) == 0 {
			t.Fatalf("result = %+v", res)
		}
		st := mustStatus(t, r)
		op := st.Operation
		if op.Kind != RepoRebasing || op.Stopped != "conflict" || op.HeadName != "feature" ||
			op.Step != 1 || op.Total != 1 || op.Action != "pick" || op.Subject != "feature change" {
			t.Fatalf("op = %+v", op)
		}
		if err := r.AbortOperation(bctx); err != nil {
			t.Fatal(err)
		}
		if st := mustStatus(t, r); st.Operation.Kind != RepoClean {
			t.Fatalf("kind after abort = %q", st.Operation.Kind)
		}
	})
}

func TestParseGitVersion(t *testing.T) {
	cases := []struct {
		in      string
		a, b, c int
		ok      bool
	}{
		{"git version 2.53.0", 2, 53, 0, true},
		{"git version 2.39.5.windows.1", 2, 39, 5, true},
		{"git version 2.30.0 (Apple Git-130)", 2, 30, 0, true},
		{"git version 2.45", 2, 45, 0, true},
		{"nonsense", 0, 0, 0, false},
	}
	for _, c := range cases {
		a, b, p, ok := ParseGitVersion(c.in)
		if ok != c.ok || (ok && (a != c.a || b != c.b || p != c.c)) {
			t.Errorf("%q = %d.%d.%d %v", c.in, a, b, p, ok)
		}
	}
}

func TestFeatures(t *testing.T) {
	r := &Runner{}
	if !r.VersionAtLeast(bctx, 2, 30) {
		t.Fatal("git >= 2.30 expected")
	}
	if r.VersionAtLeast(bctx, 99, 0) {
		t.Fatal("git >= 99.0 unexpected")
	}
	if r.VersionAtLeast(bctx, 2, 38) {
		if f := r.Features(bctx); !f.UpdateRefs || !f.FixupAmend {
			t.Fatalf("features = %+v", f)
		}
	}
}

func TestStashApplyConflictNotInProgress(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1\n", "c1")
	writeFile(t, r, "a.txt", "stashed\n")
	mustGit(t, r, "stash", "push", "-q")
	commitFile(t, r, "a.txt", "other\n", "c2")
	res, err := r.StashApply(bctx, 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success || len(res.Conflicts) == 0 || res.InProgress {
		t.Fatalf("result = %+v, want conflicts and !InProgress", res)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state = %q", st)
	}
}

func TestOperationExecStop(t *testing.T) {
	// A failing exec stops the rebase; Arg carries the command.
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "c1")
	mustGit(t, r, "switch", "-q", "-c", "side")
	commitFile(t, r, "b.txt", "b", "sb")
	mustGit(t, r, "switch", "-q", "main")
	commitFile(t, r, "c.txt", "c", "mc")
	// Stop a rebase at a failing exec to inspect Arg/Stopped.
	if _, err := r.Run(bctx, nil, "rebase", "-q", "--exec", "false", "side"); err == nil {
		t.Fatal("exec should fail")
	}
	op, _ := r.Operation(bctx)
	if op.Kind != RepoRebasing || op.Action != "exec" || op.Arg != "false" || op.Stopped != "exec" || op.Hash != "" {
		t.Fatalf("op = %+v", op)
	}
}
