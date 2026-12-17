package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestApplyPatchesAm(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	if len(ps) != 4 {
		t.Fatalf("makePatches = %v", ps)
	}
	b := patchTarget(t)
	res, err := b.ApplyPatches(bctx, ps, ApplyPatchOptions{Am: true, SignOff: true})
	if err != nil || !res.Success || res.InProgress || len(res.Conflicts) != 0 {
		t.Fatalf("ApplyPatches = %+v, %v", res, err)
	}
	if got := lastSubjects(t, b, 4); !reflect.DeepEqual(got, []string{"c5", "c4", "c3", "c2"}) {
		t.Fatalf("subjects = %v", got)
	}
	if msg := mustGit(t, b, "log", "-1", "--format=%B"); !strings.Contains(msg, "Signed-off-by: Test User <test@example.com>") {
		t.Fatalf("message = %q", msg)
	}
	if got, want := readRepoFile(t, b, "f.txt"), readRepoFile(t, a, "f.txt"); got != want {
		t.Fatalf("f.txt = %q, want %q", got, want)
	}
}

func TestRepoStateApplying(t *testing.T) {
	b, _ := amStopped(t)
	st, err := b.RepoState(bctx)
	if err != nil || st != RepoApplying {
		t.Fatalf("RepoState = %v, %v", st, err)
	}
	op, err := b.Operation(bctx)
	if err != nil {
		t.Fatal(err)
	}
	got := OperationInfo{Kind: op.Kind, Step: op.Step, Total: op.Total, Action: op.Action, Subject: op.Subject, Stopped: op.Stopped, Hash: op.Hash}
	want := OperationInfo{Kind: RepoApplying, Step: 1, Total: 2, Action: "apply", Subject: "c2", Stopped: "patch", Hash: ""}
	if got != want {
		t.Fatalf("Operation = %+v, want %+v", got, want)
	}
	if mustStatus(t, b).State != RepoApplying {
		t.Fatalf("Status.State = %v", mustStatus(t, b).State)
	}
}

func TestApplyPatchesAmStoppedResult(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	b := conflictTarget(t)
	res, err := b.ApplyPatches(bctx, ps[:2], ApplyPatchOptions{Am: true})
	if err != nil || res.Success || !res.InProgress || len(res.Conflicts) != 0 {
		t.Fatalf("ApplyPatches = %+v, %v", res, err)
	}
}

func TestApplyPatchesAmConflictContinueSkipAbort(t *testing.T) {
	setup := func(t *testing.T) (b *Runner, ps []string, conflictHead string) {
		a, h := fiveCommits(t)
		ps = makePatches(t, a, h[0]+".."+h[4])
		b = conflictTarget(t)
		return b, ps, mustGit(t, b, "rev-parse", "HEAD")
	}
	t.Run("continue", func(t *testing.T) {
		b, ps, _ := setup(t)
		res, err := b.ApplyPatches(bctx, ps, ApplyPatchOptions{Am: true, ThreeWay: true})
		if err != nil || !res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"f.txt"}) {
			t.Fatalf("ApplyPatches = %+v, %v", res, err)
		}
		if op, _ := b.Operation(bctx); op.Stopped != "conflict" {
			t.Fatalf("Stopped = %q", op.Stopped)
		}
		resolve(t, b, "l1\nl2\n")
		res, err = b.ContinueOperation(bctx)
		if err != nil || !res.Success || res.InProgress {
			t.Fatalf("ContinueOperation = %+v, %v", res, err)
		}
		if got := lastSubjects(t, b, 4); !reflect.DeepEqual(got, []string{"c5", "c4", "c3", "c2"}) {
			t.Fatalf("subjects = %v", got)
		}
		if got := readRepoFile(t, b, "f.txt"); got != "l1\nl2\nl3\nl4\nl5\n" {
			t.Fatalf("f.txt = %q", got)
		}
	})
	t.Run("skip", func(t *testing.T) {
		b, ps, head := setup(t)
		res, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{Am: true, ThreeWay: true})
		if err != nil || !res.InProgress || len(res.Conflicts) == 0 {
			t.Fatalf("ApplyPatches = %+v, %v", res, err)
		}
		res, err = b.SkipOperation(bctx)
		if err != nil || res.InProgress {
			t.Fatalf("SkipOperation = %+v, %v", res, err)
		}
		assertCleanAt(t, b, head)
	})
	t.Run("abort", func(t *testing.T) {
		b, ps, head := setup(t)
		res, err := b.ApplyPatches(bctx, ps, ApplyPatchOptions{Am: true, ThreeWay: true})
		if err != nil || !res.InProgress {
			t.Fatalf("ApplyPatches = %+v, %v; want a stop", res, err)
		}
		if err := b.AbortOperation(bctx); err != nil {
			t.Fatal(err)
		}
		assertCleanAt(t, b, head)
	})
}

func assertCleanAt(t *testing.T, b *Runner, head string) {
	t.Helper()
	if st, _ := b.RepoState(bctx); st != RepoClean {
		t.Fatalf("RepoState = %v", st)
	}
	if got := mustGit(t, b, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD = %s, want %s", got, head)
	}
	s := mustStatus(t, b)
	if len(s.Staged)+len(s.Unstaged)+len(s.Conflicts) != 0 {
		t.Fatalf("status not clean: %+v", s)
	}
}

