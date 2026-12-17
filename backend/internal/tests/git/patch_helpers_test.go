package gittests

import (
	. "consen-scribble/internal/git"

	"fmt"
	"os"
	"strings"
	"testing"
)

// makePatches runs format-patch in src and returns the written file paths.
func makePatches(t *testing.T, src *Runner, rangeArgs ...string) []string {
	t.Helper()
	out := mustGit(t, src, append([]string{"format-patch", "--output-directory=" + t.TempDir()}, rangeArgs...)...)
	var res []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if l != "" {
			res = append(res, l)
		}
	}
	return res
}

// fiveCommits creates commits c1..c5, each appending "l<i>\n" to f.txt, and
// returns the repository with the hashes, oldest first.
func fiveCommits(t *testing.T) (*Runner, []string) {
	t.Helper()
	r := newTestRepo(t)
	var hashes []string
	content := ""
	for i := 1; i <= 5; i++ {
		content += fmt.Sprintf("l%d\n", i)
		hashes = append(hashes, commitFile(t, r, "f.txt", content, fmt.Sprintf("c%d", i)))
	}
	return r, hashes
}

// crlf copies a file converting "\n" to "\r\n".
func crlf(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n", "\r\n")
	if err := os.WriteFile(dst, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// patchTarget is a repository holding c1 (f.txt = "l1\n"), the same tree as the
// first commit of fiveCommits.
func patchTarget(t *testing.T) *Runner {
	t.Helper()
	b := newTestRepo(t)
	commitFile(t, b, "f.txt", "l1\n", "c1")
	return b
}

// conflictTarget is patchTarget plus a "conflict" commit that rewrites f.txt, so
// the patches of fiveCommits no longer apply.
func conflictTarget(t *testing.T) *Runner {
	t.Helper()
	b := patchTarget(t)
	commitFile(t, b, "f.txt", "zz\n", "conflict")
	return b
}

// amStopped returns a target repository with `git am` stopped on its first
// patch (it does not apply, no 3-way) and the patches c2..c5 (applying c2, c3).
func amStopped(t *testing.T) (b *Runner, ps []string) {
	t.Helper()
	a, h := fiveCommits(t)
	ps = makePatches(t, a, h[0]+".."+h[4])
	b = conflictTarget(t)
	res, err := b.ApplyPatches(bctx, ps[:2], ApplyPatchOptions{Am: true})
	if err != nil || !res.InProgress {
		t.Fatalf("ApplyPatches = %+v, %v; want a stopped am", res, err)
	}
	return b, ps
}

func lastSubjects(t *testing.T, r *Runner, n int) []string {
	t.Helper()
	return strings.Split(mustGit(t, r, "log", "--format=%s", fmt.Sprintf("-%d", n)), "\n")
}
