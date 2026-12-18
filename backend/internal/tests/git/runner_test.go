package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunAndError(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "a.txt", "hello\n", "first")
	if len(h) != 40 {
		t.Fatalf("bad hash %q", h)
	}
	_, err := r.Run(context.Background(), nil, "rev-parse", "does-not-exist")
	var ge *Error
	if !errors.As(err, &ge) || ge.ExitCode == 0 || ge.Stderr == "" {
		t.Fatalf("want *Error with stderr, got %#v", err)
	}
}

func TestRunStreamSplitsCR(t *testing.T) {
	var lines []string
	sc := []byte("a\rb\r\nc\nd")
	for len(sc) > 0 {
		adv, tok, _ := ScanLinesCR(sc, true)
		lines = append(lines, string(tok))
		sc = sc[adv:]
	}
	if strings.Join(lines, ",") != "a,b,c,d" {
		t.Fatalf("got %v", lines)
	}
}

func TestRunStreamLongLine(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "init")
	mustGit(t, r, "config", "alias.long", `!head -c 204800 /dev/zero | tr '\\0' x; echo; echo END`)
	var lines []string
	if err := r.RunStream(context.Background(), func(l string) { lines = append(lines, l) }, "long"); err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 || lines[len(lines)-1] != "END" {
		t.Fatalf("last line missing, got %d lines", len(lines))
	}
	total := 0
	for _, l := range lines[:len(lines)-1] {
		total += len(l)
	}
	if total != 204800 {
		t.Fatalf("long line lost bytes: %d", total)
	}
}

func TestRunStreamCancelKillsChildren(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "init")
	// An alias that spawns a long-running grandchild holding stdout open.
	mustGit(t, r, "config", "alias.hang", "!sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.RunStream(ctx, nil, "hang") }()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunStream did not return after cancel")
	}
}

func TestAskpassEnvHook(t *testing.T) {
	r := newTestRepo(t) // before the hook: repo setup runs git too
	var releases int32
	var gotOp string
	old := AskpassEnv
	AskpassEnv = func(opID string) ([]string, func()) {
		gotOp = opID
		return []string{"ASKPASS_PROBE=yes"}, func() { atomic.AddInt32(&releases, 1) }
	}
	t.Cleanup(func() { AskpassEnv = old })

	ctx := WithOpID(context.Background(), "op7")
	out, err := r.RunString(ctx, "-c", "alias.pe=!printenv ASKPASS_PROBE", "pe")
	if err != nil || out != "yes" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if gotOp != "op7" || atomic.LoadInt32(&releases) != 1 {
		t.Fatalf("opID=%q releases=%d", gotOp, releases)
	}
	var lines []string
	err = r.RunStream(ctx, func(l string) { lines = append(lines, l) }, "-c", "alias.pe=!printenv ASKPASS_PROBE", "pe")
	if err != nil || len(lines) != 1 || lines[0] != "yes" {
		t.Fatalf("lines=%v err=%v", lines, err)
	}
	if atomic.LoadInt32(&releases) != 2 {
		t.Fatalf("releases=%d, want 2", releases)
	}
}

// Read-only commands never authenticate, so they do not get the askpass
// channel: hooks, filters and fsmonitor they run cannot use it to ask for
// (or replay) a passphrase. Network and unknown commands still get it.
func TestAskpassEnvOnlyWhereNeeded(t *testing.T) {
	r := oneCommit(t)
	var calls int32
	old := AskpassEnv
	AskpassEnv = func(string) ([]string, func()) {
		atomic.AddInt32(&calls, 1)
		return []string{"ASKPASS_PROBE=yes"}, func() {}
	}
	t.Cleanup(func() { AskpassEnv = old })
	ctx := context.Background()

	for _, args := range [][]string{
		{"status", "--porcelain"},
		{"-c", "x.y=z", "log", "--oneline", "-1"},
		{"--literal-pathspecs", "diff", "HEAD", "--", "a.txt"},
		{"rev-parse", "HEAD"},
		{"-C", r.Dir, "for-each-ref"},
		{"config", "--get", "user.name"},
	} {
		atomic.StoreInt32(&calls, 0)
		if _, err := r.Run(ctx, nil, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if n := atomic.LoadInt32(&calls); n != 0 {
			t.Errorf("%v got the askpass env", args)
		}
	}
	for _, args := range [][]string{
		{"ls-remote", r.Dir},
		{"-c", "x.y=z", "fetch", r.Dir},
		{"commit", "--allow-empty", "-q", "-m", "signed commits may need a passphrase"},
	} {
		atomic.StoreInt32(&calls, 0)
		if _, err := r.Run(ctx, nil, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if n := atomic.LoadInt32(&calls); n != 1 {
			t.Errorf("%v: askpass env issued %d times, want 1", args, n)
		}
	}
}

// Global config must not be read from a repository that happens to contain
// the temp folder (another user's /tmp/.git or C:\.git).
func TestNoRepoRunnerIgnoresEnclosingRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("TMPDIR is not how Windows finds the temp folder")
	}
	planted := newTestRepo(t)
	mustGit(t, planted, "config", "x.planted", "yes")
	tmp := filepath.Join(planted.Dir, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	r, err := NoRepoRunner()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.Dir, tmp) {
		t.Fatalf("Dir = %s, want under %s", r.Dir, tmp)
	}
	v, err := r.GitConfigGet(context.Background(), "", "x.planted")
	if err != nil {
		t.Fatal(err)
	}
	if v.Set {
		t.Errorf("read config of the enclosing repository: %+v", v)
	}
	if st, err := os.Stat(r.Dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("Dir mode %v %v", st, err)
	}
}