func TestApplyPatchesApplyMode(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])

	t.Run("clean", func(t *testing.T) {
		b := patchTarget(t)
		head := mustGit(t, b, "rev-parse", "HEAD")
		res, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{})
		if err != nil || !res.Success {
			t.Fatalf("ApplyPatches = %+v, %v", res, err)
		}
		if mustGit(t, b, "rev-parse", "HEAD") != head {
			t.Fatal("HEAD moved")
		}
		if got := readRepoFile(t, b, "f.txt"); got != "l1\nl2\n" {
			t.Fatalf("f.txt = %q", got)
		}
		if s := mustStatus(t, b); len(s.Staged) != 0 || len(s.Unstaged) != 1 {
			t.Fatalf("status = %+v", s)
		}
	})
	t.Run("sign-off needs am", func(t *testing.T) {
		b := patchTarget(t)
		_, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{SignOff: true})
		if err == nil || !strings.Contains(err.Error(), "sign-off needs git am") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("conflict without 3-way then with", func(t *testing.T) {
		b := conflictTarget(t)
		before := mustStatus(t, b)
		if _, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{}); err == nil || !strings.Contains(err.Error(), "patch does not apply") {
			t.Fatalf("err = %v; want git's patch does not apply", err)
		}
		if after := mustStatus(t, b); !reflect.DeepEqual(before, after) {
			t.Fatalf("status changed: %+v -> %+v", before, after)
		}
		res, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{ThreeWay: true})
		if err != nil || res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"f.txt"}) {
			t.Fatalf("ApplyPatches = %+v, %v", res, err)
		}
		// Unmerged files that were already there: git's refusal is returned
		// and they are not reported as caused by this call.
		if _, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{ThreeWay: true}); err == nil {
			t.Fatal("want git's error with pre-existing unmerged files")
		}
	})
	t.Run("pre-existing conflicts are not reported", func(t *testing.T) {
		b := conflictTarget(t)
		if _, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{ThreeWay: true}); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "g.patch")
		if err := os.WriteFile(p, []byte("diff --git a/g.txt b/g.txt\nnew file mode 100644\n--- /dev/null\n+++ b/g.txt\n@@ -0,0 +1 @@\n+y\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := b.ApplyPatches(bctx, []string{p}, ApplyPatchOptions{})
		if err != nil || !res.Success || len(res.Conflicts) != 0 {
			t.Fatalf("ApplyPatches = %+v, %v; want success without the old conflict", res, err)
		}
	})
}

func TestApplyPatchesDirtyIndex(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	b := patchTarget(t)
	writeFile(t, b, "other.txt", "x\n")
	mustGit(t, b, "add", "other.txt")
	_, err := b.ApplyPatches(bctx, ps, ApplyPatchOptions{Am: true})
	if err == nil || !strings.Contains(err.Error(), "clean index") {
		t.Fatalf("err = %v", err)
	}
	if st, _ := b.RepoState(bctx); st != RepoClean {
		t.Fatalf("RepoState = %v", st)
	}
	if op, _ := b.Operation(bctx); op.Kind != RepoClean {
		t.Fatalf("Operation = %+v", op)
	}
}

