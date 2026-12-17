package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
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
