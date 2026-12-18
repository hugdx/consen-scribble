package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bgPair returns a bare remote and two clones with one commit on main.
func bgPair(t *testing.T) (bare string, a, b *Runner) {
	t.Helper()
	bare = newBare(t)
	a = cloneOf(t, bare)
	commitFile(t, a, "f.txt", "base\n", "base")
	mustGit(t, a, "push", "-q", "origin", "main")
	b = cloneOf(t, bare)
	return bare, a, b
}

func revParse(t *testing.T, r *Runner, rev string) string {
	t.Helper()
	out, err := r.RunString(context.Background(), "rev-parse", "--verify", "-q", rev)
	if err != nil {
		return ""
	}
	return out
}

func TestBackgroundFetchUpdatesRemoteRefs(t *testing.T) {
	_, a, b := bgPair(t)
	ctx := context.Background()
	commitFile(t, a, "g.txt", "x\n", "second")
	mustGit(t, a, "push", "-q", "origin", "main")

	changed, err := b.BackgroundFetch(ctx, true)
	if err != nil || !changed {
		t.Fatalf("BackgroundFetch = %v, %v", changed, err)
	}
	if got, want := revParse(t, b, "origin/main"), revParse(t, a, "HEAD"); got != want {
		t.Fatalf("origin/main = %s, want %s", got, want)
	}
	fh, _ := b.RunString(ctx, "rev-parse", "--git-path", "FETCH_HEAD")
	if !filepath.IsAbs(fh) {
		fh = filepath.Join(b.Dir, fh)
	}
	if _, err := os.Stat(fh); err == nil {
		t.Fatal("FETCH_HEAD was written")
	}
	changed, err = b.BackgroundFetch(ctx, true)
	if err != nil || changed {
		t.Fatalf("second BackgroundFetch = %v, %v; want unchanged", changed, err)
	}
}

func TestBackgroundFetchPrunes(t *testing.T) {
	_, a, b := bgPair(t)
	ctx := context.Background()
	mustGit(t, a, "push", "-q", "origin", "main:side")
	if _, err := b.BackgroundFetch(ctx, true); err != nil {
		t.Fatal(err)
	}
	if revParse(t, b, "origin/side") == "" {
		t.Fatal("origin/side not fetched")
	}
	mustGit(t, a, "push", "-q", "origin", "--delete", "side")
	changed, err := b.BackgroundFetch(ctx, true)
	if err != nil || !changed {
		t.Fatalf("prune fetch = %v, %v", changed, err)
	}
	if revParse(t, b, "origin/side") != "" {
		t.Fatal("origin/side survived --prune")
	}
}

func TestBackgroundFetchKeepsShallow(t *testing.T) {
	bare, a, _ := bgPair(t)
	commitFile(t, a, "g.txt", "x\n", "second")
	mustGit(t, a, "push", "-q", "origin", "main")
	dir := filepath.Join(t.TempDir(), "shallow")
	if err := (&Runner{}).Clone(context.Background(), CloneOptions{URL: fileURL(bare), Directory: dir, Depth: 1}, nil); err != nil {
		t.Fatal(err)
	}
	s := &Runner{Dir: dir}
	commitFile(t, a, "h.txt", "y\n", "third")
	mustGit(t, a, "push", "-q", "origin", "main")
	if _, err := s.BackgroundFetch(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.IsShallow(context.Background()); err != nil || !ok {
		t.Fatalf("IsShallow = %v, %v", ok, err)
	}
}

// Review focus: a background fetch never runs while an operation is in progress.
func TestBackgroundFetchSkipsDuringOperation(t *testing.T) {
	_, a, b := bgPair(t)
	ctx := context.Background()
	mustGit(t, b, "switch", "-q", "-c", "feature")
	commitFile(t, b, "f.txt", "feature\n", "feature change")
	mustGit(t, b, "switch", "-q", "main")
	commitFile(t, b, "f.txt", "main\n", "main change")
	if res, err := b.Merge(ctx, MergeOptions{Branch: "feature"}); err != nil || res.Success {
		t.Fatalf("Merge = %+v, %v; want a conflict stop", res, err)
	}
	before := revParse(t, b, "origin/main")
	commitFile(t, a, "g.txt", "x\n", "second")
	mustGit(t, a, "push", "-q", "origin", "main")

	changed, err := b.BackgroundFetch(ctx, false)
	if err != ErrOperationInProgress || changed {
		t.Fatalf("BackgroundFetch = %v, %v; want ErrOperationInProgress", changed, err)
	}
	if got := revParse(t, b, "origin/main"); got != before {
		t.Fatalf("origin/main moved to %s during the merge", got)
	}
}

// Review focus: a background fetch never runs while git am is stopped.
func TestBackgroundFetchSkipsDuringAm(t *testing.T) {
	b, _ := amStopped(t)
	mustGit(t, b, "remote", "add", "origin", newBare(t))
	changed, err := b.BackgroundFetch(context.Background(), false)
	if err != ErrOperationInProgress || changed {
		t.Fatalf("BackgroundFetch = %v, %v; want ErrOperationInProgress", changed, err)
	}
}

// Review focus: the quiet askpass and GCM_INTERACTIVE=never are used only for
// commands run WithoutPrompts.
func TestBackgroundFetchNoPromptEnv(t *testing.T) {
	r := newTestRepo(t)
	oldLoud, oldQuiet := AskpassEnv, AskpassQuietEnv
	t.Cleanup(func() { AskpassEnv, AskpassQuietEnv = oldLoud, oldQuiet })
	AskpassEnv = func(string) ([]string, func()) { return []string{"CONSEN_TEST_PROMPT=loud"}, func() {} }
	AskpassQuietEnv = func(string) ([]string, func()) { return []string{"CONSEN_TEST_PROMPT=quiet"}, func() {} }
	bctx := context.Background()

	out, err := r.RunString(WithoutPrompts(bctx), "-c", "alias.envdump=!env", "envdump")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "CONSEN_TEST_PROMPT=quiet") || !strings.Contains(out, "GCM_INTERACTIVE=never") || strings.Contains(out, "=loud") {
		t.Fatalf("quiet env wrong:\n%s", out)
	}
	out, err = r.RunString(bctx, "-c", "alias.envdump=!env", "envdump")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "CONSEN_TEST_PROMPT=loud") || strings.Contains(out, "GCM_INTERACTIVE=never") {
		t.Fatalf("normal env wrong:\n%s", out)
	}
}

