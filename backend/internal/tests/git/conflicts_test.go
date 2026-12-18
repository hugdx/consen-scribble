package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// conflictRepo makes a merge of "feature" into main stop with three kinds of
// conflict: both modified (both.txt), deleted locally / modified remotely
// (delLocal.txt) and modified locally / deleted remotely (delRemote.txt).
func conflictRepo(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	writeFile(t, r, "both.txt", "base\n")
	writeFile(t, r, "delLocal.txt", "base\n")
	writeFile(t, r, "delRemote.txt", "base\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "base")
	mustGit(t, r, "checkout", "-q", "-b", "feature")
	writeFile(t, r, "both.txt", "theirs\n")
	writeFile(t, r, "delLocal.txt", "theirs\n")
	mustGit(t, r, "rm", "-q", "delRemote.txt")
	mustGit(t, r, "commit", "-q", "-am", "feature")
	mustGit(t, r, "checkout", "-q", "main")
	writeFile(t, r, "both.txt", "ours\n")
	writeFile(t, r, "delRemote.txt", "ours\n")
	mustGit(t, r, "rm", "-q", "delLocal.txt")
	mustGit(t, r, "commit", "-q", "-am", "main")

	res, err := r.Merge(context.Background(), MergeOptions{Branch: "feature"})
	if err != nil || res.Success || len(res.Conflicts) != 3 {
		t.Fatalf("merge: %v %+v", err, res)
	}
	return r
}

func TestConflictsList(t *testing.T) {
	r := conflictRepo(t)
	cs, err := r.Conflicts(context.Background())
	if err != nil || len(cs) != 3 {
		t.Fatalf("%v %+v", err, cs)
	}
	got := map[string]Conflict{}
	for _, c := range cs {
		got[c.Path] = c
	}
	if c := got["both.txt"]; !c.Base.Exists || !c.Local.Exists || !c.Remote.Exists || len(c.Local.Hash) < 40 {
		t.Fatalf("both: %+v", c)
	}
	if c := got["delLocal.txt"]; !c.Base.Exists || c.Local.Exists || !c.Remote.Exists {
		t.Fatalf("delLocal: %+v", c)
	}
	if c := got["delRemote.txt"]; !c.Base.Exists || !c.Local.Exists || c.Remote.Exists {
		t.Fatalf("delRemote: %+v", c)
	}
}

func TestResolveConflictsWith(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)

	if err := r.ResolveConflictsWith(ctx, []string{"both.txt"}, "remote"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "both.txt"); got != "theirs\n" {
		t.Fatalf("both = %q", got)
	}
	// Choosing the side that deleted the file deletes it.
	if err := r.ResolveConflictsWith(ctx, []string{"delLocal.txt"}, "local"); err != nil {
		t.Fatal(err)
	}
	if exists(r, "delLocal.txt") {
		t.Fatal("delLocal.txt kept")
	}
	if err := r.ResolveConflictsWith(ctx, []string{"delRemote.txt"}, "local"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "delRemote.txt"); got != "ours\n" {
		t.Fatalf("delRemote = %q", got)
	}
	if cs, _ := r.Conflicts(ctx); len(cs) != 0 {
		t.Fatalf("conflicts left: %+v", cs)
	}
	if res, err := r.ContinueOperation(ctx); err != nil || !res.Success {
		t.Fatalf("continue: %v %+v", err, res)
	}
	if st, _ := r.RepoState(ctx); st != RepoClean {
		t.Fatalf("state %s", st)
	}
}

func TestResolveBaseAndMarkResolved(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	if err := r.ResolveConflictsWith(ctx, []string{"both.txt"}, "base"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "both.txt"); got != "base\n" {
		t.Fatalf("both = %q", got)
	}
	if err := r.ResolveConflictsWith(ctx, []string{"both.txt"}, "base"); err == nil {
		t.Fatal("resolved path accepted twice")
	}
	// Mark resolved stages the working tree as is, deletions included.
	writeFile(t, r, "delRemote.txt", "hand merged\n")
	if err := r.MarkResolved(ctx, []string{"delRemote.txt", "delLocal.txt"}); err != nil {
		t.Fatal(err)
	}
	if cs, _ := r.Conflicts(ctx); len(cs) != 0 {
		t.Fatalf("conflicts left: %+v", cs)
	}
	if st := mustGit(t, r, "diff", "--cached", "--name-status", "HEAD"); !strings.Contains(st, "M\tdelRemote.txt") {
		t.Fatalf("staged: %q", st)
	}
}

func TestSaveConflictSide(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	dir := t.TempDir()
	for side, want := range map[string]string{"base": "base\n", "local": "ours\n", "remote": "theirs\n"} {
		dest := filepath.Join(dir, side)
		if err := r.SaveConflictSide(ctx, "both.txt", side, dest); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(dest); string(data) != want {
			t.Fatalf("%s = %q", side, data)
		}
	}
	if err := r.SaveConflictSide(ctx, "delLocal.txt", "local", filepath.Join(dir, "x")); err == nil {
		t.Fatal("missing side saved")
	}
}

