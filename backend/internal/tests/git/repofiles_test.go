package gittests

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func noTmp(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover temp file %s in %s", e.Name(), dir)
		}
	}
}

func TestRepoFilesReadWrite(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	p := filepath.Join(r.Dir, ".gitignore")

	f, err := r.ReadRepoFile(ctx, "gitignore")
	if err != nil {
		t.Fatal(err)
	}
	if f.Exists || f.Content != "" {
		t.Errorf("file = %+v", f)
	}
	samePath(t, f.Path, p)

	if err := r.WriteRepoFile(ctx, "gitignore", "a\nb\n", ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "a\nb\n" {
		t.Errorf("bytes = %q", b)
	}
	noTmp(t, r.Dir)

	err = r.WriteRepoFile(ctx, "gitignore", "c\n", "stale")
	if err == nil || !strings.Contains(err.Error(), "the file changed on disk") {
		t.Errorf("stale err = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "a\nb\n" {
		t.Errorf("bytes after refusal = %q", b)
	}

	if err := os.WriteFile(p, []byte("x\r\ny\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteRepoFile(ctx, "gitignore", "x\nz\n", "x\r\ny\r\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x\r\nz\r\n" {
		t.Errorf("crlf bytes = %q", b)
	}
	noTmp(t, r.Dir)

	// Empty content for a missing file is a no-op.
	if err := r.WriteRepoFile(ctx, "mailmap", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, ".mailmap")); !os.IsNotExist(err) {
		t.Error("empty write created .mailmap")
	}

	if _, err := r.ReadRepoFile(ctx, "nope"); err == nil || err.Error() != `unknown repository file "nope"` {
		t.Errorf("unknown kind err = %v", err)
	}

	if err := os.WriteFile(filepath.Join(r.Dir, ".mailmap"), []byte(strings.Repeat("m", 1<<20+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadRepoFile(ctx, "mailmap"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("big file err = %v", err)
	}
}

func TestRepoFilesConfigValidated(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	f, err := r.ReadRepoFile(ctx, "config")
	if err != nil || !f.Exists {
		t.Fatalf("config = %+v, %v", f, err)
	}
	orig := f.Content

	err = r.WriteRepoFile(ctx, "config", orig+"[bad\n", orig)
	if err == nil || !strings.HasPrefix(err.Error(), "invalid config:") {
		t.Errorf("bad config err = %v", err)
	}
	if b, _ := os.ReadFile(f.Path); string(b) != orig {
		t.Errorf("config changed after refusal: %q", b)
	}
	if _, err := os.Stat(f.Path + ".lock"); !os.IsNotExist(err) {
		t.Error("config.lock left behind after a refused write")
	}

	if err := r.WriteRepoFile(ctx, "config", orig+"[consen]\n\tx = 1\n", orig); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "config", "--get", "consen.x"); got != "1" {
		t.Errorf("consen.x = %q", got)
	}
	noTmp(t, filepath.Dir(f.Path))
}

func TestRepoFilesConfigLocked(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	f, _ := r.ReadRepoFile(ctx, "config")
	lock := f.Path + ".lock"
	if err := os.WriteFile(lock, []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := r.WriteRepoFile(ctx, "config", f.Content+"[consen]\n\tx = 1\n", f.Content)
	if err == nil || !strings.Contains(err.Error(), "locked by another git command") {
		t.Errorf("err = %v", err)
	}
	if b, _ := os.ReadFile(f.Path); string(b) != f.Content {
		t.Error("config changed despite the lock")
	}
	if b, _ := os.ReadFile(lock); string(b) != "other" {
		t.Errorf("foreign lock touched: %q", b)
	}
}

func TestRepoFilesSymlinkAndMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and modes")
	}
	r := oneCommit(t)
	ctx := context.Background()
	target := filepath.Join(t.TempDir(), "shared-ignore")
	if err := os.WriteFile(target, []byte("old\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	// info/exclude lives under .git (never cloned), so a link there is the
	// user's own and is written through.
	link := filepath.Join(r.Dir, ".git", "info", "exclude")
	os.Remove(link)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteRepoFile(ctx, "exclude", "new\n", "old\n"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(link)
	if err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link was replaced: %v %v", st, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "new\n" {
		t.Errorf("target = %q", b)
	}
	if ts, _ := os.Stat(target); ts.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", ts.Mode().Perm())
	}
	noTmp(t, filepath.Dir(target))
	noTmp(t, filepath.Dir(link))
}

func TestRepoFilesLinkedWorktree(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	wtDir := filepath.Join(t.TempDir(), "wt")
	mustGit(t, r, "worktree", "add", "-q", "--detach", wtDir)
	wt := &Runner{Dir: wtDir}

	f, err := wt.ReadRepoFile(ctx, "exclude")
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, f.Path, filepath.Join(r.Dir, ".git", "info", "exclude"))
	c, err := wt.ReadRepoFile(ctx, "config")
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, c.Path, filepath.Join(r.Dir, ".git", "config"))

	if err := wt.WriteRepoFile(ctx, "exclude", "*.tmp\n", f.Content); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, nil, "check-ignore", "-q", "x.tmp"); err != nil {
		t.Errorf("main repository does not ignore x.tmp: %v", err)
	}
}

func TestRepoFilesConfigChangedBeforeSave(t *testing.T) {
	r := oneCommit(t)
	ctx := context.Background()
	f, _ := r.ReadRepoFile(ctx, "config")
	mustGit(t, r, "config", "other.key", "v") // another program edits the file
	err := r.WriteRepoFile(ctx, "config", f.Content+"[consen]\n\tx = 1\n", f.Content)
	if err == nil || !strings.Contains(err.Error(), "the file changed on disk") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(f.Path + ".lock"); !os.IsNotExist(err) {
		t.Error("our config.lock was not removed after the refusal")
	}
	if got := mustGit(t, r, "config", "--get", "other.key"); got != "v" {
		t.Errorf("other.key = %q", got)
	}
	if out, _ := r.Run(ctx, nil, "config", "--get", "consen.x"); len(out) != 0 {
		t.Error("refused write was applied")
	}
}

func TestRepoFilesNotUTF8(t *testing.T) {
	r := oneCommit(t)
	if err := os.WriteFile(filepath.Join(r.Dir, ".gitattributes"), []byte("caf\xe9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := r.ReadRepoFile(context.Background(), "gitattributes")
	if err == nil || !strings.Contains(err.Error(), "not UTF-8") {
		t.Errorf("err = %v", err)
	}
}

func TestRepoFilesDanglingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	r := oneCommit(t)
	ctx := context.Background()
	target := filepath.Join(t.TempDir(), "later")
	link := filepath.Join(r.Dir, ".git", "info", "exclude")
	os.Remove(link)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if f, err := r.ReadRepoFile(ctx, "exclude"); err != nil || f.Exists {
		t.Fatalf("read = %+v, %v", f, err)
	}
	if err := r.WriteRepoFile(ctx, "exclude", "n\n", ""); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link replaced: %v %v", st, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "n\n" {
		t.Errorf("target = %q", b)
	}
}

func TestRepoFilesWriteSizeCap(t *testing.T) {
	r := oneCommit(t)
	err := r.WriteRepoFile(context.Background(), "gitignore", strings.Repeat("a", 1<<20+1), "")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, ".gitignore")); !os.IsNotExist(err) {
		t.Error("file created despite the cap")
	}
	noTmp(t, r.Dir)
}