// Without a quiet hook, WithoutPrompts must not fall back to the loud one.
func TestWithoutPromptsNeverUsesLoudAskpass(t *testing.T) {
	r := newTestRepo(t)
	oldLoud, oldQuiet := AskpassEnv, AskpassQuietEnv
	t.Cleanup(func() { AskpassEnv, AskpassQuietEnv = oldLoud, oldQuiet })
	AskpassEnv = func(string) ([]string, func()) { return []string{"CONSEN_TEST_PROMPT=loud"}, func() {} }
	AskpassQuietEnv = nil
	out, err := r.RunString(WithoutPrompts(context.Background()), "-c", "alias.envdump=!env", "envdump")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "CONSEN_TEST_PROMPT") {
		t.Fatalf("loud askpass leaked into a quiet command:\n%s", out)
	}
}

func TestQuietAskpassAvailable(t *testing.T) {
	old := AskpassQuietEnv
	t.Cleanup(func() { AskpassQuietEnv = old })
	AskpassQuietEnv = nil
	if QuietAskpassAvailable() {
		t.Fatal("available with a nil hook")
	}
	AskpassQuietEnv = func(string) ([]string, func()) { return nil, func() {} }
	if !QuietAskpassAvailable() {
		t.Fatal("unavailable with a hook")
	}
}

func TestBackgroundFetchReport(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name   string
		ctxErr error
		err    error
		report bool
		msg    string
	}{
		{"success", nil, nil, true, ""},
		{"failure", nil, boom, true, "boom"},
		{"timeout", context.DeadlineExceeded, ErrCancelled, true, "background fetch timed out"},
		{"cancelled by the app", context.Canceled, ErrCancelled, false, ""},
		{"operation in progress", nil, ErrOperationInProgress, false, ""},
	}
	for _, c := range cases {
		report, msg := BackgroundFetchReport(c.ctxErr, c.err)
		if report != c.report || msg != c.msg {
			t.Errorf("%s: got %v %q, want %v %q", c.name, report, msg, c.report, c.msg)
		}
	}
}

// A fetch that fails for one remote still reports refs that moved for another.
func TestBackgroundFetchPartialFailureReportsChange(t *testing.T) {
	_, a, b := bgPair(t)
	ctx := context.Background()
	mustGit(t, b, "remote", "add", "dead", filepath.Join(t.TempDir(), "missing.git"))
	commitFile(t, a, "g.txt", "x\n", "second")
	mustGit(t, a, "push", "-q", "origin", "main")
	changed, err := b.BackgroundFetch(ctx, false)
	if err == nil {
		t.Fatal("want an error from the missing remote")
	}
	if !changed {
		t.Fatal("changed = false although origin/main moved")
	}
}

func TestBackgroundFetchRunsDuringBisect(t *testing.T) {
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "one")
	commitFile(t, a, "f.txt", "2\n", "two")
	mustGit(t, a, "push", "-q", "origin", "main")
	if _, err := a.BisectStart(context.Background(), BisectStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BackgroundFetch(context.Background(), false); err != nil {
		t.Fatalf("BackgroundFetch during bisect = %v", err)
	}
}
