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

const submoduleLogPatch = "Submodule sub ố contains untracked content\n" +
	"Submodule sub ố 1111111..2222222:\n" +
	"  > second\n" +
	"  > first\n" +
	"Submodule other 3333333..4444444 (rewind):\n" +
	"  < gone\n" +
	"  > new\n" +
	"Submodule new one 0000000...5555555 (new submodule)\n" +
	"Submodule old 6666666...0000000 (submodule deleted)\n" +
	"Submodule gone 7777777...8888888 (commits not present)\n" +
	"diff --git a/f.txt b/f.txt\n" +
	"index 6a69f92..35c5fe5 100644\n" +
	"--- a/f.txt\n" +
	"+++ b/f.txt\n" +
	"@@ -1 +1,2 @@\n" +
	" f\n" +
	"+x\n"

func TestParsePatchSubmoduleLog(t *testing.T) {
	files := ParsePatch(submoduleLogPatch)
	if len(files) != 6 {
		t.Fatalf("files = %d, want 6: %+v", len(files), files)
	}
	sub := files[0]
	if sub.Path != "sub ố" || sub.OldPath != "sub ố" || !sub.Submodule || sub.State != StateModified || len(sub.Hunks) != 2 {
		t.Fatalf("sub = %+v", sub)
	}
	if h := sub.Hunks[0]; h.Header != "Submodule sub ố contains untracked content" || len(h.Lines) != 0 {
		t.Errorf("hunk 0 = %+v", h)
	}
	h := sub.Hunks[1]
	if h.Header != "Submodule sub ố 1111111..2222222:" || len(h.Lines) != 2 ||
		h.Lines[0] != (DiffLine{Kind: LineContext, Text: "> second"}) || h.Lines[1] != (DiffLine{Kind: LineContext, Text: "> first"}) {
		t.Errorf("hunk 1 = %+v", h)
	}
	if want := "Submodule sub ố contains untracked content\nSubmodule sub ố 1111111..2222222:\n  > second\n  > first\n"; sub.Raw != want {
		t.Errorf("raw = %q", sub.Raw)
	}
	other := files[1]
	if other.Path != "other" || !other.Submodule || other.State != StateModified || len(other.Hunks) != 1 ||
		len(other.Hunks[0].Lines) != 2 || other.Hunks[0].Lines[0].Text != "< gone" || other.Hunks[0].Lines[1].Text != "> new" {
		t.Errorf("other = %+v", other)
	}
	if f := files[2]; f.Path != "new one" || !f.Submodule || f.State != StateAdded {
		t.Errorf("new = %+v", f)
	}
	if f := files[3]; f.Path != "old" || !f.Submodule || f.State != StateDeleted {
		t.Errorf("old = %+v", f)
	}
	if f := files[4]; f.Path != "gone" || !f.Submodule || f.State != StateModified || len(f.Hunks) != 1 || len(f.Hunks[0].Lines) != 0 {
		t.Errorf("gone = %+v", f)
	}
	f := files[5]
	if f.Path != "f.txt" || f.Submodule || len(f.Hunks) != 1 || len(f.Hunks[0].Lines) != 2 {
		t.Errorf("f.txt = %+v", f)
	}
}

func TestParsePatchSubmoduleAfterFile(t *testing.T) {
	raw := "diff --git a/f.txt b/f.txt\n--- a/f.txt\n+++ b/f.txt\n@@ -1 +1,2 @@\n f\n+x\n" +
		"Submodule s 1111111..2222222:\n  > one\n"
	files := ParsePatch(raw)
	if len(files) != 2 {
		t.Fatalf("files = %+v", files)
	}
	if f := files[0]; f.Submodule || len(f.Hunks) != 1 || len(f.Hunks[0].Lines) != 2 {
		t.Errorf("file = %+v", f)
	}
	if s := files[1]; !s.Submodule || s.Path != "s" || len(s.Hunks) != 1 || len(s.Hunks[0].Lines) != 1 || s.Hunks[0].Lines[0].Text != "> one" {
		t.Errorf("sub = %+v", s)
	}
}

func TestParsePatchSubmoduleMergedStateFollowsLaterLine(t *testing.T) {
	raw := "Submodule n contains modified content\nSubmodule n 0000000...5555555 (new submodule)\n" +
		"Submodule d contains modified content\nSubmodule d 6666666...0000000 (submodule deleted)\n"
	files := ParsePatch(raw)
	if len(files) != 2 {
		t.Fatalf("files = %+v", files)
	}
	if files[0].Path != "n" || files[0].State != StateAdded || len(files[0].Hunks) != 2 {
		t.Errorf("n = %+v, want state added with 2 hunks", files[0])
	}
	if files[1].Path != "d" || files[1].State != StateDeleted || len(files[1].Hunks) != 2 {
		t.Errorf("d = %+v, want state deleted with 2 hunks", files[1])
	}
}
