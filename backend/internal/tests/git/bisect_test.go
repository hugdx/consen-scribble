package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// eightCommits creates c1..c8; each writes n = <i> and bug = "ok" for i < 6,
// "bad" from 6. Hashes are returned oldest first.
func eightCommits(t *testing.T) (*Runner, []string) {
	t.Helper()
	r := newTestRepo(t)
	var hs []string
	for i := 1; i <= 8; i++ {
		bug := "ok\n"
		if i >= 6 {
			bug = "bad\n"
		}
		writeFile(t, r, "n", fmt.Sprintf("%d\n", i))
		writeFile(t, r, "bug", bug)
		mustGit(t, r, "add", "n", "bug")
		mustGit(t, r, "commit", "-q", "-m", fmt.Sprintf("c%d", i))
		hs = append(hs, mustGit(t, r, "rev-parse", "HEAD"))
	}
	return r, hs
}

func bisectState(t *testing.T, r *Runner) BisectInfo {
	t.Helper()
	info, err := r.BisectState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func readBug(t *testing.T, r *Runner) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.Dir, "bug"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data)) == "ok"
}

func TestBisectFindsBadCommit(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if err := ignoreOut(r.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[0]}})); err != nil {
		t.Fatal(err)
	}
	info := bisectState(t, r)
	if !info.Active || info.TermBad != "bad" || info.TermGood != "good" || info.Bad != h[7] ||
		len(info.Good) != 1 || info.Good[0] != h[0] || info.Remaining != 3 || info.Steps != 2 ||
		info.Current == h[7] || info.Start != "main" {
		t.Fatalf("state = %+v", info)
	}
	for i := 0; i < 5 && info.FirstBad == ""; i++ {
		verdict := "bad"
		if readBug(t, r) {
			verdict = "good"
		}
		if _, err := r.BisectMark(ctx, "", verdict); err != nil {
			t.Fatal(err)
		}
		info = bisectState(t, r)
	}
	if info.FirstBad != h[5] {
		t.Fatalf("FirstBad = %q, want %q", info.FirstBad, h[5])
	}
	if !strings.Contains(info.Log, "# first bad commit: ["+h[5]) && !strings.Contains(info.Log, "# first 'bad' commit: ["+h[5]) {
		t.Fatalf("log = %q", info.Log)
	}
	if err := r.BisectReset(ctx); err != nil {
		t.Fatal(err)
	}
	if bisectState(t, r).Active {
		t.Fatal("still active after reset")
	}
	if got := mustGit(t, r, "symbolic-ref", "--short", "HEAD"); got != "main" {
		t.Fatalf("HEAD = %q", got)
	}
	if mustStatus(t, r).Bisecting {
		t.Fatal("Status.Bisecting after reset")
	}
}

func ignoreOut(_ string, err error) error { return err }

func TestBisectInactiveState(t *testing.T) {
	r, _ := eightCommits(t)
	info := bisectState(t, r)
	if info.Active || info.Remaining != -1 || info.Steps != -1 || info.Good == nil || info.Skipped == nil || info.Candidates == nil {
		t.Fatalf("inactive state = %+v", info)
	}
}

func TestBisectMarkFromGraph(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if err := ignoreOut(r.BisectStart(ctx, BisectStartOptions{})); err != nil {
		t.Fatal(err)
	}
	info := bisectState(t, r)
	if !info.Active || info.Bad != "" || info.Remaining != -1 {
		t.Fatalf("state = %+v", info)
	}
	if st := mustStatus(t, r); !st.Bisecting || st.State != RepoClean {
		t.Fatalf("status = bisecting %v state %s", st.Bisecting, st.State)
	}
	if _, err := r.BisectMark(ctx, h[7], "bad"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.BisectMark(ctx, h[0], "good"); err != nil {
		t.Fatal(err)
	}
	if info = bisectState(t, r); info.Remaining != 3 || info.Bad != h[7] {
		t.Fatalf("state = %+v", info)
	}
	if _, err := r.BisectMark(ctx, h[3], "skip"); err != nil {
		t.Fatal(err)
	}
	if info = bisectState(t, r); !contains(info.Skipped, h[3]) {
		t.Fatalf("skipped = %v", info.Skipped)
	}
}

func TestBisectOnlySkippedLeft(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if err := ignoreOut(r.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[5]}})); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := r.BisectMark(ctx, "", "skip"); err != nil {
			t.Fatalf("skip %d: %v", i, err)
		}
	}
	info := bisectState(t, r)
	if info.FirstBad != "" || len(info.Candidates) != 2 ||
		!contains(info.Candidates, h[6]) || !contains(info.Candidates, h[7]) {
		t.Fatalf("state = %+v", info)
	}
}

