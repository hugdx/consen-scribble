package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

var mmark = func(c string) string { return strings.Repeat(c, MergeMarkerSize) }

// mergeConflict merges "feature" into main with one conflicted file. hasBase
// false makes an add/add conflict. setup runs before the first commit.
func mergeConflict(t *testing.T, path, base, ours, theirs string, hasBase bool, setup ...func(*Runner)) *Runner {
	t.Helper()
	r := newTestRepo(t)
	for _, f := range setup {
		f(r)
	}
	writeFile(t, r, "init.txt", "init\n")
	if hasBase {
		writeFile(t, r, path, base)
	}
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "base")
	mustGit(t, r, "checkout", "-q", "-b", "feature")
	writeFile(t, r, path, theirs)
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "feature")
	mustGit(t, r, "checkout", "-q", "main")
	writeFile(t, r, path, ours)
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "main")
	res, err := r.Merge(context.Background(), MergeOptions{Branch: "feature"})
	if err != nil || res.Success {
		t.Fatalf("merge: %v %+v", err, res)
	}
	return r
}

func TestParseMergeOutputTable(t *testing.T) {
	M := MergeMarkerSize
	conf := mmark("<") + " local\nL\n" + mmark("|") + " base\nB\n" + mmark("=") + "\nR\n" + mmark(">") + " remote\n"
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	cases := []struct {
		name string
		in   string
		want []MergeChunk
		err  string
	}{
		{"plain", "a\nb\n", []MergeChunk{{Text: "a\nb\n"}}, ""},
		{"empty", "", []MergeChunk{}, ""},
		{"conflict", "a\n" + conf + "z\n", []MergeChunk{{Text: "a\n"}, {Conflict: true, Local: "L\n", Base: "B\n", Remote: "R\n"}, {Text: "z\n"}}, ""},
		{"crlf", crlf("a\n" + conf + "z\n"), []MergeChunk{{Text: "a\r\n"}, {Conflict: true, Local: "L\r\n", Base: "B\r\n", Remote: "R\r\n"}, {Text: "z\r\n"}}, ""},
		{"adjacent", conf + conf, []MergeChunk{
			{Conflict: true, Local: "L\n", Base: "B\n", Remote: "R\n"},
			{Conflict: true, Local: "L\n", Base: "B\n", Remote: "R\n"}}, ""},
		{"empty local", mmark("<") + " local\n" + mmark("|") + " base\nB\n" + mmark("=") + "\nR\n" + mmark(">") + " remote\n",
			[]MergeChunk{{Conflict: true, Local: "", Base: "B\n", Remote: "R\n"}}, ""},
		{"git markers are text", "<<<<<<< x\nv\n=======\n>>>>>>> y\n", []MergeChunk{{Text: "<<<<<<< x\nv\n=======\n>>>>>>> y\n"}}, ""},
		{"unterminated", "a\n" + mmark("<") + " local\nL\n", nil, "unterminated conflict at line 2"},
		{"stray equals", mmark("=") + "\n", nil, "unexpected conflict marker at line 1"},
		{"no base section", mmark("<") + " local\nL\n" + mmark("=") + "\nR\n" + mmark(">") + " remote\n", nil, "unexpected conflict marker at line 3"},
	}
	for _, c := range cases {
		got, err := ParseMergeOutput(c.in, M)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%s: err = %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v, want %+v", c.name, got, err, c.want)
		}
	}
}

func TestMergeDocumentBasic(t *testing.T) {
	r := conflictRepo(t)
	d, err := r.MergeDocument(context.Background(), "both.txt")
	if err != nil || !d.Supported || d.Reason != "" || d.Conflicts != 1 || d.NoBase || d.Executable {
		t.Fatalf("%+v %v", d, err)
	}
	want := []MergeChunk{{Conflict: true, Local: "ours\n", Base: "base\n", Remote: "theirs\n"}}
	if !reflect.DeepEqual(d.Chunks, want) {
		t.Fatalf("chunks %+v", d.Chunks)
	}
}

