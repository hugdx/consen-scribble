package gittests

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

// bigBlob returns n deterministic pseudo-random bytes, which do not compress.
func bigBlob(n int) string {
	b := make([]byte, n)
	rand.New(rand.NewSource(1)).Read(b)
	return string(b)
}

func TestLargeFiles(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	const path = "dir ố/big.bin"
	c2 := commitFile(t, r, path, bigBlob(2<<20), "add big")
	if err := os.Remove(filepath.Join(r.Dir, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "remove big")
	c3 := mustGit(t, r, "rev-parse", "HEAD")
	want := mustGit(t, r, "rev-parse", c2+":"+path)

	var lines []string
	res, err := r.LargeFiles(ctx, 1<<20, func(l string) { lines = append(lines, l) })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Blobs) != 1 || res.Truncated {
		t.Fatalf("result = %+v", res)
	}
	b := res.Blobs[0]
	if b.Path != path || b.Size != 2<<20 || b.DiskSize <= 0 || b.Hash != want {
		t.Errorf("blob = %+v, want hash %s", b, want)
	}
	if len(lines) == 0 || lines[0] != "Scanning objects…" {
		t.Errorf("progress lines = %v", lines)
	}

	res, err = r.LargeFiles(ctx, 3<<20, nil)
	if err != nil || res.Blobs == nil || len(res.Blobs) != 0 {
		t.Errorf("3 MB threshold: %+v, %v", res, err)
	}
	if _, err := r.LargeFiles(ctx, 0, nil); err == nil || err.Error() != "minimum size must be positive" {
		t.Errorf("minBytes 0: err = %v", err)
	}

	commits, err := r.BlobCommits(ctx, want, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range commits {
		got = append(got, c.Hash)
		if c.ShortHash == "" || c.Date <= 0 || c.Subject == "" {
			t.Errorf("incomplete commit %+v", c)
		}
	}
	sort.Strings(got)
	exp := []string{c2, c3}
	sort.Strings(exp)
	if strings.Join(got, ",") != strings.Join(exp, ",") {
		t.Errorf("BlobCommits = %v, want %v", got, exp)
	}
	if one, err := r.BlobCommits(ctx, want, 1); err != nil || len(one) != 1 {
		t.Errorf("limit 1: %v, %v", one, err)
	}
	if _, err := r.BlobCommits(ctx, "-x", 5); err == nil {
		t.Error("option-like hash accepted")
	}

	// An unreachable large blob is listed without a path.
	h := mustGitStdin(t, r, bigBlob(1<<20+5), "hash-object", "-w", "--stdin")
	res, err = r.LargeFiles(ctx, 1<<20, nil)
	if err != nil || len(res.Blobs) != 2 {
		t.Fatalf("with unreachable: %+v, %v", res, err)
	}
	if res.Blobs[0].Hash != want || res.Blobs[1].Hash != h || res.Blobs[1].Path != "" {
		t.Errorf("blobs = %+v", res.Blobs)
	}
}

func TestLargeFilesCap(t *testing.T) {
	old := LargeFilesCap
	LargeFilesCap = 2
	defer func() { LargeFilesCap = old }()
	r := oneCommit(t)
	commitFile(t, r, "s.bin", bigBlob(1<<20+10), "small")
	commitFile(t, r, "m.bin", bigBlob(1<<20+2000), "medium")
	commitFile(t, r, "l.bin", bigBlob(1<<20+9000), "large")
	res, err := r.LargeFiles(context.Background(), 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Blobs) != 2 {
		t.Fatalf("result = %+v", res)
	}
	if res.Blobs[0].Path != "l.bin" || res.Blobs[1].Path != "m.bin" {
		t.Errorf("blobs = %+v", res.Blobs)
	}
}

func TestLargeFilesCancel(t *testing.T) {
	r := oneCommit(t)
	commitFile(t, r, "big.bin", bigBlob(1<<20+1), "big")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := r.LargeFiles(ctx, 1<<20, func(string) { cancel() })
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v, want ErrCancelled", err)
	}
	noProcs(t, r.Dir)
}

// Item 28: cancel while the second stream (rev-list --objects) is the one running.
func TestLargeFilesCancelFindingPaths(t *testing.T) {
	r := oneCommit(t)
	commitFile(t, r, "big.bin", bigBlob(1<<20+1), "big")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var lines []string
	_, err := r.LargeFiles(ctx, 1<<20, func(l string) {
		lines = append(lines, l)
		if strings.HasPrefix(l, "Finding paths") {
			cancel()
		}
	})
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("err = %v, want ErrCancelled (lines %v)", err, lines)
	}
	noProcs(t, r.Dir)
}

// Item 12: a non-positive cap must not panic, and a huge BlobCommits limit is accepted.
func TestLargeFilesCapNonPositive(t *testing.T) {
	old := LargeFilesCap
	defer func() { LargeFilesCap = old }()
	r := oneCommit(t)
	commitFile(t, r, "big.bin", bigBlob(1<<20+1), "big")
	for _, c := range []int{0, -5} {
		LargeFilesCap = c
		res, err := r.LargeFiles(context.Background(), 1<<20, nil)
		if err != nil || len(res.Blobs) != 1 || res.Truncated {
			t.Errorf("cap %d: %+v %v", c, res, err)
		}
	}
	h := mustGit(t, r, "rev-parse", "HEAD:big.bin")
	cs, err := r.BlobCommits(context.Background(), h, 1<<30)
	if err != nil || len(cs) != 1 {
		t.Errorf("BlobCommits huge limit: %+v %v", cs, err)
	}
}