func TestBisectTermsFirstParentWorktree(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	mustGit(t, r, "switch", "-q", "-c", "side", h[2])
	var side []string
	for i := 1; i <= 2; i++ {
		side = append(side, commitFile(t, r, fmt.Sprintf("s%d", i), "x\n", fmt.Sprintf("s%d", i)))
	}
	mustGit(t, r, "switch", "-q", "main")
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "m", "side")
	m := mustGit(t, r, "rev-parse", "HEAD")
	wt := filepath.Join(t.TempDir(), "wt ố")
	mustGit(t, r, "worktree", "add", "-q", "--detach", wt, m)
	w := &Runner{Dir: wt}

	if err := ignoreOut(w.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[0]},
		FirstParent: true, TermBad: "broken", TermGood: "fine"})); err != nil {
		t.Fatal(err)
	}
	info := bisectState(t, w)
	if info.TermBad != "broken" || info.TermGood != "fine" || !info.FirstParent || !info.Active {
		t.Fatalf("state = %+v", info)
	}
	if contains(side, info.Current) {
		t.Fatalf("current %s is a side commit", info.Current)
	}
	if !mustStatus(t, w).Bisecting {
		t.Fatal("worktree Status.Bisecting false")
	}
	if bisectState(t, r).Active || mustStatus(t, r).Bisecting {
		t.Fatal("bisect leaked into the main worktree")
	}
	for i := 0; i < 8 && info.FirstBad == ""; i++ {
		verdict := "bad" // maps to "broken"
		if readBug(t, w) {
			verdict = "good" // maps to "fine"
		}
		if _, err := w.BisectMark(ctx, "", verdict); err != nil {
			t.Fatal(err)
		}
		info = bisectState(t, w)
	}
	if info.FirstBad == "" {
		t.Fatalf("no first broken commit found: %+v", info)
	}
	if contains(side, info.FirstBad) {
		t.Fatalf("FirstBad %s is a side commit", info.FirstBad)
	}
	if !strings.Contains(info.Log, "# first broken commit: [") && !strings.Contains(info.Log, "# first 'broken' commit: [") {
		t.Fatalf("log = %q", info.Log)
	}
	if err := w.BisectReset(ctx); err != nil {
		t.Fatal(err)
	}
	if bisectState(t, w).Active {
		t.Fatal("still active")
	}
}

func TestBisectStartGuards(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if _, err := r.BisectMark(ctx, "", "good"); !errors.Is(err, ErrNotBisecting) {
		t.Fatalf("mark while not bisecting = %v", err)
	}
	if err := r.BisectReset(ctx); !errors.Is(err, ErrNotBisecting) {
		t.Fatalf("reset while not bisecting = %v", err)
	}
	if _, err := r.BisectStart(ctx, BisectStartOptions{Good: []string{h[0]}}); err == nil ||
		err.Error() != "a bad commit is needed before good commits" {
		t.Fatalf("good without bad = %v", err)
	}
	if bisectState(t, r).Active {
		t.Fatal("failed start left a bisect")
	}
	if _, err := r.BisectStart(ctx, BisectStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.BisectStart(ctx, BisectStartOptions{}); err == nil ||
		err.Error() != "a bisect is already in progress; reset it first" {
		t.Fatalf("second start = %v", err)
	}
	if _, err := r.BisectMark(ctx, "", "maybe"); err == nil || err.Error() != `unknown bisect verdict "maybe"` {
		t.Fatalf("unknown verdict = %v", err)
	}
	if _, err := r.BisectMark(ctx, "-x", "bad"); err == nil {
		t.Fatal("a revision starting with - was accepted")
	}

	c := setupConflict(t)
	res, err := c.Merge(ctx, MergeOptions{Branch: "feature"})
	if err != nil || res.Success || !res.InProgress {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	if _, err := c.BisectStart(ctx, BisectStartOptions{}); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("start during merge = %v", err)
	}
	if mustStatus(t, c).Bisecting {
		t.Fatal("bisect started during a merge")
	}
}

func TestBisectMarkBadRevAfterResult(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if _, err := r.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[5]}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := r.BisectMark(ctx, "", "skip"); err != nil {
			t.Fatal(err)
		}
	}
	if info := bisectState(t, r); len(info.Candidates) == 0 {
		t.Fatalf("no candidates: %+v", info)
	}
	if _, err := r.BisectMark(ctx, "nosuchrev", "bad"); err == nil {
		t.Fatal("bad revision accepted after only-skipped-left")
	} else if !strings.Contains(err.Error(), "nosuchrev") && !strings.Contains(err.Error(), "Bad rev input") {
		t.Fatalf("error does not name the bad revision: %v", err)
	}
	if err := r.BisectReset(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := r.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[0]}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5 && bisectState(t, r).FirstBad == ""; i++ {
		verdict := "bad"
		if readBug(t, r) {
			verdict = "good"
		}
		if _, err := r.BisectMark(ctx, "", verdict); err != nil {
			t.Fatal(err)
		}
	}
	if bisectState(t, r).FirstBad == "" {
		t.Fatal("no first bad commit")
	}
	if _, err := r.BisectMark(ctx, "nosuchrev", "bad"); err == nil {
		t.Fatal("bad revision accepted after FirstBad")
	}
}

// Git 2.55 quotes the term in BISECT_LOG: "# first 'bad' commit: [...]".
// Older versions write it bare; both must give FirstBad.
func TestBisectFirstBadQuotedTerm(t *testing.T) {
	ctx := context.Background()
	r, h := eightCommits(t)
	if err := ignoreOut(r.BisectStart(ctx, BisectStartOptions{Bad: "HEAD", Good: []string{h[0]}})); err != nil {
		t.Fatal(err)
	}
	info := bisectState(t, r)
	for i := 0; i < 5 && info.FirstBad == ""; i++ {
		verdict := "bad"
		if readBug(t, r) {
			verdict = "good"
		}
		if _, err := r.BisectMark(ctx, "", verdict); err != nil {
			t.Fatal(err)
		}
		info = bisectState(t, r)
	}
	logPath := filepath.Join(r.Dir, ".git", "BISECT_LOG")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	quoted := strings.ReplaceAll(string(data), "# first bad commit: [", "# first 'bad' commit: [")
	if !strings.Contains(quoted, "# first 'bad' commit: ["+h[5]) {
		t.Fatalf("log has no result line to quote: %q", data)
	}
	if err := os.WriteFile(logPath, []byte(quoted), 0o644); err != nil {
		t.Fatal(err)
	}
	if fb := bisectState(t, r).FirstBad; fb != h[5] {
		t.Fatalf("FirstBad = %q, want %q", fb, h[5])
	}
}
