package clitests

import (
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	. "consen-scribble/internal/cli"
)

// abs builds an absolute path that is valid on the running OS.
func abs(p string) string {
	if runtime.GOOS == "windows" {
		p = "C:" + p
	}
	return filepath.FromSlash(p)
}

func in(rel string) string { return filepath.Join(abs("/w/repo"), filepath.FromSlash(rel)) }

func isDirFn(p string) bool {
	switch p {
	case abs("/w/repo"), abs("/w/other"), abs("/w/repo/sub"):
		return true
	}
	return false
}

type okRow struct {
	name string
	args []string
	want Invocation
}

func okRows() []okRow {
	repo := abs("/w/repo")
	return []okRow{
		{"none", []string{}, Invocation{}},
		{"browse", []string{"browse"}, Invocation{Command: "browse", Dir: repo}},
		{"browse rel", []string{"browse", filepath.FromSlash("../other")}, Invocation{Command: "browse", Dir: abs("/w/other")}},
		{"commit trailing slash", []string{"commit", abs("/w/other/")}, Invocation{Command: "commit", Dir: abs("/w/other")}},
		{"bare folder", []string{abs("/w/other")}, Invocation{Command: "browse", Dir: abs("/w/other")}},
		{"blame", []string{"blame", filepath.FromSlash("sub/a b.txt")}, Invocation{Command: "blame", File: in("sub/a b.txt"), Dir: in("sub")}},
		{"filehistory dashdash", []string{"filehistory", "--", "-x.txt"}, Invocation{Command: "filehistory", File: in("-x.txt"), Dir: repo}},
		{"unicode", []string{"blame", "ố.txt"}, Invocation{Command: "blame", File: in("ố.txt"), Dir: repo}},
		{"psn", []string{"-psn_0_12345", "browse"}, Invocation{Command: "browse", Dir: repo}},
		{"mergetool", []string{"mergetool"}, Invocation{Command: "mergeconflicts", Dir: repo}},
		{"clone", []string{"clone", "git@github.com:o/r.git"}, Invocation{Command: "clone", URL: "git@github.com:o/r.git", Dir: repo}},
		{"clone bare", []string{"clone"}, Invocation{Command: "clone", Dir: repo}},
		{"init", []string{"init", "new"}, Invocation{Command: "init", Dir: in("new")}},
		{"help --help", []string{"--help"}, Invocation{Help: true}},
		{"help -h", []string{"-h"}, Invocation{Help: true}},
		{"help word", []string{"help"}, Invocation{Help: true}},
		{"version", []string{"--version"}, Invocation{Version: true}},
		{"stash", []string{"stash"}, Invocation{Command: "stash", Dir: repo}},
	}
}

func TestParseTable(t *testing.T) {
	cwd := abs("/w/repo")
	for _, r := range okRows() {
		t.Run(r.name, func(t *testing.T) {
			got, err := Parse(r.args, cwd, isDirFn)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != r.want {
				t.Fatalf("got %+v, want %+v", got, r.want)
			}
		})
	}
}

func TestParseCwdOverride(t *testing.T) {
	got, err := Parse([]string{"--cwd=" + abs("/w/other"), "browse", "."}, abs("/elsewhere"), isDirFn)
	if err != nil || got != (Invocation{Command: "browse", Dir: abs("/w/other")}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	// after -psn_ is dropped, --cwd is still at index 0
	got, err = Parse([]string{"-psn_0_1", "--cwd=" + abs("/w/other"), "browse"}, abs("/elsewhere"), isDirFn)
	if err != nil || got.Dir != abs("/w/other") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseErrors(t *testing.T) {
	cwd := abs("/w/repo")
	rows := []struct {
		args []string
		msg  string
	}{
		{[]string{"Browse"}, `unknown command "Browse"`},
		{[]string{"frobnicate"}, `unknown command "frobnicate"`},
		{[]string{"-x"}, `unknown option "-x"`},
		{[]string{"blame"}, "blame needs a file"},
		{[]string{"browse", "a", "b"}, "too many arguments"},
		{[]string{"filehistory", "--"}, "filehistory needs a file"},
		{[]string{"--cwd=rel", "browse"}, "invalid --cwd"},
		{[]string{"--cwd=", "browse"}, "invalid --cwd"},
		{[]string{"browse", "--cwd=/x"}, `unknown option "--cwd=/x"`},
		{[]string{"browse", "-x"}, `unknown option "-x"`},
	}
	for _, r := range rows {
		_, err := Parse(r.args, cwd, isDirFn)
		ue, ok := err.(*UsageError)
		if !ok {
			t.Fatalf("%v: want *UsageError, got %T %v", r.args, err, err)
		}
		if ue.Msg != r.msg || ue.Error() != r.msg {
			t.Fatalf("%v: got %q, want %q", r.args, ue.Msg, r.msg)
		}
	}
}

func TestForwardArgs(t *testing.T) {
	cwd := abs("/w/repo")
	if got := ForwardArgs(nil, cwd); len(got) != 0 {
		t.Fatalf("nil args: %v", got)
	}
	if got := ForwardArgs([]string{}, cwd); len(got) != 0 {
		t.Fatalf("empty args: %v", got)
	}
	got := ForwardArgs([]string{"-psn_0_1", "browse", "x"}, cwd)
	want := []string{"--cwd=" + cwd, "browse", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, r := range okRows() {
		if len(r.args) == 0 {
			continue
		}
		a, errA := Parse(r.args, cwd, isDirFn)
		b, errB := Parse(ForwardArgs(r.args, cwd), abs("/elsewhere"), isDirFn)
		if errA != nil || errB != nil || a != b {
			t.Fatalf("%s: direct %+v %v, forwarded %+v %v", r.name, a, errA, b, errB)
		}
	}
}

func TestUsage(t *testing.T) {
	for _, s := range []string{"consen-scribble", "browse", "mergeconflicts", "filehistory", "exit"} {
		if !strings.Contains(Usage, s) {
			t.Fatalf("Usage lacks %q", s)
		}
	}
	if strings.Contains(Usage, "--cwd") {
		t.Fatal("--cwd must not be documented")
	}
}