func TestApplyPatchesValidation(t *testing.T) {
	b := patchTarget(t)
	for name, c := range map[string]struct {
		paths []string
		opts  ApplyPatchOptions
		want  string
	}{
		"none":       {nil, ApplyPatchOptions{Am: true}, "no patch files"},
		"empty path": {[]string{"a.patch", ""}, ApplyPatchOptions{Am: true}, "empty patch path"},
		"sign-off":   {[]string{"a.patch"}, ApplyPatchOptions{SignOff: true}, "sign-off needs git am"},
	} {
		if _, err := b.ApplyPatches(bctx, c.paths, c.opts); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

// Review focus: file names starting with "-" or holding spaces and non-ASCII
// letters reach git as plain paths.
func TestApplyPatchesOddPaths(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	b := patchTarget(t)
	copyFile := func(src, dst string) {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyFile(ps[0], filepath.Join(b.Dir, "-x ố.patch"))
	second := filepath.Join(t.TempDir(), "dir with space ố", "p.patch")
	copyFile(ps[1], second)
	// The first patch file sits untracked in the work tree; am does not mind.
	res, err := b.ApplyPatches(bctx, []string{"-x ố.patch", second}, ApplyPatchOptions{Am: true})
	if err != nil || !res.Success {
		t.Fatalf("ApplyPatches = %+v, %v", res, err)
	}
	if got := lastSubjects(t, b, 2); !reflect.DeepEqual(got, []string{"c3", "c2"}) {
		t.Fatalf("subjects = %v", got)
	}
}

// Review focus: CRLF patch files (bytes pinned).
func TestApplyPatchesCRLF(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	b := patchTarget(t)
	c := filepath.Join(t.TempDir(), "c.patch")
	crlf(t, ps[0], c)
	res, err := b.ApplyPatches(bctx, []string{c}, ApplyPatchOptions{Am: true})
	if err != nil || !res.Success {
		t.Fatalf("am = %+v, %v", res, err)
	}
	if got := readRepoFile(t, b, "f.txt"); strings.Contains(got, "\r") {
		t.Fatalf("f.txt has CR: %q", got)
	}
	mustGit(t, b, "reset", "--hard", "HEAD~1")
	if _, err := b.ApplyPatches(bctx, []string{c}, ApplyPatchOptions{}); err == nil {
		t.Fatal("git apply of a CRLF patch on an LF file should fail")
	}
	res, err = b.ApplyPatches(bctx, []string{c}, ApplyPatchOptions{IgnoreWhitespace: true})
	if err != nil || !res.Success {
		t.Fatalf("apply --ignore-whitespace = %+v, %v", res, err)
	}
	if got := readRepoFile(t, b, "f.txt"); got != "l1\nl2\r\n" {
		t.Fatalf("f.txt = %q", got)
	}
}

func TestApplyPatchesRefusedDuringOperation(t *testing.T) {
	r := setupConflict(t)
	res, err := r.Merge(bctx, MergeOptions{Branch: "feature"})
	if err != nil || res.Success || !res.InProgress {
		t.Fatalf("Merge = %+v, %v; want a conflict stop", res, err)
	}
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	_, err = r.ApplyPatches(bctx, ps, ApplyPatchOptions{Am: true})
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("err = %v", err)
	}
	if st, _ := r.RepoState(bctx); st != RepoMerging {
		t.Fatalf("RepoState = %v", st)
	}
}

func TestListPatchFiles(t *testing.T) {
	r := newTestRepo(t)
	dir := t.TempDir()
	for _, n := range []string{"0002-b.patch", "0001-a.PATCH", "x.diff", "m.mbox", "notes.txt", "sub/0003.patch"} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.ListPatchFiles(dir)
	want := []string{filepath.Join(dir, "0001-a.PATCH"), filepath.Join(dir, "0002-b.patch"), filepath.Join(dir, "m.mbox"), filepath.Join(dir, "x.diff")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ListPatchFiles = %v, %v; want %v", got, err, want)
	}
	if got, err := r.ListPatchFiles(t.TempDir()); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty dir = %#v, %v", got, err)
	}
	if _, err := r.ListPatchFiles(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing dir should fail")
	}
}

// A relative folder is resolved against the repository, like FormatPatch does.
func TestListPatchFilesRelative(t *testing.T) {
	r := newTestRepo(t)
	sub := filepath.Join(r.Dir, "out")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "0001-a.patch"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := r.ListPatchFiles("out")
	if err != nil || !reflect.DeepEqual(got, []string{filepath.Join(sub, "0001-a.patch")}) {
		t.Fatalf("ListPatchFiles(out) = %v, %v", got, err)
	}
}

// Apply mode is allowed during another operation; its result is about the
// apply, not about the merge that is still stopped.
func TestApplyPatchesApplyModeDuringMerge(t *testing.T) {
	r := setupConflict(t)
	res, err := r.Merge(bctx, MergeOptions{Branch: "feature"})
	if err != nil || res.Success || !res.InProgress {
		t.Fatalf("Merge = %+v, %v; want a conflict stop", res, err)
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "good.patch")
	if err := os.WriteFile(good, []byte("diff --git a/g.txt b/g.txt\nnew file mode 100644\n--- /dev/null\n+++ b/g.txt\n@@ -0,0 +1 @@\n+y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = r.ApplyPatches(bctx, []string{good}, ApplyPatchOptions{})
	if err != nil || !res.Success || res.InProgress || len(res.Conflicts) != 0 {
		t.Fatalf("ApplyPatches = %+v, %v; want a plain success", res, err)
	}
	bad := filepath.Join(dir, "bad.patch")
	if err := os.WriteFile(bad, []byte("diff --git a/h.txt b/h.txt\n--- a/h.txt\n+++ b/h.txt\n@@ -1 +1 @@\n-nope\n+yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApplyPatches(bctx, []string{bad}, ApplyPatchOptions{}); err == nil || !strings.Contains(err.Error(), "h.txt") {
		t.Fatalf("err = %v; want git's error", err)
	}
	if st, _ := r.RepoState(bctx); st != RepoMerging {
		t.Fatalf("RepoState = %v", st)
	}
}

// The explicit --no-3way wins over am.threeWay=true.
func TestApplyPatchesNoThreeWayBeatsConfig(t *testing.T) {
	a, h := fiveCommits(t)
	ps := makePatches(t, a, h[0]+".."+h[4])
	b := conflictTarget(t)
	mustGit(t, b, "config", "am.threeWay", "true")
	res, err := b.ApplyPatches(bctx, ps[:1], ApplyPatchOptions{Am: true})
	if err != nil || res.Success || !res.InProgress || len(res.Conflicts) != 0 {
		t.Fatalf("ApplyPatches = %+v, %v; want a plain no-3-way stop", res, err)
	}
	if op, _ := b.Operation(bctx); op.Stopped != "patch" {
		t.Fatalf("Stopped = %q", op.Stopped)
	}
}
