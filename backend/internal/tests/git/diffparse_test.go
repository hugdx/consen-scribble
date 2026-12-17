package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"testing"
)

func TestParsePatchRealRepo(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "keep.txt", "one\ntwo\nthree\n", "init")
	commitFile(t, r, "gone.txt", "bye\n", "gone")
	commitFile(t, r, "old name.txt", "same content here\nline2\nline3\n", "rename src")
	writeFile(t, r, "keep.txt", "one\nTWO\nthree\nfour")
	writeFile(t, r, "tiếng việt.txt", "xin chào\r\n")
	writeFile(t, r, "bin.dat", "\x00\x01\x02")
	mustGit(t, r, "rm", "-q", "gone.txt")
	mustGit(t, r, "mv", "old name.txt", "new name.txt")
	mustGit(t, r, "add", "-A")
	out, err := r.Run(context.Background(), nil, "diff", "--cached", "-M", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	files := ParsePatch(string(out))
	byPath := map[string]FileDiff{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	if f := byPath["keep.txt"]; f.State != StateModified || len(f.Hunks) != 1 {
		t.Fatalf("keep.txt: %+v", f)
	} else {
		var adds, dels, noeol int
		for _, l := range f.Hunks[0].Lines {
			switch l.Kind {
			case LineAdd:
				adds++
			case LineDelete:
				dels++
			case LineNoEOL:
				noeol++
			}
		}
		if adds != 2 || dels != 1 || noeol != 1 {
			t.Fatalf("keep.txt lines adds=%d dels=%d noeol=%d", adds, dels, noeol)
		}
		if f.Hunks[0].Lines[0].OldLine != 1 || f.Hunks[0].Lines[0].NewLine != 1 {
			t.Fatalf("line numbers: %+v", f.Hunks[0].Lines[0])
		}
	}
	if f := byPath["gone.txt"]; f.State != StateDeleted {
		t.Fatalf("gone.txt: %+v", f)
	}
	if f := byPath["new name.txt"]; f.State != StateRenamed || f.OldPath != "old name.txt" {
		t.Fatalf("rename: %+v", f)
	}
	if f := byPath["tiếng việt.txt"]; f.State != StateAdded || f.Hunks[0].Lines[0].Text != "xin chào" {
		t.Fatalf("unicode/crlf: %+v", f)
	}
	if f := byPath["bin.dat"]; !f.Binary {
		t.Fatalf("binary: %+v", f)
	}
	if len(files) != 5 {
		t.Fatalf("want 5 files, got %d", len(files))
	}
	if files[0].Raw == "" || files[0].Raw[:10] != "diff --git" {
		t.Fatalf("raw not captured: %q", files[0].Raw)
	}
}

func TestParsePatchNoPhantomTrailingLine(t *testing.T) {
	raw := "diff --git a/f b/f\nindex 1..2 100644\n--- a/f\n+++ b/f\n@@ -1,2 +1,2 @@\n a\n-b\n+c\n"
	files := ParsePatch(raw)
	if len(files) != 1 || len(files[0].Hunks) != 1 {
		t.Fatalf("got %+v", files)
	}
	if n := len(files[0].Hunks[0].Lines); n != 3 {
		t.Fatalf("want 3 lines, got %d: %+v", n, files[0].Hunks[0].Lines)
	}
	if files[0].Raw != raw {
		t.Fatalf("raw mismatch")
	}
}

func TestParsePatchCombined(t *testing.T) {
	raw := "diff --cc m.txt\nindex 6dcce7d,7be73ce..6e5aa5d\n--- a/m.txt\n+++ b/m.txt\n@@@ -1,3 -1,3 +1,3 @@@\n  a\n- b\n -B\n -c\n++B2\n +C\n"
	fs := ParsePatch(raw)
	if len(fs) != 1 || fs[0].Path != "m.txt" || !fs[0].Combined || len(fs[0].Hunks) != 1 {
		t.Fatalf("files: %+v", fs)
	}
	h := fs[0].Hunks[0]
	if h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 3 {
		t.Errorf("hunk range: %+v", h)
	}
	kinds := []DiffLineKind{LineContext, LineDelete, LineDelete, LineDelete, LineAdd, LineAdd}
	prefixes := []string{"  ", "- ", " -", " -", "++", " +"}
	if len(h.Lines) != 6 {
		t.Fatalf("lines: %+v", h.Lines)
	}
	for i, l := range h.Lines {
		if l.Kind != kinds[i] || l.Prefix != prefixes[i] || l.OldLine != 0 {
			t.Errorf("line %d: %+v", i, l)
		}
	}
	if h.Lines[4].NewLine != 2 || h.Lines[5].NewLine != 3 {
		t.Errorf("new lines: %+v", h.Lines)
	}
}
