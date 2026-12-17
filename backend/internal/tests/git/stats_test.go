package gittests

import (
	"context"
	"errors"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

func unixUTC(y int, m time.Month, d, h int) int64 {
	return time.Date(y, m, d, h, 0, 0, 0, time.UTC).Unix()
}

// statsRepo builds the 4-commit fixture (no c1) from preflight ruling R21.
func statsRepo(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitAt(t, r, "a.go", "a\nb\nc\n", "alice 1", "Alice", "alice@x", unixUTC(2026, 1, 5, 10))
	writeFile(t, r, "img.bin", "ab\x00cd\n")
	writeFile(t, r, "vendor/v.go", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n")
	mustGit(t, r, "add", "--", "img.bin", "vendor/v.go")
	commitAt(t, r, "b.py", "x\ny\n", "bob 1", "Bob", "bob@x", unixUTC(2026, 1, 7, 10))
	commitAt(t, r, "a.go", "a\nB\nc\n", "alice 2", "Alice", "alice@x", unixUTC(2026, 1, 20, 10))
	commitAt(t, r, "src/test/x_test.go", "1\n2\n3\n4\n", "alice 3", "Alice", "alice@x", unixUTC(2026, 1, 21, 10))
	return r
}

func TestAuthorStats(t *testing.T) {
	r := statsRepo(t)
	ctx := context.Background()
	got, err := r.AuthorStats(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []AuthorCount{{Name: "Alice", Email: "alice@x", Commits: 3}, {Name: "Bob", Email: "bob@x", Commits: 1}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v want %+v", got, want)
	}

	// notes and stash commits do not count under "all branches"
	mustGit(t, r, "notes", "add", "-m", "n", "HEAD")
	writeFile(t, r, "a.go", "changed\n")
	mustGit(t, r, "stash", "push", "-q")
	got, err = r.AuthorStats(ctx, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("all: got %+v want %+v", got, want)
	}

	writeFile(t, r, ".mailmap", "Robert <bob@x> Bob <bob@x>\n")
	got, err = r.AuthorStats(ctx, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Name != "Robert" || got[1].Email != "bob@x" || got[1].Commits != 1 {
		t.Fatalf("mailmap: %+v", got)
	}
	if got[0] != want[0] {
		t.Fatalf("mailmap changed Alice: %+v", got[0])
	}
}

func findLang(ls []LanguageLines, name string) (LanguageLines, bool) {
	for _, l := range ls {
		if l.Language == name {
			return l, true
		}
	}
	return LanguageLines{}, false
}

func TestLinesByLanguage(t *testing.T) {
	r := statsRepo(t)
	ctx := context.Background()
	got, err := r.LinesByLanguage(ctx, LinesOptions{IgnoreDirs: []string{"vendor"}})
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := findLang(got, "Go"); !ok || g.Files != 2 || g.Lines != 7 || g.TestLines != 4 {
		t.Fatalf("Go: %+v in %+v", g, got)
	}
	if p, ok := findLang(got, "Python"); !ok || p.Files != 1 || p.Lines != 2 || p.TestLines != 0 {
		t.Fatalf("Python: %+v", p)
	}
	if len(got) != 2 {
		t.Fatalf("img.bin must not count: %+v", got)
	}
	if got[0].Language != "Go" {
		t.Fatalf("not sorted by lines: %+v", got)
	}

	all, err := r.LinesByLanguage(ctx, LinesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if g, _ := findLang(all, "Go"); g.Lines != 17 {
		t.Fatalf("Go without ignore: %+v", g)
	}

	py, err := r.LinesByLanguage(ctx, LinesOptions{Extensions: []string{".py"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(py) != 1 || py[0].Language != "Python" {
		t.Fatalf("extension filter: %+v", py)
	}

	// unknown extension is labelled by itself when asked for
	unk, err := r.LinesByLanguage(ctx, LinesOptions{Extensions: []string{".bin"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(unk) != 0 { // binary content is skipped even then
		t.Fatalf("binary: %+v", unk)
	}

	r2 := newTestRepo(t)
	commitFile(t, r2, "noeol.go", "x", "m")
	commitFile(t, r2, "n.zzz", "a\nb\n", "m2")
	got, err = r2.LinesByLanguage(ctx, LinesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Lines != 1 {
		t.Fatalf("noeol: %+v", got)
	}
	got, _ = r2.LinesByLanguage(ctx, LinesOptions{Extensions: []string{".ZZZ"}})
	if len(got) != 1 || got[0].Language != ".zzz" || got[0].Lines != 2 {
		t.Fatalf("unknown ext label: %+v", got)
	}
}

func TestLanguageForExtension(t *testing.T) {
	for ext, want := range map[string]string{".go": "Go", ".h": "C", ".hpp": "C++", ".tsx": "TypeScript", ".mjs": "JavaScript", ".fs": "F#", ".vb": "Visual Basic", ".zzz": ""} {
		if got := LanguageForExtension(ext); got != want {
			t.Errorf("%s: got %q want %q", ext, got, want)
		}
	}
}

func TestImpact(t *testing.T) {
	r := statsRepo(t)
	ctx := context.Background()
	d, err := r.Impact(ctx, ImpactOptions{Bucket: "week"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Buckets) != 3 || d.Buckets[0] != unixUTC(2026, 1, 5, 0) || d.Buckets[1] != unixUTC(2026, 1, 12, 0) {
		t.Fatalf("buckets: %v", d.Buckets)
	}
	if d.Commits != 4 || len(d.Authors) != 2 {
		t.Fatalf("data: %+v", d)
	}
	a := d.Authors[0]
	if a.Name != "Alice" || a.Commits != 3 || a.Added != 8 || a.Deleted != 1 {
		t.Fatalf("alice: %+v", a)
	}
	if len(a.Points) != 2 || a.Points[0].Bucket != 0 || a.Points[1].Bucket != 2 {
		t.Fatalf("alice points: %+v", a.Points)
	}
	if d.Buckets[2] != unixUTC(2026, 1, 19, 0) {
		t.Fatalf("Buckets[2] = %d, want 2026-01-19", d.Buckets[2])
	}
	// alice: a.go +3 (week 0); a.go +1 -1 and the 4-line test file (week 2)
	if a.Points[0] != (ImpactPoint{Bucket: 0, Commits: 1, Added: 3}) || a.Points[1] != (ImpactPoint{Bucket: 2, Commits: 2, Added: 5, Deleted: 1}) {
		t.Fatalf("alice point values: %+v", a.Points)
	}
	b := d.Authors[1]
	// binary counts 0; b.py 2 + vendor 10
	if b.Name != "Bob" || b.Commits != 1 || b.Added != 12 || b.Deleted != 0 {
		t.Fatalf("bob: %+v", b)
	}
	if len(b.Points) != 1 || b.Points[0] != (ImpactPoint{Bucket: 0, Commits: 1, Added: 12}) {
		t.Fatalf("bob points: %+v", b.Points)
	}

	m, err := r.Impact(ctx, ImpactOptions{Bucket: "month"}, nil)
	if err != nil || len(m.Buckets) != 1 || m.Buckets[0] != unixUTC(2026, 1, 1, 0) {
		t.Fatalf("month: %+v %v", m, err)
	}

	if _, err := r.Impact(ctx, ImpactOptions{Bucket: "day"}, nil); err == nil || err.Error() != `invalid bucket "day"` {
		t.Fatalf("bucket err: %v", err)
	}

	s, err := r.Impact(ctx, ImpactOptions{Bucket: "week", Since: "2026-01-15"}, nil)
	if err != nil || s.Commits != 2 {
		t.Fatalf("since: %+v %v", s, err)
	}
	al, err := r.Impact(ctx, ImpactOptions{Bucket: "week", All: true}, nil)
	if err != nil || al.Commits != 4 {
		t.Fatalf("all: %+v %v", al, err)
	}
}

func TestImpactMergeAddsNothing(t *testing.T) {
	r := newTestRepo(t)
	commitAt(t, r, "a.txt", "1\n", "base", "Alice", "alice@x", unixUTC(2026, 1, 5, 10))
	mustGit(t, r, "checkout", "-q", "-b", "side")
	commitAt(t, r, "s.txt", "1\n2\n", "side", "Alice", "alice@x", unixUTC(2026, 1, 6, 10))
	mustGit(t, r, "checkout", "-q", "main")
	commitAt(t, r, "m.txt", "1\n", "main", "Alice", "alice@x", unixUTC(2026, 1, 7, 10))
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge", "side")
	d, err := r.Impact(context.Background(), ImpactOptions{Bucket: "week"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Authors) != 1 {
		t.Fatalf("authors: %+v", d.Authors)
	}
	if d.Commits != 3 || d.Authors[0].Added != 4 || d.Authors[0].Commits != 3 {
		t.Fatalf("merge counted: %+v", d)
	}
}

func TestImpactCancel(t *testing.T) {
	r := newTestRepo(t)
	manyCommits(t, r, 1100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var lines []string
	_, err := r.Impact(ctx, ImpactOptions{Bucket: "week"}, func(s string) {
		lines = append(lines, s)
		cancel()
	})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v (lines %v)", err, lines)
	}
	if len(lines) == 0 || lines[0] != "Read 1000 commits" {
		t.Fatalf("progress: %v", lines)
	}
	noProcs(t, r.Dir)
}

func TestReleaseNotes(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	if tag, err := r.LatestTag(ctx); err != nil || tag != "" {
		t.Fatalf("no commits: %q %v", tag, err)
	}
	commitFile(t, r, "a", "1", "c1")
	commitFile(t, r, "a", "2", "c2")
	if tag, err := r.LatestTag(ctx); err != nil || tag != "" {
		t.Fatalf("no tags: %q %v", tag, err)
	}
	mustGit(t, r, "tag", "v1")
	commitFile(t, r, "a", "3", "c3")
	writeFile(t, r, "a", "4")
	mustGit(t, r, "add", "--", "a")
	mustGit(t, r, "commit", "-q", "-m", "c4", "-m", "line1\n\nline2")
	if tag, err := r.LatestTag(ctx); err != nil || tag != "v1" {
		t.Fatalf("latest: %q %v", tag, err)
	}

	res, err := r.ReleaseNotes(ctx, "v1", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 2 || res.Truncated {
		t.Fatalf("lines: %+v", res)
	}
	if res.Lines[0].Subject != "c4" || res.Lines[1].Subject != "c3" {
		t.Fatalf("order: %+v", res.Lines)
	}
	l := res.Lines[0]
	if l.Body != "line1\n\nline2" || l.Author != "Test User" || len(l.ShortHash) < 7 || len(l.Hash) != len(res.Lines[1].Hash) || l.Date == 0 {
		t.Fatalf("line: %+v", l)
	}
	if res.Lines[1].Body != "" {
		t.Fatalf("body: %q", res.Lines[1].Body)
	}

	all, err := r.ReleaseNotes(ctx, "", "v1", true)
	if err != nil || len(all.Lines) != 2 {
		t.Fatalf("to only: %+v %v", all, err)
	}
	if _, err := r.ReleaseNotes(ctx, "-x", "", false); err == nil || err.Error() != `invalid revision "-x"` {
		t.Fatalf("err: %v", err)
	}
	if _, err := r.ReleaseNotes(ctx, "", "-x", false); err == nil || err.Error() != `invalid revision "-x"` {
		t.Fatalf("to -x: %v", err)
	}
	if _, err := r.ReleaseNotes(ctx, "v1", "-x", true); err == nil || err.Error() != `invalid revision "-x"` {
		t.Fatalf("from + to -x: %v", err)
	}
}

func TestLinesByLanguageConflict(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "c.go", "1\n2\n3\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "side")
	commitFile(t, r, "c.go", "1\nside\n3\n", "side")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "c.go", "1\nmain\n3\n", "main")
	if _, err := r.RunString(context.Background(), "merge", "side"); err == nil {
		t.Fatal("expected conflict")
	}
	got, err := r.LinesByLanguage(context.Background(), LinesOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Files != 1 || got[0].Lines != 7 {
		t.Fatalf("conflicted file counted wrongly: %+v", got)
	}
}

func TestStatsUnbornHead(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	a, err := r.AuthorStats(ctx, false, false)
	if err != nil || a == nil || len(a) != 0 {
		t.Fatalf("AuthorStats: %v %v", a, err)
	}
	d, err := r.Impact(ctx, ImpactOptions{Bucket: "week"}, nil)
	if err != nil || d.Authors == nil || d.Buckets == nil || d.Commits != 0 {
		t.Fatalf("Impact: %+v %v", d, err)
	}
	n, err := r.ReleaseNotes(ctx, "", "", false)
	if err != nil || n.Lines == nil || len(n.Lines) != 0 {
		t.Fatalf("ReleaseNotes: %+v %v", n, err)
	}
}

// Item 10: a cancelled run on an unborn branch is a cancel, not an empty result.
func TestImpactCancelledUnborn(t *testing.T) {
	r := newTestRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Impact(ctx, ImpactOptions{Bucket: "week"}, nil); !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v, want ErrCancelled", err)
	}
}

// Item 11: only "no tags" means no tag; other exit-128 failures are errors.
func TestLatestTagErrors(t *testing.T) {
	ctx := context.Background()
	nr := &Runner{Dir: t.TempDir()}
	if tag, err := nr.LatestTag(ctx); err == nil {
		t.Errorf("non-repository: tag %q, err nil", tag)
	}
}

func TestLatestTagOrphanWithTags(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "first")
	mustGit(t, r, "tag", "v1")
	mustGit(t, r, "checkout", "-q", "--orphan", "fresh")
	tag, err := r.LatestTag(ctx)
	if err != nil || tag != "" {
		t.Fatalf("orphan branch: tag %q, err %v; want \"\", nil", tag, err)
	}
}
