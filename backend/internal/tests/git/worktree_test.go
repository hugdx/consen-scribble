package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func findChange(list []FileChange, path string) *FileChange {
	for i := range list {
		if list[i].Path == path {
			return &list[i]
		}
	}
	return nil
}

func mustStatus(t *testing.T, r *Runner) Status {
	t.Helper()
	st, err := r.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStatusInitialRepo(t *testing.T) {
	r := newTestRepo(t)
	st := mustStatus(t, r)
	if st.Branch != "main" || st.HeadHash != "" || st.Staged == nil || st.Unstaged == nil || st.Conflicts == nil {
		t.Fatalf("unexpected %+v", st)
	}
	writeFile(t, r, "a.txt", "x\n")
	st = mustStatus(t, r)
	if c := findChange(st.Unstaged, "a.txt"); c == nil || c.State != StateUntracked {
		t.Fatalf("want untracked, got %+v", st.Unstaged)
	}
	ctx := context.Background()
	if err := r.Stage(ctx, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	st = mustStatus(t, r)
	if c := findChange(st.Staged, "a.txt"); c == nil || c.State != StateAdded || c.Added != 1 {
		t.Fatalf("want added, got %+v", st.Staged)
	}
	d, err := r.WorkingDiff(ctx, "a.txt", true)
	if err != nil || len(d.Hunks) != 1 {
		t.Fatalf("staged diff in unborn repo: %v %+v", err, d)
	}
	if err := r.Unstage(ctx, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if st = mustStatus(t, r); len(st.Staged) != 0 {
		t.Fatalf("still staged: %+v", st.Staged)
	}
	_ = r.StageAll(ctx)
	if err := r.UnstageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if st = mustStatus(t, r); len(st.Staged) != 0 || len(st.Unstaged) != 1 {
		t.Fatalf("after unstage all: %+v", st)
	}
}

func TestStatusStatesAndUnicode(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "mod.txt", "1\n2\n", "c1")
	commitFile(t, r, "del.txt", "d\n", "c2")
	commitFile(t, r, "old name.txt", "line one\nline two\nline three\nline four\n", "c3")
	commitFile(t, r, "bin.dat", "a\x00b", "c4")

	writeFile(t, r, "mod.txt", "1\n2\n3\n")
	if err := os.Remove(filepath.Join(r.Dir, "del.txt")); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "mv", "old name.txt", "tên mới.txt")
	writeFile(t, r, "ünï/cödé.txt", "new\n")
	writeFile(t, r, "bin.dat", "a\x00c\x00")
	mustGit(t, r, "add", "bin.dat")
	writeFile(t, r, "newstaged.txt", "n\n")
	mustGit(t, r, "add", "newstaged.txt")

	st := mustStatus(t, r)
	if c := findChange(st.Unstaged, "mod.txt"); c == nil || c.State != StateModified || c.Added != 1 || c.Deleted != 0 {
		t.Errorf("mod: %+v", c)
	}
	if c := findChange(st.Unstaged, "del.txt"); c == nil || c.State != StateDeleted {
		t.Errorf("del: %+v", c)
	}
	if c := findChange(st.Staged, "tên mới.txt"); c == nil || c.State != StateRenamed || c.OldPath != "old name.txt" {
		t.Errorf("rename: %+v", st.Staged)
	}
	if c := findChange(st.Unstaged, "ünï/cödé.txt"); c == nil || c.State != StateUntracked {
		t.Errorf("unicode untracked: %+v", st.Unstaged)
	}
	if c := findChange(st.Staged, "bin.dat"); c == nil || !c.Binary || c.Added != -1 {
		t.Errorf("binary: %+v", c)
	}
	if c := findChange(st.Staged, "newstaged.txt"); c == nil || c.State != StateAdded {
		t.Errorf("added: %+v", c)
	}
	if st.HeadHash == "" {
		t.Error("no head hash")
	}
	d, err := r.WorkingDiff(ctx, "ünï/cödé.txt", false)
	if err != nil || d.State != StateUntracked || d.Path != "ünï/cödé.txt" || len(d.Hunks) != 1 || len(d.Hunks[0].Lines) != 1 {
		t.Errorf("untracked diff: %v %+v", err, d)
	}
}

func TestStatusConflict(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "base\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "other")
	commitFile(t, r, "f.txt", "other\n", "other")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "f.txt", "main\n", "main")
	_, _ = r.Run(context.Background(), nil, "merge", "other") // conflicts: non-zero
	st := mustStatus(t, r)
	if len(st.Conflicts) != 1 || st.Conflicts[0].Path != "f.txt" || st.Conflicts[0].State != StateConflicted {
		t.Fatalf("conflicts: %+v", st)
	}
	if st.State != RepoMerging {
		t.Errorf("state %v", st.State)
	}
}

