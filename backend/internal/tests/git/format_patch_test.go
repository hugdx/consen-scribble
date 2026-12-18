package gittests

import (
	. "consen-scribble/internal/git"

	"archive/tar"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func subjectLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var res []string
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, "Subject:") {
			res = append(res, l)
		}
	}
	return res
}

func TestFormatPatchRangeRoundTrip(t *testing.T) {
	a := newTestRepo(t)
	author := []string{"-c", "user.name=Tëst Ü", "-c", "user.email=t@e.com"}
	commit := func(msg string) {
		mustGit(t, a, append(append([]string{}, author...), "commit", "-q", "-m", msg)...)
	}
	writeFile(t, a, "f.txt", "one\n")
	mustGit(t, a, "add", "--", "f.txt")
	commit("add f")
	writeFile(t, a, "ố -x.txt", "two\n")
	mustGit(t, a, "add", "--", "ố -x.txt")
	commit("add unicode")
	writeFile(t, a, "b.bin", "\x00\x01\x02")
	mustGit(t, a, "add", "--", "b.bin")
	commit("add binary")
	mustGit(t, a, "mv", "f.txt", "g.txt")
	commit("rename\n\nsecond paragraph\n\nthird paragraph")

	files, err := a.FormatPatch(bctx, FormatPatchOptions{To: "HEAD", OutDir: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 4 {
		t.Fatalf("files = %v, want 4", files)
	}
	for i, f := range files {
		if !strings.HasSuffix(f, ".patch") {
			t.Errorf("file %d = %q, want .patch", i, f)
		}
		if _, err := os.Stat(f); err != nil {
			t.Errorf("file %d missing: %v", i, err)
		}
		if !strings.Contains(filepath.Base(f), "000"+string(rune('1'+i))) {
			t.Errorf("file %d = %q out of order", i, f)
		}
	}
	b := newTestRepo(t)
	res, err := b.ApplyPatches(bctx, files, ApplyPatchOptions{Am: true})
	if err != nil || !res.Success {
		t.Fatalf("ApplyPatches = %+v, %v", res, err)
	}
	la := mustGit(t, a, "log", "--reverse", "--format=%an|%ae|%ad|%B%x00%T")
	lb := mustGit(t, b, "log", "--reverse", "--format=%an|%ae|%ad|%B%x00%T")
	if la != lb {
		t.Errorf("logs differ:\n%s\n---\n%s", la, lb)
	}
	if ta, tb := mustGit(t, a, "rev-parse", "HEAD^{tree}"), mustGit(t, b, "rev-parse", "HEAD^{tree}"); ta != tb {
		t.Errorf("trees differ: %s vs %s", ta, tb)
	}
}

func TestFormatPatchInclusiveRange(t *testing.T) {
	r, h := fiveCommits(t)
	d := t.TempDir()
	files, err := r.FormatPatch(bctx, FormatPatchOptions{From: h[1], To: h[3], OutDir: d}, nil)
	if err != nil || len(files) != 3 {
		t.Fatalf("files = %v, %v", files, err)
	}
	for i, want := range []string{"Subject: [PATCH 1/3] c2", "Subject: [PATCH 2/3] c3", "Subject: [PATCH 3/3] c4"} {
		if got := subjectLines(t, files[i]); len(got) != 1 || got[0] != want {
			t.Errorf("file %d subjects = %v, want %q", i, got, want)
		}
	}
	files, err = r.FormatPatch(bctx, FormatPatchOptions{From: h[0], To: h[1], OutDir: t.TempDir()}, nil)
	if err != nil || len(files) != 2 {
		t.Fatalf("root From: files = %v, %v", files, err)
	}
	d3 := filepath.Join(t.TempDir(), "d3")
	_, err = r.FormatPatch(bctx, FormatPatchOptions{From: h[3], To: h[1], OutDir: d3}, nil)
	if err == nil || !strings.Contains(err.Error(), "From must be an ancestor of To") {
		t.Fatalf("err = %v", err)
	}
	if ents, err := os.ReadDir(d3); err == nil && len(ents) != 0 {
		t.Errorf("d3 not empty: %v", ents)
	}
}

func TestFormatPatchSingleOneFileCoverSignoff(t *testing.T) {
	r, h := fiveCommits(t)
	out := filepath.Join(t.TempDir(), "out ố.patch")
	files, err := r.FormatPatch(bctx, FormatPatchOptions{To: h[2], Single: true, OutFile: out}, nil)
	if err != nil || len(files) != 1 || files[0] != out {
		t.Fatalf("files = %v, %v", files, err)
	}
	if got := subjectLines(t, out); len(got) != 1 || got[0] != "Subject: [PATCH] c3" {
		t.Errorf("subjects = %v", got)
	}

	f2 := filepath.Join(t.TempDir(), "all.patch")
	files, err = r.FormatPatch(bctx, FormatPatchOptions{From: h[1], To: h[3], OutFile: f2, CoverLetter: true, SignOff: true}, nil)
	if err != nil || len(files) != 1 || files[0] != f2 {
		t.Fatalf("files = %v, %v", files, err)
	}
	data, _ := os.ReadFile(f2)
	if n := len(regexp.MustCompile(`(?m)^From [0-9a-f]{40} Mon Sep 17 00:00:00 2001$`).FindAll(data, -1)); n != 4 {
		t.Errorf("From lines = %d, want 4", n)
	}
	for _, want := range []string{"Subject: [PATCH 0/3]", "Signed-off-by: Test User <test@example.com>"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestFormatPatchOutDirWithSpaces(t *testing.T) {
	r, h := fiveCommits(t)
	dir := filepath.Join(t.TempDir(), "out dir ố", "sub")
	files, err := r.FormatPatch(bctx, FormatPatchOptions{To: h[0], Single: true, OutDir: dir}, nil)
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, %v", files, err)
	}
	if filepath.Dir(files[0]) != dir {
		t.Errorf("path %q not inside %q", files[0], dir)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("entries = %v", ents)
	}
}

func TestFormatPatchValidation(t *testing.T) {
	r, h := fiveCommits(t)
	d, f := t.TempDir(), filepath.Join(t.TempDir(), "f.patch")
	wantMsg := map[string]string{
		"single with from": "choose either a single commit or a range",
		"no output":        "choose either an output folder or an output file",
		"both outputs":     "choose either an output folder or an output file",
	}
	for name, o := range map[string]FormatPatchOptions{
		"empty To":         {To: ""},
		"dash To":          {To: "-x", OutDir: d},
		"single with from": {To: "HEAD", Single: true, From: h[0], OutDir: d},
		"no output":        {To: "HEAD"},
		"both outputs":     {To: "HEAD", OutDir: d, OutFile: f},
		"dash From":        {To: "HEAD", From: "-x", OutDir: d},
	} {
		_, err := r.FormatPatch(bctx, o, nil)
		if err == nil {
			t.Errorf("%s: want an error", name)
		} else if want := wantMsg[name]; want != "" && err.Error() != want {
			t.Errorf("%s: err = %q, want %q", name, err, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.FormatPatch(ctx, FormatPatchOptions{From: h[0], To: "HEAD", OutDir: d}, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("cancelled err = %v, want ErrCancelled", err)
	}
}

func readTar(t *testing.T, path string) []string {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var names []string
	tr := tar.NewReader(fh)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		names = append(names, h.Name)
	}
}

func TestArchivePrefix(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "top.txt", "t\n", "top")
	commitFile(t, r, "sub/x.txt", "x\n", "sub")
	o := filepath.Join(t.TempDir(), "a.tar")
	if err := r.Archive(bctx, ArchiveOptions{Revision: "HEAD", Format: "tar", Output: o, Prefix: "dự án/"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(readTar(t, o), ",")
	if want := "dự án/,dự án/sub/,dự án/sub/x.txt,dự án/top.txt"; got != want {
		t.Errorf("entries = %s, want %s", got, want)
	}
	o2 := filepath.Join(t.TempDir(), "b.tar")
	if err := r.Archive(bctx, ArchiveOptions{Revision: "HEAD", Format: "tar", Output: o2, Path: "sub", Prefix: "p/"}); err != nil {
		t.Fatal(err)
	}
	got = strings.Join(readTar(t, o2), ",")
	if want := "p/,p/sub/,p/sub/x.txt"; got != want {
		t.Errorf("entries = %s, want %s", got, want)
	}
}

func TestFormatPatchFromMergeSkipsSideBranch(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "1\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "side")
	commitFile(t, r, "s.txt", "s\n", "s1")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "m.txt", "m\n", "m1")
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge", "side")
	merge := mustGit(t, r, "rev-parse", "HEAD")
	commitFile(t, r, "n.txt", "n\n", "n1")
	files, err := r.FormatPatch(bctx, FormatPatchOptions{From: merge, To: "HEAD", OutDir: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("files = %v, want only n1", files)
	}
	if got := subjectLines(t, files[0]); len(got) != 1 || got[0] != "Subject: [PATCH] n1" {
		t.Errorf("subjects = %v", got)
	}
}

func TestFormatPatchCustomSuffix(t *testing.T) {
	r, h := fiveCommits(t)
	mustGit(t, r, "config", "format.suffix", ".diff")
	files, err := r.FormatPatch(bctx, FormatPatchOptions{From: h[3], To: h[4], OutDir: t.TempDir()}, nil)
	if err != nil || len(files) != 2 {
		t.Fatalf("files = %v, %v", files, err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f, ".diff") {
			t.Errorf("file %q, want .diff", f)
		}
	}
}
