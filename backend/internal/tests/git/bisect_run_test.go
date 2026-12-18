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
		// Git 2.55+ quotes the term: "is the first 'bad' commit".
		found = found || strings.Contains(l, "is the first bad commit") || strings.Contains(l, "is the first 'bad' commit")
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
	r, _ := eightCommits(t)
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

func TestBisectRunAbortingScript(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	// Call 1 judges normally (BISECT_LOG grows), call 2 aborts with 130.
	counter := filepath.Join(t.TempDir(), "calls")
	s := script(t, t.TempDir(), "abort.sh", `if [ -e "`+counter+`" ]; then exit 130; fi
: > "`+counter+`"
grep -q ok bug`)
	startBisect(t, r, h)
	before := bisectState(t, r).Log
	if _, err := r.BisectRun(context.Background(), s, nil, nil); err == nil {
		t.Fatal("aborting script reported success")
	}
	info := bisectState(t, r)
	if !info.Active || info.FirstBad != "" {
		t.Fatalf("state = %+v", info)
	}
	if len(info.Log) <= len(before) {
		t.Fatalf("BISECT_LOG did not grow: %q -> %q", before, info.Log)
	}
}

func TestBisectRunOutputTail(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	// ~200 KiB of numbered lines on every step, then judged by bug.
	s := script(t, t.TempDir(), "noisy.sh", "i=0; while [ $i -lt 4000 ]; do echo \"line $i 0123456789012345678901234567890123456789\"; i=$((i+1)); done\ngrep -q ok bug")
	startBisect(t, r, h)
	out, err := r.BisectRun(context.Background(), s, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 64<<10 {
		t.Fatalf("output is %d bytes", len(out))
	}
	first := strings.SplitN(out, "\n", 2)[0]
	last := out[strings.LastIndex(out, "\n")+1:]
	if !strings.HasPrefix(first, "line ") {
		t.Fatalf("first line is partial: %q", first)
	}
	if strings.TrimSpace(last) == "" || strings.Contains(out, "\n\n\n") {
		t.Fatalf("bad tail end: %q", last)
	}
	if !strings.Contains(out, h[5]) {
		t.Fatalf("result missing from tail")
	}
}

func TestRunStreamStderrCapped(t *testing.T) {
	skipWindowsScripts(t)
	r, h := eightCommits(t)
	s := script(t, t.TempDir(), "noisy.sh", "i=0; while [ $i -lt 5000 ]; do echo \"err $i 0123456789012345678901234567890\" >&2; i=$((i+1)); done\nexit 130")
	startBisect(t, r, h)
	_, err := r.BisectRun(context.Background(), s, nil, nil)
	if err == nil {
		t.Fatal("expected failure")
	}
	msg := err.Error()
	if len(msg) > 17<<10 {
		t.Fatalf("error is %d bytes", len(msg))
	}
	// git appends its own "exited 130" line after the script's stderr
	if !strings.Contains(msg, "\nerr 4999 0123456789012345678901234567890\n") {
		t.Fatalf("error lacks the last stderr line: %q", msg[len(msg)-200:])
	}
	if !strings.Contains(msg, "…") {
		t.Fatal("truncation not marked")
	}
}