func TestMergeDocumentCRLF(t *testing.T) {
	r := mergeConflict(t, "c.txt", "a\r\nb\r\nc\r\n", "a\r\nL\r\nc\r\n", "a\r\nR\r\nc\r\n", true, func(r *Runner) {
		mustGit(t, r, "config", "core.autocrlf", "false")
		writeFile(t, r, ".gitattributes", "* -text\n")
	})
	d, err := r.MergeDocument(context.Background(), "c.txt")
	if err != nil || !d.Supported {
		t.Fatalf("%+v %v", d, err)
	}
	want := []MergeChunk{{Text: "a\r\n"}, {Conflict: true, Local: "L\r\n", Base: "b\r\n", Remote: "R\r\n"}, {Text: "c\r\n"}}
	if !reflect.DeepEqual(d.Chunks, want) {
		t.Fatalf("chunks %+v", d.Chunks)
	}
}

func TestMergeDocumentNoFinalNewline(t *testing.T) {
	r := mergeConflict(t, "n.txt", "a\nb", "a\nL", "a\nR", true)
	d, err := r.MergeDocument(context.Background(), "n.txt")
	if err != nil || !d.Supported {
		t.Fatalf("%+v %v", d, err)
	}
	want := []MergeChunk{{Text: "a\n"}, {Conflict: true, Local: "L", Base: "b", Remote: "R"}}
	if !reflect.DeepEqual(d.Chunks, want) {
		t.Fatalf("chunks %+v", d.Chunks)
	}
}

func TestMergeDocumentAddAdd(t *testing.T) {
	r := mergeConflict(t, "new.txt", "", "x\n", "y\n", false)
	d, err := r.MergeDocument(context.Background(), "new.txt")
	if err != nil || !d.Supported || !d.NoBase || d.Conflicts != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	if len(d.Chunks) != 1 || d.Chunks[0].Base != "" || d.Chunks[0].Local != "x\n" || d.Chunks[0].Remote != "y\n" {
		t.Fatalf("chunks %+v", d.Chunks)
	}
}

func TestMergeDocumentUnsupported(t *testing.T) {
	ctx := context.Background()
	check := func(name string, r *Runner, path, reason string) {
		t.Helper()
		d, err := r.MergeDocument(ctx, path)
		if err != nil || d.Supported || d.Reason != reason || d.Chunks == nil {
			t.Errorf("%s: %+v %v, want reason %q", name, d, err, reason)
		}
	}
	check("deleted", conflictRepo(t), "delLocal.txt", "The file was deleted on one side.")
	check("binary", mergeConflict(t, "b.bin", "base\n", "o\x00urs\n", "theirs\n", true), "b.bin", "The file is binary.")
	check("large", mergeConflict(t, "big.txt", "base\n", strings.Repeat("x", 4<<20)+"\n", "theirs\n", true), "big.txt", "The file is larger than 4 MiB.")
	check("latin1", mergeConflict(t, "l.txt", "x\n", "caf\xe9 1\n", "caf\xe9 2\n", true), "l.txt", "The file is not UTF-8 text.")
	check("markers", mergeConflict(t, "m.txt", "x\n", mmark("<")+" x\n", "y\n", true), "m.txt", "The file contains lines that look like conflict markers.")
	if runtime.GOOS != "windows" {
		r := newTestRepo(t)
		writeFile(t, r, "l", "base\n")
		mustGit(t, r, "add", "-A")
		mustGit(t, r, "commit", "-q", "-m", "base")
		mustGit(t, r, "checkout", "-q", "-b", "feature")
		os.Remove(filepath.Join(r.Dir, "l"))
		if err := os.Symlink("b", filepath.Join(r.Dir, "l")); err != nil {
			t.Fatal(err)
		}
		mustGit(t, r, "add", "-A")
		mustGit(t, r, "commit", "-q", "-m", "feature")
		mustGit(t, r, "checkout", "-q", "main")
		os.Remove(filepath.Join(r.Dir, "l"))
		if err := os.Symlink("a", filepath.Join(r.Dir, "l")); err != nil {
			t.Fatal(err)
		}
		mustGit(t, r, "add", "-A")
		mustGit(t, r, "commit", "-q", "-m", "main")
		if res, err := r.Merge(ctx, MergeOptions{Branch: "feature"}); err != nil || res.Success {
			t.Fatalf("merge %v %+v", err, res)
		}
		check("symlink", r, "l", "The file is a symbolic link.")
	}
}

