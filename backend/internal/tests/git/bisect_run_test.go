package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// script writes an executable sh script into dir (created) and returns its
// absolute path.
func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func skipWindowsScripts(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts with chmod: Unix only")
	}
}

func startBisect(t *testing.T, r *Runner, h []string) {
	t.Helper()
	if _, err := r.BisectStart(context.Background(), BisectStartOptions{Bad: "HEAD", Good: []string{h[0]}}); err != nil {
		t.Fatal(err)
	}
}

func TestBisectRunFindsBadCommit(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, filepath.Join(t.TempDir(), "bisect ố"), "check.sh", "grep -q ok bug")
	startBisect(t, r, h)
	var lines []string
	out, err := r.BisectRun(context.Background(), s, nil, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range lines {
		found = found || strings.Contains(l, "is the first bad commit")
	}
	if !found {
		t.Fatalf("no result line in %q", lines)
	}
	if fb := bisectState(t, r).FirstBad; fb != h[5] {
		t.Fatalf("FirstBad = %s, want %s", fb, h[5])
	}
	if !strings.Contains(out, h[5]) {
		t.Fatalf("output lacks %s: %q", h[5], out)
	}
}

func TestBisectRunArgs(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, t.TempDir(), "check.sh", `grep -q "$1" bug`)
	startBisect(t, r, h)
	if _, err := r.BisectRun(context.Background(), s, []string{"ok"}, nil); err != nil {
		t.Fatal(err)
	}
	if fb := bisectState(t, r).FirstBad; fb != h[5] {
		t.Fatalf("FirstBad = %s, want %s", fb, h[5])
	}
}

func TestBisectRunOnlySkipped(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, t.TempDir(), "skip.sh", "exit 125")
	startBisect(t, r, h)
	if _, err := r.BisectRun(context.Background(), s, nil, nil); err != nil {
		t.Fatal(err)
	}
	if info := bisectState(t, r); len(info.Candidates) == 0 {
		t.Fatalf("no candidates: %+v", info)
	}
}

func TestBisectRunCancel(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, t.TempDir(), "slow.sh", "sleep 30")
	startBisect(t, r, h)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(300*time.Millisecond, cancel)
	done := make(chan error, 1)
	go func() {
		_, err := r.BisectRun(ctx, s, nil, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCancelled) {
			t.Fatalf("err = %v, want ErrCancelled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancel did not stop the run")
	}
	if !bisectState(t, r).Active {
		t.Fatal("bisect ended by cancel")
	}
	gd := mustGit(t, r, "rev-parse", "--absolute-git-dir")
	if _, err := os.Stat(filepath.Join(gd, "index.lock")); err == nil {
		t.Fatal("index.lock left behind")
	}
}

func TestBisectRunValidation(t *testing.T) {
	skipWindowsScripts(t)
	ctx := context.Background()
	r, h := eightCommits(t)
	dir := t.TempDir()
	s := script(t, dir, "ok.sh", "exit 0")
	if _, err := r.BisectRun(ctx, "", nil, nil); err == nil || !strings.Contains(err.Error(), "no script") {
		t.Fatalf("empty script = %v", err)
	}
	if _, err := r.BisectRun(ctx, filepath.Join(dir, "missing.sh"), nil, nil); err == nil || !strings.Contains(err.Error(), "script not found") {
		t.Fatalf("missing script = %v", err)
	}
	if _, err := r.BisectRun(ctx, s, nil, nil); !errors.Is(err, ErrNotBisecting) {
		t.Fatalf("not bisecting = %v", err)
	}
	if _, err := r.BisectStart(ctx, BisectStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.BisectRun(ctx, s, nil, nil); err == nil || !strings.Contains(err.Error(), "mark a bad and a good commit") {
		t.Fatalf("no marks = %v", err)
	}
	_ = h
}

// A cancelled context returns ErrCancelled before git runs.
func TestBisectRunAlreadyCancelled(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, t.TempDir(), "ok.sh", "exit 0")
	startBisect(t, r, h)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.BisectRun(ctx, s, nil, nil); !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
}
