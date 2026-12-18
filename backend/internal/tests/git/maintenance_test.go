package gittests

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

func TestGc(t *testing.T) {
	r := oneCommit(t)
	commitFile(t, r, "b.txt", "b\n", "c2")
	commitFile(t, r, "c.txt", "c\n", "c3")
	ctx := context.Background()

	c, err := r.CountObjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// count-objects sizes are in KiB of disk use; on Windows (no block
	// counts) a few tiny objects round down to 0.
	sizes := runtime.GOOS != "windows"
	if c.Loose <= 0 || (sizes && c.LooseSize <= 0) {
		t.Errorf("counts before gc = %+v", c)
	}

	res, err := r.Gc(ctx, GcOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Before.Loose <= 0 {
		t.Errorf("Before = %+v", res.Before)
	}
	if res.After.Loose != 0 || res.After.Packs < 1 || (sizes && res.After.PackSize <= 0) {
		t.Errorf("After = %+v", res.After)
	}

	_, err = r.Gc(ctx, GcOptions{Prune: "soon"}, nil)
	if err == nil || !strings.Contains(err.Error(), `invalid prune mode "soon"`) {
		t.Errorf("Gc(soon) err = %v", err)
	}
	noProcs(t, r.Dir)
}

func TestGcPruneNow(t *testing.T) {
	r := setupConflict(t)
	ctx := context.Background()
	out, err := r.Run(ctx, strings.NewReader("dangling\n"), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	h := strings.TrimSpace(string(out))
	exists := func() bool {
		_, err := r.Run(ctx, nil, "cat-file", "-e", h)
		return err == nil
	}

	if _, err := r.Gc(ctx, GcOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !exists() {
		t.Fatal("default gc removed a fresh unreachable object")
	}

	if _, err := r.Run(ctx, nil, "merge", "feature"); err == nil {
		t.Fatal("merge should conflict")
	}
	_, err = r.Gc(ctx, GcOptions{Prune: "now"}, nil)
	if err == nil || !strings.Contains(err.Error(), "cannot prune unreachable objects now while a merge is in progress") {
		t.Fatalf("Gc(now) during merge err = %v", err)
	}
	if !exists() {
		t.Fatal("refused gc removed the object")
	}

	mustGit(t, r, "merge", "--abort")
	if _, err := r.Gc(ctx, GcOptions{Prune: "now"}, nil); err != nil {
		t.Fatal(err)
	}
	if exists() {
		t.Error("gc --prune=now kept the unreachable object")
	}
	if _, err := r.Gc(ctx, GcOptions{Prune: "never"}, nil); err != nil {
		t.Errorf("Gc(never) = %v", err)
	}
	noProcs(t, r.Dir)
}

func TestGcCancel(t *testing.T) {
	r := oneCommit(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Gc(ctx, GcOptions{}, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("Gc with cancelled ctx = %v, want ErrCancelled", err)
	}
	noProcs(t, r.Dir)
}

// Item 28: cancel after gc has started (a stand-in git that makes gc sleep).
func TestGcCancelMidRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	r := oneCommit(t)
	fake := filepath.Join(t.TempDir(), "fakegit")
	script := "#!/bin/sh\nfor a in \"$@\"; do if [ \"$a\" = gc ]; then exec sleep 30; fi; done\nexec \"" + real + "\" \"$@\"\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	fr := &Runner{Dir: r.Dir, GitPath: fake}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errc := make(chan error, 1)
	go func() { _, err := fr.Gc(ctx, GcOptions{}, nil); errc <- err }()
	waitProc(t, r.Dir, "gc")
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("Gc cancelled mid-run = %v, want ErrCancelled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Gc did not stop after cancel")
	}
	noProcs(t, r.Dir)
}

func TestDeleteIndexLockRefusesWhileGitRuns(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()

	info, err := r.IndexLock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if info.Exists {
		t.Fatalf("lock exists: %+v", info)
	}
	samePath(t, info.Path, filepath.Join(r.Dir, ".git", "index.lock"))
	if err := r.DeleteIndexLock(ctx); err == nil || !strings.Contains(err.Error(), "no index.lock to delete") {
		t.Errorf("DeleteIndexLock without file = %v", err)
	}

	if err := os.WriteFile(info.Path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err = r.IndexLock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Exists || info.Size != 1 || info.Modified <= 0 {
		t.Errorf("IndexLock = %+v", info)
	}

	pr, pw := io.Pipe()
	defer pw.Close()
	errc := make(chan error, 1)
	go func() {
		_, err := r.Run(ctx, pr, "hash-object", "--stdin")
		errc <- err
	}()
	waitProc(t, r.Dir, "hash-object")
	err = r.DeleteIndexLock(ctx)
	if !errors.Is(err, ErrGitBusy) || !strings.Contains(err.Error(), "hash-object") {
		t.Errorf("DeleteIndexLock while git runs = %v", err)
	}
	if _, serr := os.Stat(info.Path); serr != nil {
		t.Errorf("lock file gone after refusal: %v", serr)
	}

	pw.Close()
	select {
	case <-errc:
	case <-time.After(5 * time.Second):
		t.Fatal("hash-object did not finish")
	}
	noProcs(t, r.Dir)
	if err := r.DeleteIndexLock(ctx); err != nil {
		t.Fatal(err)
	}
	if _, serr := os.Stat(info.Path); !os.IsNotExist(serr) {
		t.Errorf("lock file still there: %v", serr)
	}
}

func TestIndexLockLinkedWorktree(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	wt := filepath.Join(t.TempDir(), "wt")
	if _, err := r.AddWorktree(ctx, AddWorktreeOptions{Path: wt, Branch: "w", NewBranch: true}); err != nil {
		t.Fatal(err)
	}
	wr := &Runner{Dir: wt}
	info, err := wr.IndexLock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, info.Path, filepath.Join(r.Dir, ".git", "worktrees", "wt", "index.lock"))

	mainLock := filepath.Join(r.Dir, ".git", "index.lock")
	for _, p := range []string{mainLock, info.Path} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := wr.DeleteIndexLock(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(info.Path); !os.IsNotExist(err) {
		t.Errorf("worktree lock still there: %v", err)
	}
	if _, err := os.Stat(mainLock); err != nil {
		t.Errorf("main repository lock was touched: %v", err)
	}
}

// Item 5: a symlink named index.lock must not be followed or removed blindly.
func TestDeleteIndexLockRefusesNonRegular(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	r := oneCommit(t)
	ctx := context.Background()
	info, err := r.IndexLock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, info.Path); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteIndexLock(ctx); err == nil || !strings.Contains(err.Error(), "index.lock is not a regular file") {
		t.Errorf("DeleteIndexLock on a symlink = %v", err)
	}
	if _, err := os.Lstat(info.Path); err != nil {
		t.Errorf("symlink removed: %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Errorf("target = %q", b)
	}
}
