package gittests

import (
	. "consen-scribble/internal/git"

	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestGrepFiles(t *testing.T) {
	r := newTestRepo(t)
	writeFile(t, r, "ố -x.txt", "foo bar\nBaz\n")
	writeFile(t, r, "b.txt", "-x flag\nbaz qux\n")
	writeFile(t, r, "bin.dat", "baz\x00bin")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "init")

	cases := []struct {
		name    string
		rev     string
		pattern string
		o       GrepOptions
		want    []GrepHit
	}{
		{"icase", "HEAD", "baz", GrepOptions{IgnoreCase: true}, []GrepHit{{Path: "b.txt", Line: 2, Text: "baz qux"}, {Path: "ố -x.txt", Line: 2, Text: "Baz"}}},
		{"regex", "HEAD", "^ba", GrepOptions{Regex: true}, []GrepHit{{Path: "b.txt", Line: 2, Text: "baz qux"}}},
		{"fixed dash", "HEAD", "-x", GrepOptions{}, []GrepHit{{Path: "b.txt", Line: 1, Text: "-x flag"}}},
	}
	for _, c := range cases {
		res, err := r.GrepFiles(bctx, c.rev, c.pattern, c.o)
		if err != nil || res.Truncated || !reflect.DeepEqual(res.Hits, c.want) {
			t.Fatalf("%s: %v %+v", c.name, err, res)
		}
	}

	writeFile(t, r, "b.txt", "baz now\n")
	res, err := r.GrepFiles(bctx, "", "now", GrepOptions{})
	if err != nil || !reflect.DeepEqual(res.Hits, []GrepHit{{Path: "b.txt", Line: 1, Text: "baz now"}}) {
		t.Fatalf("worktree: %v %+v", err, res)
	}
	res, err = r.GrepFiles(bctx, "", "nomatch", GrepOptions{})
	if err != nil || res.Hits == nil || len(res.Hits) != 0 {
		t.Fatalf("nomatch: %v %+v", err, res)
	}
	if _, err := r.GrepFiles(bctx, "HEAD", "(", GrepOptions{Regex: true}); err == nil {
		t.Fatal("bad regex should fail")
	}
	if _, err := r.GrepFiles(bctx, "HEAD", "", GrepOptions{}); err == nil {
		t.Fatal("empty pattern should fail")
	}
	if _, err := r.GrepFiles(bctx, "-x", "a", GrepOptions{}); err == nil {
		t.Fatal("option-like rev should fail")
	}
}

func TestGrepTruncates(t *testing.T) {
	r := newTestRepo(t)
	var sb strings.Builder
	for i := 0; i < 1200; i++ {
		fmt.Fprintf(&sb, "hit %d\n", i)
	}
	commitFile(t, r, "big.txt", sb.String(), "big")
	res, err := r.GrepFiles(bctx, "HEAD", "hit", GrepOptions{})
	if err != nil || len(res.Hits) != MaxGrepHits || !res.Truncated {
		t.Fatalf("%v %d %v", err, len(res.Hits), res.Truncated)
	}
}

func TestGrepIgnoresColumnConfig(t *testing.T) {
	r := newTestRepo(t)
	writeFile(t, r, "a.txt", "hello world\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "init")
	mustGit(t, r, "config", "grep.column", "true")
	res, err := r.GrepFiles(bctx, "HEAD", "world", GrepOptions{})
	if err != nil || !reflect.DeepEqual(res.Hits, []GrepHit{{Path: "a.txt", Line: 1, Text: "hello world"}}) {
		t.Fatalf("%v %+v", err, res)
	}
}