func TestMergeDocumentNotConflicted(t *testing.T) {
	r := conflictRepo(t)
	_, err := r.MergeDocument(context.Background(), "init.txt")
	if err == nil || err.Error() != "init.txt has no merge conflict" {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveMergeResult(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	if err := r.SaveMergeResult(ctx, "both.txt", "merged\n", false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, r, "both.txt"); got != "merged\n" {
		t.Fatalf("file %q", got)
	}
	if cs, _ := r.Conflicts(ctx); len(cs) != 3 {
		t.Fatalf("conflicts %+v", cs)
	}
	if err := r.SaveMergeResult(ctx, "both.txt", "merged2\n", true); err != nil {
		t.Fatal(err)
	}
	cs, _ := r.Conflicts(ctx)
	for _, c := range cs {
		if c.Path == "both.txt" {
			t.Fatal("still conflicted")
		}
	}
	if got := mustGit(t, r, "show", ":both.txt"); got != "merged2" {
		t.Fatalf("index %q", got)
	}
}

func TestSaveMergeResultExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	r := mergeConflict(t, "run.sh", "base\n", "ours\n", "theirs\n", true)
	// Make the local stage executable: redo the merge with a chmod on main.
	mustGit(t, r, "merge", "--abort")
	if err := os.Chmod(filepath.Join(r.Dir, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "commit", "-q", "-a", "-m", "chmod")
	if res, err := r.Merge(context.Background(), MergeOptions{Branch: "feature"}); err != nil || res.Success {
		t.Fatalf("merge %v %+v", err, res)
	}
	full := filepath.Join(r.Dir, "run.sh")
	os.Remove(full)
	d, err := r.MergeDocument(context.Background(), "run.sh")
	if err != nil || !d.Executable {
		t.Fatalf("%+v %v", d, err)
	}
	if err := r.SaveMergeResult(context.Background(), "run.sh", "x\n", false); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(full); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v %v", st, err)
	}
}

func TestSaveMergeResultRefusesResolvedPath(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	if err := r.ResolveConflictsWith(ctx, []string{"both.txt"}, "local"); err != nil {
		t.Fatal(err)
	}
	err := r.SaveMergeResult(ctx, "both.txt", "merged\n", true)
	if err == nil || err.Error() != "both.txt is no longer in conflict; the result was not saved" {
		t.Fatalf("err = %v", err)
	}
	if got := readFile(t, r, "both.txt"); got != "ours\n" {
		t.Fatalf("file %q", got)
	}
}

func TestSaveMergeResultPathCheck(t *testing.T) {
	r := conflictRepo(t)
	for p, want := range map[string]string{
		"../x": "path is outside the repository",
		"-x":   `invalid path "-x"`,
		"":     "empty path",
	} {
		err := r.SaveMergeResult(context.Background(), p, "x\n", false)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", p, err, want)
		}
	}
}

func TestMergeDocumentCRLFNoFinalNewline(t *testing.T) {
	r := mergeConflict(t, "c.txt", "a\r\nb", "a\r\nL", "a\r\nR", true, func(r *Runner) {
		writeFile(t, r, ".gitattributes", "* -text\n")
	})
	d, err := r.MergeDocument(context.Background(), "c.txt")
	if err != nil || !d.Supported {
		t.Fatalf("%+v %v", d, err)
	}
	want := []MergeChunk{{Text: "a\r\n"}, {Conflict: true, Local: "L", Base: "b", Remote: "R"}}
	if !reflect.DeepEqual(d.Chunks, want) {
		t.Fatalf("chunks %+v", d.Chunks)
	}
}