func TestConflictFileText(t *testing.T) {
	r := conflictRepo(t)
	cf, err := r.ConflictFileText(filepath.Join(r.Dir, "both.txt"), "both.txt")
	if err != nil || !cf.Exists || !strings.Contains(cf.Text, "<<<<<<<") || !strings.Contains(cf.Text, ">>>>>>> feature") {
		t.Fatalf("%v %+v", err, cf)
	}
	// Deleted locally, modified remotely: git leaves the remote version in place.
	cf, err = r.ConflictFileText(filepath.Join(r.Dir, "delLocal.txt"), "delLocal.txt")
	if err != nil || !cf.Exists || cf.Text != "theirs\n" {
		t.Fatalf("%v %+v", err, cf)
	}
	cf, err = r.ConflictFileText(filepath.Join(r.Dir, "gone.txt"), "gone.txt")
	if err != nil || cf.Exists {
		t.Fatalf("%v %+v", err, cf)
	}
}

func TestRunMergeTool(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	if err := r.RunMergeTool(ctx, []string{"both.txt"}); err == nil || !strings.Contains(err.Error(), "no mergetool") {
		t.Fatalf("expected no-mergetool error, got %v", err)
	}
	// A fake tool that takes the remote side and reports success.
	mustGit(t, r, "config", "merge.tool", "fake")
	mustGit(t, r, "config", "mergetool.fake.cmd", `cp "$REMOTE" "$MERGED"`)
	mustGit(t, r, "config", "mergetool.fake.trustExitCode", "true")
	mustGit(t, r, "config", "mergetool.keepBackup", "false")
	if r.MergeToolName(ctx) != "fake" {
		t.Fatal("tool name")
	}
	if err := r.RunMergeTool(ctx, []string{"both.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "both.txt"); got != "theirs\n" {
		t.Fatalf("both = %q", got)
	}
	cs, _ := r.Conflicts(ctx)
	for _, c := range cs {
		if c.Path == "both.txt" {
			t.Fatal("both.txt still conflicted")
		}
	}
}

func TestMergeOptions(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "f")
	commitFile(t, r, "b.txt", "b\n", "feature one")
	commitFile(t, r, "c.txt", "c\n", "feature two")
	mustGit(t, r, "checkout", "-q", "main")

	// --no-commit stops with the merge staged; --log adds the shortlog.
	res, err := r.Merge(ctx, MergeOptions{Branch: "f", NoFF: true, NoCommit: true})
	if err != nil || !res.Success {
		t.Fatalf("%v %+v", err, res)
	}
	if st, _ := r.RepoState(ctx); st != RepoMerging {
		t.Fatalf("state %s", st)
	}
	mustGit(t, r, "merge", "--abort")
	res, err = r.Merge(ctx, MergeOptions{Branch: "f", NoFF: true, Log: 5, Strategy: "ort"})
	if err != nil || !res.Success {
		t.Fatalf("%v %+v", err, res)
	}
	if msg := mustGit(t, r, "log", "-1", "--format=%B"); !strings.Contains(msg, "feature one") || !strings.Contains(msg, "feature two") {
		t.Fatalf("message without log: %q", msg)
	}
	if _, err := r.Merge(ctx, MergeOptions{Branch: "f", Strategy: "bogus"}); err == nil {
		t.Fatal("bad strategy accepted")
	}
	if _, err := r.Merge(ctx, MergeOptions{Branch: "--help"}); err == nil {
		t.Fatal("option-like branch accepted")
	}

	// Unrelated histories need the flag.
	mustGit(t, r, "checkout", "-q", "--orphan", "other")
	mustGit(t, r, "rm", "-rq", "--cached", ".")
	commitFile(t, r, "z.txt", "z\n", "unrelated")
	mustGit(t, r, "checkout", "-q", "-f", "main")
	if _, err := r.Merge(ctx, MergeOptions{Branch: "other"}); err == nil {
		t.Fatal("unrelated merge without flag succeeded")
	}
	if res, err := r.Merge(ctx, MergeOptions{Branch: "other", AllowUnrelated: true}); err != nil || !res.Success {
		t.Fatalf("%v %+v", err, res)
	}
}

// A conflicted path that is a symlink (to ~/.ssh/id_rsa, say) must not show
// the target's content as the file's text: saving the merge result would
// copy it into the repository.
func TestConflictFileTextDoesNotFollowSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	r := oneCommit(t)
	secret := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(secret, []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(r.Dir, "key")
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	cf, err := r.ConflictFileText(link, "key")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cf.Text, "PRIVATE") || !cf.Binary || !cf.Exists {
		t.Errorf("cf = %+v, want a non-text entry", cf)
	}
}
