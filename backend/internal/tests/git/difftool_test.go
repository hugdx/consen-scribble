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

func TestDifftoolExitCodeAndModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell difftool command")
	}
	r := newTestRepo(t)
	log := filepath.Join(t.TempDir(), "dt.log")
	mustGit(t, r, "config", "difftool.fake.cmd",
		"printf '%s|%s\\n' \"$(basename \"$LOCAL\")\" \"$(basename \"$REMOTE\")\" >> '"+log+"'")
	mustGit(t, r, "config", "difftool.bad.cmd", "exit 3")
	commitFile(t, r, "a.txt", "1\n", "c1")
	commitFile(t, r, "a.txt", "2\n", "c2")
	readLog := func() string { b, _ := os.ReadFile(log); return string(b) }

	writeFile(t, r, "a.txt", "3\n")
	if err := r.RunDifftool(bctx, DifftoolOptions{Path: "a.txt", Tool: "bad"}); err == nil {
		t.Fatal("expected an error when the tool exits non-zero")
	}

	// No Tool: the configured default (--gui) is used.
	mustGit(t, r, "config", "diff.tool", "fake")
	if err := r.RunDifftool(bctx, DifftoolOptions{Path: "a.txt"}); err != nil || readLog() == "" {
		t.Fatalf("default tool: %v, log %q", err, readLog())
	}

	// Cached: staged changes vs HEAD.
	mustGit(t, r, "add", "a.txt")
	before := len(readLog())
	if err := r.RunDifftool(bctx, DifftoolOptions{Cached: true, Path: "a.txt", Tool: "fake"}); err != nil || len(readLog()) <= before {
		t.Fatalf("cached: %v, log %q", err, readLog())
	}

	// Whole diff (--dir-diff) runs the tool once on the two trees.
	before = len(readLog())
	if err := r.RunDifftool(bctx, DifftoolOptions{Cached: true, Tool: "fake"}); err != nil || len(readLog()) <= before {
		t.Fatalf("dir-diff: %v, log %q", err, readLog())
	}

	// OldPath: a staged rename is shown as one rename when both pathspecs are given.
	mustGit(t, r, "mv", "a.txt", "b.txt")
	before = len(readLog())
	if err := r.RunDifftool(bctx, DifftoolOptions{Cached: true, Path: "b.txt", OldPath: "a.txt", Tool: "fake"}); err != nil {
		t.Fatal(err)
	}
	if got := readLog()[before:]; !strings.Contains(got, "b.txt") {
		t.Fatalf("rename log = %q", got)
	}
}

func TestParseToolHelp(t *testing.T) {
	out := "'git difftool --tool=<tool>' may be set to one of the following:\n" +
		"\t\tbc\n\t\tvimdiff\n\t\tmine.cmd\n\tuser-defined:\n\t\tfake.cmd\n\n" +
		"The following tools are valid, but not currently available:\n\t\taraxis\n"
	got := strings.Join(ParseToolHelp(out), ",")
	if got != "bc,vimdiff,mine,fake" {
		t.Fatalf("got %q", got)
	}
}