// Choosing the local side everywhere and saving gives ours back byte for byte.
func TestMergeDocumentRoundTripLocal(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string][3]string{
		"lf":            {"a\nb\nc\n", "a\nL\nc\n", "a\nR\nc\n"},
		"lf no final":   {"a\nb", "a\nL", "a\nR"},
		"crlf no final": {"a\r\nb", "a\r\nL", "a\r\nR"},
		"crlf":          {"a\r\nb\r\nc\r\n", "a\r\nL\r\nc\r\n", "a\r\nR\r\nc\r\n"},
	} {
		r := mergeConflict(t, "f.txt", c[0], c[1], c[2], true, func(r *Runner) {
			writeFile(t, r, ".gitattributes", "* -text\n")
		})
		d, err := r.MergeDocument(ctx, "f.txt")
		if err != nil || !d.Supported {
			t.Fatalf("%s: %+v %v", name, d, err)
		}
		var sb strings.Builder
		for _, ch := range d.Chunks {
			if ch.Conflict {
				sb.WriteString(ch.Local)
			} else {
				sb.WriteString(ch.Text)
			}
		}
		if err := r.SaveMergeResult(ctx, "f.txt", sb.String(), false); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, r, "f.txt"); got != c[1] {
			t.Errorf("%s: got %q want %q", name, got, c[1])
		}
	}
}

func TestSaveMergeResultReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only handling is covered by the mode check on Unix")
	}
	r := conflictRepo(t)
	full := filepath.Join(r.Dir, "both.txt")
	if err := os.Chmod(full, 0o444); err != nil {
		t.Fatal(err)
	}
	err := r.SaveMergeResult(context.Background(), "both.txt", "x\n", false)
	if err == nil || !strings.Contains(err.Error(), "the file is read-only") {
		t.Fatalf("err = %v", err)
	}
	ents, _ := os.ReadDir(r.Dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".consen-merge-") {
			t.Fatalf("stray temp file %s", e.Name())
		}
	}
}

func TestSaveMergeResultMissingFolder(t *testing.T) {
	r := mergeConflict(t, "sub/f.txt", "base\n", "ours\n", "theirs\n", true)
	if err := os.RemoveAll(filepath.Join(r.Dir, "sub")); err != nil {
		t.Fatal(err)
	}
	err := r.SaveMergeResult(context.Background(), "sub/f.txt", "x\n", false)
	if err == nil || err.Error() != "the folder of sub/f.txt no longer exists; the result was not saved" {
		t.Fatalf("err = %v", err)
	}
}

func TestMergeDocumentSubmodule(t *testing.T) {
	r := newTestRepo(t)
	base := commitFile(t, r, "a.txt", "1\n", "one")
	mustGit(t, r, "checkout", "-q", "-b", "feature")
	theirs := commitFile(t, r, "a.txt", "2\n", "two")
	mustGit(t, r, "checkout", "-q", "main")
	ours := commitFile(t, r, "a.txt", "3\n", "three")
	_ = base
	_ = ours
	// Different gitlinks for "sub" on the two branches.
	mustGit(t, r, "update-index", "--add", "--cacheinfo", "160000,"+mustGit(t, r, "rev-parse", "HEAD~1")+",sub")
	mustGit(t, r, "commit", "-q", "-m", "link main")
	mustGit(t, r, "checkout", "-q", "feature")
	mustGit(t, r, "update-index", "--add", "--cacheinfo", "160000,"+theirs+",sub")
	mustGit(t, r, "commit", "-q", "-m", "link feature")
	mustGit(t, r, "checkout", "-q", "main")
	_, _ = r.Merge(context.Background(), MergeOptions{Branch: "feature"})
	d, err := r.MergeDocument(context.Background(), "sub")
	if err != nil || d.Supported || d.Reason != "The conflict is in a submodule." {
		t.Fatalf("%+v %v", d, err)
	}
}