func TestStageDiscard(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "1\n", "c1")
	writeFile(t, r, "a.txt", "1\n2\n")
	// '[' is a pathspec glob char that, unlike '*', is valid in Windows file names.
	writeFile(t, r, "dir/new[x].txt", "u\n") // glob char must be literal
	writeFile(t, r, "dir/other.txt", "u\n")

	if err := r.Discard(ctx, []string{"a.txt", "dir/new[x].txt"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "1\n" {
		t.Errorf("a.txt = %q", b)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "dir", "new[x].txt")); !os.IsNotExist(err) {
		t.Error("untracked file not removed")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "dir", "other.txt")); err != nil {
		t.Error("other.txt wrongly removed")
	}
	if err := r.Discard(ctx, []string{"../outside"}); err == nil {
		// path is not untracked so git restore errors; either way must not succeed silently
		t.Error("expected error for outside path")
	}
	// staged-new file with unstaged edit: discard keeps the staged version
	writeFile(t, r, "s.txt", "v1\n")
	mustGit(t, r, "add", "s.txt")
	writeFile(t, r, "s.txt", "v2\n")
	if err := r.Discard(ctx, []string{"s.txt"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "s.txt")); string(b) != "v1\n" {
		t.Errorf("s.txt = %q", b)
	}
	// many paths
	var many []string
	for i := 0; i < 300; i++ {
		p := "many/f" + strings.Repeat("x", 20) + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".txt"
		writeFile(t, r, p, "x\n")
		many = append(many, p)
	}
	if err := r.Stage(ctx, many); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); len(st.Staged) != 301 { // + s.txt
		t.Errorf("staged %d", len(st.Staged))
	}
}

const twoHunks = "a1\na2\na3\na4\na5\na6\na7\na8\na9\na10\na11\na12\na13\na14\na15\na16\na17\na18\na19\na20\n"

func hunkPatch(fd FileDiff, i int) string {
	idx := strings.Index(fd.Raw, "\n@@")
	header := fd.Raw[:idx+1]
	h := fd.Hunks[i]
	var b strings.Builder
	b.WriteString(header + h.Header + "\n")
	for _, l := range h.Lines {
		switch l.Kind {
		case LineAdd:
			b.WriteString("+" + l.Text + "\n")
		case LineDelete:
			b.WriteString("-" + l.Text + "\n")
		case LineContext:
			b.WriteString(" " + l.Text + "\n")
		default:
			b.WriteString(l.Text + "\n")
		}
	}
	return b.String()
}

func TestApplyPatchHunkRoundTrip(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "f.txt", twoHunks, "c1")
	mod := strings.Replace(twoHunks, "a2\n", "A2\n", 1)
	mod = strings.Replace(mod, "a19\n", "A19\n", 1)
	writeFile(t, r, "f.txt", mod)

	fd, err := r.WorkingDiff(ctx, "f.txt", false)
	if err != nil || len(fd.Hunks) != 2 {
		t.Fatalf("hunks: %v %d", err, len(fd.Hunks))
	}
	if err := r.ApplyPatch(ctx, hunkPatch(fd, 0), true, false); err != nil {
		t.Fatal(err)
	}
	staged, _ := r.WorkingDiff(ctx, "f.txt", true)
	unstaged, _ := r.WorkingDiff(ctx, "f.txt", false)
	if len(staged.Hunks) != 1 || len(unstaged.Hunks) != 1 || staged.Hunks[0].Lines[1].Text != "a2" && !strings.Contains(staged.Raw, "+A2") {
		t.Fatalf("staged=%s\nunstaged=%s", staged.Raw, unstaged.Raw)
	}
	if !strings.Contains(unstaged.Raw, "+A19") || strings.Contains(unstaged.Raw, "+A2\n") {
		t.Fatalf("unstaged: %s", unstaged.Raw)
	}
	// unstage it again (reverse on index)
	if err := r.ApplyPatch(ctx, hunkPatch(staged, 0), true, true); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); len(st.Staged) != 0 {
		t.Fatalf("still staged: %+v", st.Staged)
	}
	// discard hunk 2 from worktree
	fd, _ = r.WorkingDiff(ctx, "f.txt", false)
	if err := r.ApplyPatch(ctx, hunkPatch(fd, 1), false, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(r.Dir, "f.txt"))
	if !strings.Contains(string(b), "A2\n") || strings.Contains(string(b), "A19") {
		t.Errorf("worktree = %q", b)
	}
}

func TestCommitAndAmend(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	if _, err := r.Commit(ctx, CommitOptions{Message: "  \n"}); err == nil {
		t.Error("empty message accepted")
	}
	if m, err := r.LastCommitMessage(ctx); err != nil || m != "" {
		t.Errorf("unborn msg %q %v", m, err)
	}
	writeFile(t, r, "a.txt", "1\n")
	_ = r.StageAll(ctx)
	msg := "Tiêu đề ✓\n\n#123 body line\nsecond"
	h1, err := r.Commit(ctx, CommitOptions{Message: msg, SignOff: true})
	if err != nil || len(h1) != 40 {
		t.Fatalf("commit: %q %v", h1, err)
	}
	got, _ := r.LastCommitMessage(ctx)
	if !strings.HasPrefix(got, msg) || !strings.Contains(got, "Signed-off-by: Test User") {
		t.Errorf("message %q", got)
	}
	h2, err := r.Commit(ctx, CommitOptions{Message: "amended", Amend: true})
	if err != nil || h2 == h1 {
		t.Fatalf("amend: %q %v", h2, err)
	}
	if n := mustGit(t, r, "rev-list", "--count", "HEAD"); n != "1" {
		t.Errorf("commit count %s", n)
	}
	if st := mustStatus(t, r); st.HeadHash != h2 {
		t.Error("head hash mismatch")
	}
}
