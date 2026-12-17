package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"strings"
	"testing"
)

func headHash(t *testing.T, r *Runner) string {
	t.Helper()
	return mustGit(t, r, "rev-parse", "HEAD")
}

func TestRewordOlderCommit(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	writeFile(t, r, "f1.txt", "dirty\n")
	res, err := r.RewordCommit(ctx, hs[1], "#12 new ✓ subject\r\n\r\n-body line\n")
	if err != nil || !res.Success || res.InProgress {
		t.Fatalf("RewordCommit = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1"); strings.TrimSpace(got) != "#12 new ✓ subject\n\n-body line" {
		t.Fatalf("message = %q", got)
	}
	if mustGit(t, r, "rev-parse", "HEAD~1^{tree}") != mustGit(t, r, "rev-parse", hs[1]+"^{tree}") {
		t.Fatal("tree changed")
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "c3" {
		t.Fatalf("HEAD subject = %q", got)
	}
	if got := readFile(t, r, "f1.txt"); got != "dirty\n" {
		t.Fatalf("f1.txt = %q", got)
	}
	if c := findChange(mustStatus(t, r).Unstaged, "f1.txt"); c == nil {
		t.Fatal("f1.txt no longer modified")
	}

	// HEAD with a staged change keeps the index.
	mustGit(t, r, "checkout", "--", "f1.txt")
	writeFile(t, r, "f3.txt", "3b\n")
	mustGit(t, r, "add", "f3.txt")
	if res, err := r.RewordCommit(ctx, headHash(t, r), "x"); err != nil || !res.Success {
		t.Fatalf("reword HEAD = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "x" {
		t.Fatalf("HEAD subject = %q", got)
	}
	if findChange(mustStatus(t, r).Staged, "f3.txt") == nil {
		t.Fatal("f3.txt no longer staged")
	}
	mustGit(t, r, "reset", "-q", "--hard")

	// Root commit.
	c1 := mustGit(t, r, "rev-list", "--max-parents=0", "HEAD")
	if res, err := r.RewordCommit(ctx, c1, "root msg"); err != nil || !res.Success {
		t.Fatalf("reword root = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s", "HEAD~2"); got != "root msg" {
		t.Fatalf("root subject = %q", got)
	}
}

func TestRewordErrors(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	if _, err := r.RewordCommit(ctx, hs[1], "  "); err == nil || !strings.Contains(err.Error(), "must not be empty") {
		t.Fatalf("blank: %v", err)
	}
	mustGit(t, r, "checkout", "-q", "-b", "side", hs[0])
	other := commitFile(t, r, "s.txt", "s\n", "side")
	mustGit(t, r, "checkout", "-q", "main")
	if _, err := r.RewordCommit(ctx, other, "m"); err == nil || !strings.Contains(err.Error(), "not in the current branch") {
		t.Fatalf("other branch: %v", err)
	}
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	if _, err := r.RewordCommit(ctx, hs[1], "m"); err == nil || !strings.Contains(err.Error(), "merge commits") {
		t.Fatalf("merges in range: %v", err)
	}
	if _, err := r.RewordCommit(ctx, headHash(t, r), "m"); err == nil || !strings.Contains(err.Error(), "is a merge commit") {
		t.Fatalf("merge target: %v", err)
	}
	if _, err := r.RewordCommit(ctx, "-x", "m"); err == nil {
		t.Fatal("expected an error for an option-like revision")
	}
	r2 := setupConflict(t)
	if _, err := r2.Merge(ctx, MergeOptions{Branch: "feature"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.RewordCommit(ctx, mustGit(t, r2, "rev-parse", "HEAD"), "m"); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("operation in progress: %v", err)
	}
}

func TestEditCommit(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	res, err := r.EditCommit(ctx, hs[1])
	if err != nil || !res.InProgress {
		t.Fatalf("EditCommit = %+v, %v", res, err)
	}
	op, err := r.Operation(ctx)
	if err != nil || op.Stopped != "edit" || op.Hash != hs[1] {
		t.Fatalf("Operation = %+v, %v", op, err)
	}
	if headHash(t, r) != hs[1] {
		t.Fatal("HEAD is not the edited commit")
	}
	writeFile(t, r, "f2.txt", "edited\n")
	mustGit(t, r, "add", "f2.txt")
	if res, err := r.ContinueOperation(ctx); err != nil || !res.Success {
		t.Fatalf("continue = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "show", "HEAD~1:f2.txt"); got != "edited" {
		t.Fatalf("f2.txt = %q", got)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "c3" {
		t.Fatalf("HEAD subject = %q", got)
	}

	// Root commit.
	c1 := mustGit(t, r, "rev-list", "--max-parents=0", "HEAD")
	res, err = r.EditCommit(ctx, c1)
	if err != nil || !res.InProgress || headHash(t, r) != c1 {
		t.Fatalf("EditCommit root = %+v, %v", res, err)
	}
	if err := r.AbortOperation(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestCreateFixupCommits(t *testing.T) {
	keepingServer(t)
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	if _, err := r.CreateFixupCommit(ctx, hs[1], "fixup", ""); err == nil || !strings.Contains(err.Error(), "stage") {
		t.Fatalf("nothing staged: %v", err)
	}
	stage := func(s string) {
		writeFile(t, r, "f2.txt", s)
		mustGit(t, r, "add", "f2.txt")
	}
	stage("2b\n")
	h, err := r.CreateFixupCommit(ctx, hs[1], "fixup", "")
	if err != nil || h != headHash(t, r) {
		t.Fatalf("fixup = %q, %v", h, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "fixup! c2" {
		t.Fatalf("subject = %q", got)
	}
	stage("2c\n")
	if _, err := r.CreateFixupCommit(ctx, hs[1], "squash", "more"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%B"); strings.TrimSpace(got) != "squash! c2\n\nmore" {
		t.Fatalf("squash message = %q", got)
	}
	if r.Features(ctx).FixupAmend {
		stage("2d\n")
		if _, err := r.CreateFixupCommit(ctx, hs[1], "amend", "c2 better"); err != nil {
			t.Fatal(err)
		}
		if got := mustGit(t, r, "log", "-1", "--format=%B"); strings.TrimSpace(got) != "amend! c2\n\nc2 better" {
			t.Fatalf("amend message = %q", got)
		}
		if res, err := r.RebaseWith(ctx, RebaseOptions{Upstream: hs[0], Autosquash: true}); err != nil || !res.Success {
			t.Fatalf("autosquash = %+v, %v", res, err)
		}
		for _, s := range subjectsFrom(t, r, 3) {
			if strings.HasPrefix(s, "fixup!") || strings.HasPrefix(s, "squash!") || strings.HasPrefix(s, "amend!") {
				t.Fatalf("leftover %q", s)
			}
		}
		// git's actual result for squash! "more" followed by amend! "c2 better".
		if got := mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1"); strings.TrimSpace(got) != "c2\n\nmore\n\nc2 better" {
			t.Fatalf("chain message = %q", got)
		}
	}
	if _, err := r.CreateFixupCommit(ctx, hs[1], "bogus", ""); err == nil {
		t.Fatal("expected an error for an unknown kind")
	}
	if _, err := r.CreateFixupCommit(ctx, "-x", "fixup", ""); err == nil {
		t.Fatal("expected an error for an option-like revision")
	}
}

func TestSquashCommitAutosquash(t *testing.T) {
	keepingServer(t)
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	writeFile(t, r, "f2.txt", "2b\n")
	mustGit(t, r, "add", "f2.txt")
	if _, err := r.CreateFixupCommit(ctx, hs[1], "squash", "extra"); err != nil {
		t.Fatal(err)
	}
	if res, err := r.RebaseWith(ctx, RebaseOptions{Upstream: hs[0], Autosquash: true}); err != nil || !res.Success {
		t.Fatalf("autosquash = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1"); strings.TrimSpace(got) != "c2\n\nextra" {
		t.Fatalf("message = %q", got)
	}
}

func TestAmendOlderCommit(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	writeFile(t, r, "f2.txt", "2b\n")
	mustGit(t, r, "add", "f2.txt")
	writeFile(t, r, "f3.txt", "dirty\n")
	res, err := r.AmendCommit(ctx, hs[1])
	if err != nil || !res.Success {
		t.Fatalf("AmendCommit = %+v, %v", res, err)
	}
	if got := subjectsFrom(t, r, 3); strings.Join(got, ",") != "c3,c2,c1" {
		t.Fatalf("subjects = %v", got)
	}
	if got := mustGit(t, r, "rev-list", "--count", "HEAD"); got != "3" {
		t.Fatalf("count = %s", got)
	}
	if got := mustGit(t, r, "show", "HEAD~1:f2.txt"); got != "2b" {
		t.Fatalf("f2.txt = %q", got)
	}
	st := mustStatus(t, r)
	if readFile(t, r, "f3.txt") != "dirty\n" || findChange(st.Unstaged, "f3.txt") == nil || len(st.Staged) != 0 {
		t.Fatalf("f3.txt not preserved as unstaged: %+v", st)
	}

	mustGit(t, r, "add", "f3.txt")
	if res, err := r.AmendCommit(ctx, headHash(t, r)); err != nil || !res.Success {
		t.Fatalf("amend HEAD = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "c3" {
		t.Fatalf("HEAD subject = %q", got)
	}
	if got := mustGit(t, r, "show", "HEAD:f3.txt"); got != "dirty" {
		t.Fatalf("f3.txt = %q", got)
	}

	if _, err := r.AmendCommit(ctx, mustGit(t, r, "rev-parse", "HEAD~1")); err == nil || !strings.Contains(err.Error(), "no staged changes") {
		t.Fatalf("nothing staged: %v", err)
	}

	writeFile(t, r, "f1.txt", "1b\n")
	mustGit(t, r, "add", "f1.txt")
	c1 := mustGit(t, r, "rev-list", "--max-parents=0", "HEAD")
	if res, err := r.AmendCommit(ctx, c1); err != nil || !res.Success {
		t.Fatalf("amend root = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "show", "HEAD~2:f1.txt"); got != "1b" {
		t.Fatalf("f1.txt = %q", got)
	}
}

func TestAmendFixupAlone(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	if !r.Features(ctx).FixupAmend {
		t.Skip("needs git 2.32")
	}
	if _, err := r.CreateFixupCommit(ctx, hs[1], "amend", "c2 better"); err != nil {
		t.Fatal(err)
	}
	if res, err := r.RebaseWith(ctx, RebaseOptions{Upstream: hs[0], Autosquash: true}); err != nil || !res.Success {
		t.Fatalf("autosquash = %+v, %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%B", "HEAD~1"); strings.TrimSpace(got) != "c2 better" {
		t.Fatalf("message = %q", got)
	}
}

func TestAmendKeepsOtherFixups(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	commitFile(t, r, "f4.txt", "4\n", "fixup! c1")
	writeFile(t, r, "f2.txt", "2b\n")
	mustGit(t, r, "add", "f2.txt")
	if res, err := r.AmendCommit(ctx, hs[1]); err != nil || !res.Success {
		t.Fatalf("AmendCommit = %+v, %v", res, err)
	}
	if got := strings.Join(subjectsFrom(t, r, 4), ","); got != "fixup! c1,c3,c2,c1" {
		t.Fatalf("subjects = %s", got)
	}
	if got := mustGit(t, r, "rev-list", "--count", "HEAD"); got != "4" {
		t.Fatalf("count = %s", got)
	}
	if got := mustGit(t, r, "show", "HEAD~2:f2.txt"); got != "2b" {
		t.Fatalf("f2.txt = %q", got)
	}
}

func TestAmendWithoutHelperKeepsStaged(t *testing.T) {
	ctx := context.Background()
	r, hs := linearRepo(t, 3)
	writeFile(t, r, "f2.txt", "2b\n")
	mustGit(t, r, "add", "f2.txt")
	before := headHash(t, r)
	saved := HelperExe
	HelperExe = ""
	defer func() { HelperExe = saved }()
	if _, err := r.AmendCommit(ctx, hs[1]); err == nil {
		t.Fatal("expected an error without the helper")
	}
	if headHash(t, r) != before {
		t.Fatal("HEAD changed")
	}
	if findChange(mustStatus(t, r).Staged, "f2.txt") == nil {
		t.Fatal("f2.txt is no longer staged")
	}
}
