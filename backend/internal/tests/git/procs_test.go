package gittests

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

func TestRunningProcessesAndKill(t *testing.T) {
	r := oneCommit(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	errc := make(chan error, 1)
	go func() {
		_, err := r.Run(WithOpID(context.Background(), "op-1"), pr, "hash-object", "--stdin")
		errc <- err
	}()
	p := waitProc(t, r.Dir, "hash-object")
	if !reflect.DeepEqual(p.Args, []string{"hash-object", "--stdin"}) {
		t.Errorf("Args = %v", p.Args)
	}
	if p.Started <= 0 {
		t.Errorf("Started = %d", p.Started)
	}
	if p.OpID != "op-1" {
		t.Errorf("OpID = %q", p.OpID)
	}
	if n := KillProcesses(); n < 1 {
		t.Fatalf("KillProcesses = %d", n)
	}
	select {
	case err := <-errc:
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("Run after kill = %v, want ErrCancelled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after KillProcesses")
	}
	noProcs(t, r.Dir)
	if RunningProcesses() == nil {
		t.Error("RunningProcesses returned nil")
	}
}

func TestVerifyTagLeavesNoProcess(t *testing.T) {
	// VerifyTag goes through the registry; check
	// it leaves nothing behind.
	r := oneCommit(t)
	mustGit(t, r, "tag", "t1")
	if _, err := r.VerifyTag(context.Background(), "t1"); err != nil {
		t.Fatal(err)
	}
	noProcs(t, r.Dir)
}

func TestStreamLines(t *testing.T) {
	r := oneCommit(t)
	commitFile(t, r, "b.txt", "b\n", "c2")
	commitFile(t, r, "c.txt", "c\n", "c3")
	ctx := context.Background()

	var got []string
	err := r.StreamLines(ctx, nil, func(l string) error { got = append(got, l); return nil }, nil, "log", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"c3", "c2", "c1"}) {
		t.Errorf("lines = %v", got)
	}

	got = nil
	err = r.StreamLines(ctx, nil, func(l string) error { got = append(got, l); return ErrStopStream }, nil, "log", "--format=%s")
	if err != nil || len(got) != 1 {
		t.Errorf("stop: err=%v lines=%v", err, got)
	}
	noProcs(t, r.Dir)

	err = r.StreamLines(ctx, nil, func(string) error { return nil }, nil, "cat-file", "-p", "nope")
	var ge *Error
	if !errors.As(err, &ge) || !strings.Contains(ge.Stderr, "nope") {
		t.Errorf("err = %v, want *Error mentioning nope", err)
	}

	boom := errors.New("boom")
	err = r.StreamLines(ctx, nil, func(string) error { return boom }, nil, "log", "--format=%s")
	if !errors.Is(err, boom) {
		t.Errorf("custom error = %v", err)
	}
	noProcs(t, r.Dir)

	var prog []string
	err = r.StreamLines(ctx, nil, func(string) error { return nil }, func(l string) { prog = append(prog, l) }, "fsck", "--progress")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range prog {
		if strings.Contains(l, "Checking") {
			found = true
		}
	}
	if !found {
		t.Errorf("no Checking progress line in %v", prog)
	}
}

// R7: a cancelled caller context yields ErrCancelled even when git exits 0.
func TestStreamLinesCancelledContext(t *testing.T) {
	r := oneCommit(t)
	ctx, cancel := context.WithCancel(context.Background())
	err := r.StreamLines(ctx, nil, func(string) error { cancel(); return nil }, nil, "log", "--format=%s")
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v, want ErrCancelled", err)
	}
	noProcs(t, r.Dir)
}

func TestRunningProcessArgsRedacted(t *testing.T) {
	r := oneCommit(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	errc := make(chan error, 1)
	go func() {
		_, err := r.Run(context.Background(), pr, "hash-object", "--stdin", "--path=https://u:s3cret@h/x")
		errc <- err
	}()
	p := waitProc(t, r.Dir, "hash-object")
	if strings.Contains(strings.Join(p.Args, " "), "s3cret") {
		t.Errorf("Args leaked: %v", p.Args)
	}
	want := []string{"hash-object", "--stdin", "--path=https://***@h/x"}
	if !reflect.DeepEqual(p.Args, want) {
		t.Errorf("Args = %v, want %v", p.Args, want)
	}
	KillProcesses()
	select {
	case <-errc:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after KillProcesses")
	}
	noProcs(t, r.Dir)
}

// Item 15: a panic in a callback must come back as an error, not crash the app,
// and must not look like a user cancel.
func TestStreamLinesCallbackPanic(t *testing.T) {
	r := oneCommit(t)
	commitFile(t, r, "b.txt", "b\n", "c2")
	ctx := context.Background()

	err := r.StreamLines(ctx, nil, func(string) error { panic("boom in onLine") }, nil, "log", "--format=%s")
	if err == nil || errors.Is(err, ErrCancelled) || !strings.Contains(err.Error(), "internal error: boom in onLine") {
		t.Errorf("onLine panic err = %v", err)
	}
	noProcs(t, r.Dir)

	// fsck --progress writes to stderr; onProgress runs on the other goroutine.
	err = r.StreamLines(ctx, nil, func(string) error { return nil }, func(string) { panic("boom in progress") }, "fsck", "--progress")
	if err == nil || errors.Is(err, ErrCancelled) || !strings.Contains(err.Error(), "internal error: boom in progress") {
		t.Errorf("onProgress panic err = %v", err)
	}
	noProcs(t, r.Dir)
}

// A grandchild that keeps the pipes open must not hold StreamLines past
// WaitDelay (3 s).
func TestStreamLinesSurvivingGrandchild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("needs setsid")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "fakegit")
	pidFile := filepath.Join(dir, "pid")
	script := "#!/bin/sh\nsetsid sleep 20 &\necho $! > \"" + pidFile + "\"\necho one\nexit 0\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runner{Dir: dir, GitPath: fake}
	start := time.Now()
	var got []string
	err := r.StreamLines(context.Background(), nil, func(l string) error { got = append(got, l); return nil }, nil, "x")
	if d := time.Since(start); d > 6*time.Second {
		t.Errorf("StreamLines took %v", d)
	}
	if len(got) != 1 || got[0] != "one" {
		t.Errorf("lines = %v (err %v)", got, err)
	}
	if b, e := os.ReadFile(pidFile); e == nil { // stop the sleep this test started
		_ = exec.Command("kill", strings.TrimSpace(string(b))).Run()
	}
}
