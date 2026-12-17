package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDifftool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell difftool command")
	}
	r := newTestRepo(t)
	log := filepath.Join(t.TempDir(), "dt.log")
	mustGit(t, r, "config", "difftool.fake.cmd",
		"printf '%s|%s\\n' \"$(cat \"$LOCAL\")\" \"$(cat \"$REMOTE\")\" >> '"+log+"'")
	c1 := commitFile(t, r, "a.txt", "1\n", "c1")
	c2 := commitFile(t, r, "a.txt", "2\n", "c2")
	readLog := func() string { b, _ := os.ReadFile(log); return string(b) }

	if err := r.RunDifftool(bctx, DifftoolOptions{Base: c1, Target: c2, Path: "a.txt", Tool: "fake"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(), "1|2") {
		t.Fatalf("log = %q", readLog())
	}
	writeFile(t, r, "a.txt", "3\n")
	if err := r.RunDifftool(bctx, DifftoolOptions{Path: "a.txt", Tool: "fake"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(), "2|3") {
		t.Fatalf("log = %q", readLog())
	}
	if err := r.RunDifftool(bctx, DifftoolOptions{Path: "a.txt"}); err == nil || !strings.Contains(err.Error(), "no difftool") {
		t.Fatalf("expected no difftool error, got %v", err)
	}
	mustGit(t, r, "config", "diff.tool", "fake")
	if got := r.DefaultDifftool(bctx); got != "fake" {
		t.Fatalf("DefaultDifftool = %q", got)
	}
	tools, err := r.ListDifftools(bctx)
	if err != nil || len(tools) == 0 || tools[0] != "fake" {
		t.Fatalf("ListDifftools = %v, %v", tools, err)
	}
	if err := r.RunDifftool(bctx, DifftoolOptions{Path: "a.txt", Tool: "x;rm"}); err == nil {
		t.Fatal("expected error for invalid tool name")
	}
}
