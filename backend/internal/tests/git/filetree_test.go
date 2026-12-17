package gittests

import (
	. "consen-scribble/internal/git"

	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlame(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	h1 := commitFile(t, r, "dir/a.txt", "one\ntwo\n", "first")
	h2 := commitFile(t, r, "dir/a.txt", "one\nTWO\nthree\n", "second")

	b, err := r.Blame(ctx, h2, "dir/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Lines) != 3 {
		t.Fatalf("lines: %+v", b.Lines)
	}
	want := []struct{ hash, text string }{{h1, "one"}, {h2, "TWO"}, {h2, "three"}}
	for i, w := range want {
		if b.Lines[i].Hash != w.hash || b.Lines[i].Text != w.text {
			t.Fatalf("line %d: %+v, want %s %q", i, b.Lines[i], w.hash[:7], w.text)
		}
	}
	c := b.Commits[h1]
	if c.Author != "Test User" || c.AuthorEmail != "test@example.com" || c.Summary != "first" || c.AuthorTime == 0 || c.Filename != "dir/a.txt" {
		t.Fatalf("commit: %+v", c)
	}
	if b.Commits[h2].Summary != "second" {
		t.Fatalf("commit: %+v", b.Commits[h2])
	}

	// At the older revision only the first commit appears.
	old, err := r.Blame(ctx, h1, "dir/a.txt")
	if err != nil || len(old.Lines) != 2 || len(old.Commits) != 1 {
		t.Fatalf("%v %+v", err, old)
	}

	writeFile(t, r, "bin.dat", "a\x00b")
	mustGit(t, r, "add", "bin.dat")
	mustGit(t, r, "commit", "-q", "-m", "bin")
	bb, err := r.Blame(ctx, "HEAD", "bin.dat")
	if err != nil || !bb.Binary || len(bb.Lines) != 0 {
		t.Fatalf("%v %+v", err, bb)
	}
}

func TestCheckoutPathFromRevision(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	h1 := commitFile(t, r, "d/a.txt", "old a\n", "one")
	writeFile(t, r, "d/b.txt", "old b\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "two")
	h2 := mustGit(t, r, "rev-parse", "HEAD")
	commitFile(t, r, "d/a.txt", "new a\n", "three")
	writeFile(t, r, "d/b.txt", "dirty b\n")

	if err := r.CheckoutPathFromRevision(ctx, h1, "d/a.txt"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "d/a.txt"); got != "old a\n" {
		t.Fatalf("a = %q", got)
	}
	if got := readFile(t, r, "d/b.txt"); got != "dirty b\n" {
		t.Fatalf("b touched: %q", got)
	}
	// A directory resets every file under it.
	if err := r.CheckoutPathFromRevision(ctx, h2, "d"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "d/b.txt"); got != "old b\n" {
		t.Fatalf("b = %q", got)
	}
	if err := r.CheckoutPathFromRevision(ctx, h2, "-x"); err == nil {
		t.Fatal("option-like path accepted")
	}
}

func TestSaveBlob(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	h := commitFile(t, r, "a b.txt", "content\n", "one")
	dest := filepath.Join(t.TempDir(), "out.txt")
	if err := r.SaveBlob(ctx, h, "a b.txt", dest); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dest); string(data) != "content\n" {
		t.Fatalf("%q", data)
	}
}

func TestArchive(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "top.txt", "t\n", "one")
	h := commitFile(t, r, "sub/x.txt", "x\n", "two")
	out := filepath.Join(t.TempDir(), "a.zip")
	if err := r.Archive(ctx, ArchiveOptions{Revision: h, Path: "sub", Format: "zip", Output: out}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var names []string
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, "/") {
			names = append(names, f.Name)
		}
	}
	if len(names) != 1 || names[0] != "sub/x.txt" {
		t.Fatalf("%v", names)
	}
	if err := r.Archive(ctx, ArchiveOptions{Revision: h, Format: "rar", Output: out}); err == nil {
		t.Fatal("bad format accepted")
	}
}

func readFile(t *testing.T, r *Runner, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(r *Runner, rel string) bool {
	_, err := os.Stat(filepath.Join(r.Dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestBlameOptions(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	body := "the quick brown fox jumps over the lazy dog one\nthe quick brown fox jumps over the lazy dog two\nthe quick brown fox jumps over the lazy dog three\n"
	c1 := commitFile(t, r, "src.txt", body, "c1")
	c2 := commitFile(t, r, "copy.txt", body, "c2")

	allHash := func(b Blame, want string) {
		t.Helper()
		if len(b.Lines) != 3 {
			t.Fatalf("lines: %+v", b.Lines)
		}
		for i, l := range b.Lines {
			if l.Hash != want {
				t.Fatalf("line %d: %s, want %s", i, l.Hash[:7], want[:7])
			}
		}
	}
	b, err := r.BlameWith(ctx, "HEAD", "copy.txt", BlameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	allHash(b, c2)
	b, err = r.BlameWith(ctx, "HEAD", "copy.txt", BlameOptions{DetectMoves: 3})
	if err != nil {
		t.Fatal(err)
	}
	allHash(b, c1)

	c3 := commitFile(t, r, "src.txt", "the quick brown fox jumps over the lazy dog one\n  the quick brown fox jumps over the lazy dog two\nthe quick brown fox jumps over the lazy dog three\n", "c3")
	b, err = r.BlameWith(ctx, "HEAD", "src.txt", BlameOptions{IgnoreWhitespace: true})
	if err != nil {
		t.Fatal(err)
	}
	allHash(b, c1)
	b, err = r.BlameWith(ctx, "HEAD", "src.txt", BlameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Lines[1].Hash != c3 {
		t.Fatalf("line 2: %s, want %s", b.Lines[1].Hash, c3)
	}
	// git reports the parent commit (c2), not the commit that last touched the file.
	if c := b.Commits[c3]; c.Previous != c2 || c.PreviousFilename != "src.txt" {
		t.Fatalf("previous: %+v", c)
	}
	if _, err := r.BlameWith(ctx, "HEAD", "src.txt", BlameOptions{DetectMoves: 4}); err == nil {
		t.Fatal("DetectMoves 4 should fail")
	}
}

func TestBlameQuotedFilenames(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	name := "q\"t.txt"
	if err := os.WriteFile(filepath.Join(r.Dir, name), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Skip("name not valid on this platform")
	}
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "c1")
	mustGit(t, r, "mv", name, "r\"n.txt")
	mustGit(t, r, "commit", "-q", "-m", "c2")
	writeFile(t, r, "r\"n.txt", "one\ntwo\nthree\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "c3")
	b, err := r.Blame(ctx, "HEAD", "r\"n.txt")
	if err != nil {
		t.Fatal(err)
	}
	var sawName, sawPrev bool
	for _, c := range b.Commits {
		if c.Filename == "q\"t.txt" {
			sawName = true
		}
		if c.PreviousFilename == "r\"n.txt" {
			sawPrev = true
		}
		if strings.Contains(c.Filename, "\\") || strings.HasPrefix(c.Filename, "\"") || strings.HasPrefix(c.PreviousFilename, "\"") {
			t.Fatalf("still quoted: %+v", c)
		}
	}
	if !sawName {
		t.Fatalf("no unquoted filename: %+v", b.Commits)
	}
	if !sawPrev {
		t.Fatalf("no unquoted previous filename: %+v", b.Commits)
	}
}
