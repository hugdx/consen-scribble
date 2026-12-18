package gittests

import (
	"strings"
	"testing"
)

// The patch bodies below are what frontend buildLinePatch emits for the same
// fixture (frontend/tests/hunkPatch.test.ts). ApplyPatch uses --recount, so
// the @@ counts are not validated; this test proves the line content applies
// to the index as intended.
func TestLinePatchShapesApply(t *testing.T) {
	const name = "ố -x.txt"
	r := newTestRepo(t)
	commitFile(t, r, name, "1\n2\n3\n4\n5\n", "c1")
	writeFile(t, r, name, "1\nTWO\n3\n5\nsix\n")

	header := func(staged bool) string {
		fd, err := r.WorkingDiff(bctx, name, staged)
		if err != nil || len(fd.Hunks) != 1 {
			t.Fatalf("diff: %v hunks=%d", err, len(fd.Hunks))
		}
		return fd.Raw[:strings.Index(fd.Raw, "\n@@")+1]
	}
	check := func(label, path, want string) {
		t.Helper()
		if got := mustGit(t, r, "show", ":"+path); got != want {
			t.Errorf("%s: index %q = %q, want %q", label, path, got, want)
		}
	}

	// F1: forward, stage the deletion of "4".
	body := "@@ -1,5 +1,4 @@\n 1\n 2\n 3\n-4\n 5\n"
	if err := r.ApplyPatch(bctx, header(false)+body, true, false); err != nil {
		t.Fatalf("F1: %v", err)
	}
	check("F1", name, "1\n2\n3\n5")
	mustGit(t, r, "reset", "-q")

	// F2: forward, stage the addition of "TWO".
	body = "@@ -1,5 +1,6 @@\n 1\n 2\n+TWO\n 3\n 4\n 5\n"
	if err := r.ApplyPatch(bctx, header(false)+body, true, false); err != nil {
		t.Fatalf("F2: %v", err)
	}
	check("F2", name, "1\n2\nTWO\n3\n4\n5")
	mustGit(t, r, "reset", "-q")

	// R1: the whole file is staged; unstage only the added "six".
	if err := r.Stage(bctx, []string{name}); err != nil {
		t.Fatal(err)
	}
	body = "@@ -1,4 +1,5 @@\n 1\n TWO\n 3\n 5\n+six\n"
	if err := r.ApplyPatch(bctx, header(true)+body, true, true); err != nil {
		t.Fatalf("R1: %v", err)
	}
	check("R1", name, "1\nTWO\n3\n5")

	// N1: untracked file, stage only the middle line (header keeps "new file mode").
	writeFile(t, r, "new.txt", "x\ny\nz\n")
	fd, err := r.WorkingDiff(bctx, "new.txt", false)
	if err != nil || len(fd.Hunks) != 1 {
		t.Fatalf("N1 diff: %v", err)
	}
	if err := r.ApplyPatch(bctx, fd.Raw[:strings.Index(fd.Raw, "\n@@")+1]+"@@ -0,0 +1,1 @@\n+y\n", true, false); err != nil {
		t.Fatalf("N1: %v", err)
	}
	check("N1", "new.txt", "y")

	// N2: staged new file; unstage "q" with the rewritten (non-creating) header.
	writeFile(t, r, "new2.txt", "p\nq\n")
	mustGit(t, r, "add", "--", "new2.txt")
	patch := "diff --git a/new2.txt b/new2.txt\n--- a/new2.txt\n+++ b/new2.txt\n@@ -1,1 +1,2 @@\n p\n+q\n"
	if err := r.ApplyPatch(bctx, patch, true, true); err != nil {
		t.Fatalf("N2: %v", err)
	}
	check("N2", "new2.txt", "p")

	// Noeol shapes: HEAD "1\n2" (no final newline), worktree "1\n3" (same).
	const noeol = "\\ No newline at end of file\n"
	r2 := newTestRepo(t)
	commitFile(t, r2, "ne.txt", "1\n2", "c1")
	writeFile(t, r2, "ne.txt", "1\n3")
	fd2, err := r2.WorkingDiff(bctx, "ne.txt", false)
	if err != nil || len(fd2.Hunks) != 1 {
		t.Fatalf("noeol diff: %v", err)
	}
	h2 := fd2.Raw[:strings.Index(fd2.Raw, "\n@@")+1]
	// Stage only the deletion: marker follows its '-' line.
	if err := r2.ApplyPatch(bctx, h2+"@@ -1,2 +1,1 @@\n 1\n-2\n"+noeol, true, false); err != nil {
		t.Fatalf("noeol drop: %v", err)
	}
	if got := mustGit(t, r2, "show", ":ne.txt"); got != "1" {
		t.Errorf("noeol drop: index = %q", got)
	}
	mustGit(t, r2, "reset", "-q")
	// Allowed shape: '-' with marker followed by '+' with marker.
	if err := r2.ApplyPatch(bctx, h2+"@@ -1,2 +1,2 @@\n 1\n-2\n"+noeol+"+3\n"+noeol, true, false); err != nil {
		t.Fatalf("noeol pair: %v", err)
	}
	if got := mustGit(t, r2, "show", ":ne.txt"); got != "1\n3" {
		t.Errorf("noeol pair: index = %q", got)
	}
}
