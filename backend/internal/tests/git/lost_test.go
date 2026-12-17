package gittests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func findLost(l []LostObject, hash string) (LostObject, bool) {
	for _, o := range l {
		if o.Hash == hash {
			return o, true
		}
	}
	return LostObject{}, false
}

// lostFixture builds the "reset --hard lost a commit" repository.
func lostFixture(t *testing.T) (r *Runner, c2 string) {
	t.Helper()
	r = oneCommit(t)
	c2 = commitFile(t, r, "b.txt", "b\n", "c2")
	mustGit(t, r, "reset", "-q", "--hard", "HEAD~1")
	return r, c2
}

func TestRecoverCommitLostByResetHard(t *testing.T) {
	r, c2 := lostFixture(t)
	ctx := context.Background()
	head := mustGit(t, r, "rev-parse", "HEAD")

	l, err := r.LostObjects(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := findLost(l, c2)
	if !ok {
		t.Fatalf("c2 %s not listed: %+v", c2, l)
	}
	if o.Type != "commit" || o.Subject != "c2" || o.Author != "Test User" || o.Date <= 0 {
		t.Errorf("lost commit = %+v", o)
	}

	if err := r.RecoverObject(ctx, c2, "branch", "rescued"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "rev-parse", "rescued"); got != c2 {
		t.Errorf("rescued = %s, want %s", got, c2)
	}
	if got := mustGit(t, r, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved to %s", got)
	}
	l, err = r.LostObjects(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findLost(l, c2); ok {
		t.Error("c2 is still listed after recovery")
	}

	err = r.RecoverObject(ctx, c2, "branch", "rescued")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second recover err = %v", err)
	}
	err = r.RecoverObject(ctx, c2, "branch", "-x")
	if err == nil || !strings.Contains(err.Error(), "invalid branch name") {
		t.Errorf("-x err = %v", err)
	}
}

func TestRecoverTagAndBlob(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	commit := mustGit(t, r, "rev-parse", "HEAD")

	h, err := r.Run(ctx, strings.NewReader("lost blob\n"), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.TrimSpace(string(h))
	big, err := r.Run(ctx, strings.NewReader(strings.Repeat("x", 70000)), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	bigHash := strings.TrimSpace(string(big))

	// A dangling annotated tag.
	mustGit(t, r, "tag", "-a", "-m", "tagmsg", "lt", "HEAD")
	tagHash := mustGit(t, r, "rev-parse", "lt")
	mustGit(t, r, "tag", "-d", "lt")

	l, err := r.LostObjects(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if o, ok := findLost(l, hash); !ok || o.Type != "blob" {
		t.Errorf("blob not listed: %+v", l)
	}
	if o, ok := findLost(l, tagHash); !ok || o.Type != "tag" || o.Subject != "tagmsg" || o.Date <= 0 || o.Author != "Test User" {
		t.Errorf("tag = %+v (found %v)", o, ok)
	}

	err = r.RecoverObject(ctx, hash, "branch", "b")
	if err == nil || err.Error() != "only a commit can become a branch (this is a blob)" {
		t.Errorf("branch of blob err = %v", err)
	}
	err = r.RecoverObject(ctx, hash, "nope", "b")
	if err == nil || err.Error() != `unknown recover kind "nope"` {
		t.Errorf("unknown kind err = %v", err)
	}
	if err := r.RecoverObject(ctx, hash, "tag", "kept-ố"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "rev-parse", "kept-ố"); got != hash {
		t.Errorf("tag = %s, want %s", got, hash)
	}

	p, err := r.ObjectPreview(ctx, hash)
	if err != nil || p.Text != "lost blob\n" || p.Truncated {
		t.Errorf("preview = %+v, %v", p, err)
	}
	p, err = r.ObjectPreview(ctx, bigHash)
	if err != nil || !p.Truncated || len(p.Text) != 65536 {
		t.Errorf("big preview truncated=%v len=%d err=%v", p.Truncated, len(p.Text), err)
	}
	if _, err := r.ObjectPreview(ctx, "-x"); err == nil {
		t.Error("preview of -x should fail")
	}

	dest := filepath.Join(t.TempDir(), "out ố.txt")
	if err := r.SaveLostBlob(ctx, hash, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "lost blob\n" {
		t.Errorf("saved = %q", b)
	}
	err = r.SaveLostBlob(ctx, commit, filepath.Join(t.TempDir(), "c.txt"))
	if err == nil || !strings.Contains(err.Error(), "not a blob") {
		t.Errorf("save of commit err = %v", err)
	}
}

func TestLostObjectsCancel(t *testing.T) {
	r, _ := lostFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.LostObjects(ctx, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v, want ErrCancelled", err)
	}
	noProcs(t, r.Dir)
}

func TestSaveLostBlobDestination(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	h, err := r.Run(ctx, strings.NewReader("new\n"), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.TrimSpace(string(h))
	dir := t.TempDir()

	for _, bad := range []string{"", "rel.txt"} {
		if err := r.SaveLostBlob(ctx, hash, bad); err == nil {
			t.Errorf("dest %q accepted", bad)
		}
	}

	dest := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(dest, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A failing save (the destination is a non-empty directory) keeps it.
	d := filepath.Join(dir, "d")
	if err := os.MkdirAll(filepath.Join(d, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveLostBlob(ctx, hash, d); err == nil {
		t.Error("saving over a directory should fail")
	}
	if _, err := os.Stat(filepath.Join(d, "x")); err != nil {
		t.Errorf("directory damaged: %v", err)
	}
	// A cancelled save leaves the existing file intact.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.SaveLostBlob(cctx, hash, dest); !errors.Is(err, ErrCancelled) {
		t.Errorf("cancelled err = %v", err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "old\n" {
		t.Errorf("dest after failures = %q", b)
	}
	if err := r.SaveLostBlob(ctx, hash, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "new\n" {
		t.Errorf("overwritten = %q", b)
	}
	noTmp(t, dir)
}

func TestStreamLinesPreCancelled(t *testing.T) {
	r := oneCommit(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := r.StreamLines(ctx, nil, func(string) error { return nil }, nil, "status")
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("StreamLines err = %v", err)
	}
	if _, err := r.Run(ctx, nil, "status"); !errors.Is(err, ErrCancelled) {
		t.Errorf("Run err = %v", err)
	}
	noProcs(t, r.Dir)
}