// Item 8: the CRLF conversion can push a file over the cap; check again after it.
func TestRepoFilesWriteSizeCapAfterCRLF(t *testing.T) {
	r := oneCommit(t)
	p := filepath.Join(r.Dir, ".gitignore")
	if err := os.WriteFile(p, []byte("x\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("a\n", 400000) // 800 kB as LF, 1.2 MB as CRLF
	err := r.WriteRepoFile(context.Background(), "gitignore", content, "x\r\n")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err = %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x\r\n" {
		t.Errorf("file changed: %d bytes", len(b))
	}
	noTmp(t, r.Dir)
}

// .gitignore, .gitattributes and .mailmap come from the repository: a clone
// can make them symlinks to any file of the user (git itself does not follow
// them since 2.32). Reading, saving and "Add to .gitignore" must refuse them.
func TestRepoFilesRefuseWorktreeSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	ctx := context.Background()
	for _, kind := range []string{"gitignore", "gitattributes", "mailmap"} {
		r := oneCommit(t)
		outside := t.TempDir()
		target := filepath.Join(outside, "bashrc")
		if err := os.WriteFile(target, []byte("secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		dangling := filepath.Join(outside, "created-later")
		link := filepath.Join(r.Dir, "."+kind)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if f, err := r.ReadRepoFile(ctx, kind); err == nil || strings.Contains(f.Content, "secret") {
			t.Errorf("%s: read through link: %+v, %v", kind, f, err)
		}
		if err := r.WriteRepoFile(ctx, kind, "x\n", "secret\n"); err == nil {
			t.Errorf("%s: write through link accepted", kind)
		}
		if b, _ := os.ReadFile(target); string(b) != "secret\n" {
			t.Errorf("%s: target changed: %q", kind, b)
		}
		os.Remove(link)
		if err := os.Symlink(dangling, link); err != nil {
			t.Fatal(err)
		}
		if err := r.WriteRepoFile(ctx, kind, "x\n", ""); err == nil {
			t.Errorf("%s: write through dangling link accepted", kind)
		}
		if _, err := os.Lstat(dangling); !os.IsNotExist(err) {
			t.Errorf("%s: dangling target created", kind)
		}
		noTmp(t, r.Dir)
		noTmp(t, outside)
	}

	r := oneCommit(t)
	target := filepath.Join(t.TempDir(), "bashrc")
	if err := os.WriteFile(target, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(r.Dir, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := r.AddIgnorePatterns(ctx, []string{"$(touch pwned)"}, false); err == nil {
		t.Error("AddIgnorePatterns wrote through a .gitignore link")
	}
	if b, _ := os.ReadFile(target); string(b) != "secret\n" {
		t.Errorf("target changed: %q", b)
	}
	// info/exclude is not from the repository: still allowed.
	if err := r.AddIgnorePatterns(ctx, []string{"*.tmp"}, true); err != nil {
		t.Errorf("exclude: %v", err)
	}
}
