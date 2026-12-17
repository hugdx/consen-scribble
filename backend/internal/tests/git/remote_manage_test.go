package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fileURL(p string) string {
	s := filepath.ToSlash(p)
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return "file://" + s
}

func TestRemoteConfigFields(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	if err := r.AddRemote(ctx, "origin", "https://e.com/a.git"); err != nil {
		t.Fatal(err)
	}
	get := func() Remote {
		t.Helper()
		l, err := r.ListRemotes(ctx)
		if err != nil || len(l) != 1 {
			t.Fatalf("list: %v %v", l, err)
		}
		return l[0]
	}
	rm := get()
	if rm.PushURLSet || !reflect.DeepEqual(rm.FetchRefspecs, []string{"+refs/heads/*:refs/remotes/origin/*"}) {
		t.Fatalf("initial: %+v", rm)
	}
	if err := r.SetRemotePushURL(ctx, "origin", "ssh://e.com/p.git"); err != nil {
		t.Fatal(err)
	}
	if rm = get(); rm.PushURL != "ssh://e.com/p.git" || !rm.PushURLSet {
		t.Fatalf("set push: %+v", rm)
	}
	if err := r.SetRemotePushURL(ctx, "origin", ""); err != nil {
		t.Fatal(err)
	}
	if rm = get(); rm.PushURLSet || rm.PushURL != rm.FetchURL {
		t.Fatalf("clear push: %+v", rm)
	}
	if err := r.SetRemotePushURL(ctx, "origin", ""); err != nil {
		t.Fatalf("clear twice: %v", err)
	}
	want := []string{"+refs/heads/main:refs/remotes/origin/main", "+refs/tags/*:refs/tags/*"}
	if err := r.SetRemoteFetchRefspecs(ctx, "origin", []string{want[0], " ", want[1]}); err != nil {
		t.Fatal(err)
	}
	if rm = get(); !reflect.DeepEqual(rm.FetchRefspecs, want) {
		t.Fatalf("refspecs: %+v", rm.FetchRefspecs)
	}
	if err := r.SetRemoteFetchRefspecs(ctx, "origin", nil); err != nil {
		t.Fatal(err)
	}
	if err := r.SetRemoteFetchRefspecs(ctx, "origin", nil); err != nil {
		t.Fatalf("clear twice: %v", err)
	}
	if rm = get(); rm.FetchRefspecs == nil || len(rm.FetchRefspecs) != 0 {
		t.Fatalf("cleared: %#v", rm.FetchRefspecs)
	}
	if err := r.SetRemoteFetchRefspecs(ctx, "origin", want); err != nil {
		t.Fatal(err)
	}
	if rm = get(); !reflect.DeepEqual(rm.FetchRefspecs, want) {
		t.Fatalf("refspecs again: %+v", rm.FetchRefspecs)
	}
	if err := r.SetRemotePushURL(ctx, "", "x"); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := r.SetRemoteFetchRefspecs(ctx, "", nil); err == nil {
		t.Fatal("empty name accepted")
	}
}

func TestRemoteRenameUnicode(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	if err := a.Push(ctx, PushOptions{SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.RenameRemote(ctx, "origin", "ü-fork"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, a, "config", "--get", "branch.main.remote"); got != "ü-fork" {
		t.Fatalf("branch remote=%q", got)
	}
	mustGit(t, a, "rev-parse", "refs/remotes/ü-fork/main")
	if err := a.Fetch(ctx, FetchOptions{Remote: "ü-fork"}, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := a.ListRemotes(ctx)
	err := a.RenameRemote(ctx, "ü-fork", "my remote")
	if err == nil || !strings.Contains(err.Error(), "not a valid remote name") {
		t.Fatalf("invalid name: %v", err)
	}
	after, _ := a.ListRemotes(ctx)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("list changed: %+v -> %+v", before, after)
	}
	if err := a.RenameRemote(ctx, "", "x"); err == nil {
		t.Fatal("empty old name accepted")
	}
	if err := a.RenameRemote(ctx, "ü-fork", ""); err == nil {
		t.Fatal("empty new name accepted")
	}
}

func TestPruneRemote(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "branch", "gone")
	if err := a.Push(ctx, PushOptions{Branch: "main"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.Push(ctx, PushOptions{Branch: "gone"}, nil); err != nil {
		t.Fatal(err)
	}
	b := cloneOf(t, bare)
	if err := b.Fetch(ctx, FetchOptions{Remote: "origin"}, nil); err != nil {
		t.Fatal(err)
	}
	mustGit(t, b, "rev-parse", "refs/remotes/origin/gone")
	if err := a.DeleteRemoteBranches(ctx, []string{"origin/gone"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := b.PruneRemote(ctx, "origin", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := b.RunString(ctx, "rev-parse", "--verify", "-q", "refs/remotes/origin/gone"); err == nil {
		t.Fatal("origin/gone survived prune")
	}
	mustGit(t, b, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err := b.PruneRemote(ctx, "", nil); err == nil {
		t.Fatal("empty remote accepted")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := b.PruneRemote(cctx, "origin", nil); err != ErrCancelled {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestFetchUnshallow(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "one")
	commitFile(t, a, "f.txt", "2\n", "two")
	commitFile(t, a, "f.txt", "3\n", "three")
	mustGit(t, a, "branch", "-M", "main")
	if err := a.Push(ctx, PushOptions{SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "shallow")
	if err := (&Runner{}).Clone(ctx, CloneOptions{URL: fileURL(bare), Directory: dir, Depth: 1}, nil); err != nil {
		t.Fatal(err)
	}
	s := &Runner{Dir: dir}
	if sh, err := s.IsShallow(ctx); err != nil || !sh {
		t.Fatalf("shallow=%v %v", sh, err)
	}
	if n := mustGit(t, s, "rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("count=%s", n)
	}
	if err := s.Fetch(ctx, FetchOptions{Remote: "origin", Unshallow: true}, nil); err != nil {
		t.Fatal(err)
	}
	if sh, err := s.IsShallow(ctx); err != nil || sh {
		t.Fatalf("still shallow=%v %v", sh, err)
	}
	if n := mustGit(t, s, "rev-list", "--count", "HEAD"); n != "3" {
		t.Fatalf("count=%s", n)
	}
	if sh, err := newTestRepo(t).IsShallow(ctx); err != nil || sh {
		t.Fatalf("fresh repo shallow=%v %v", sh, err)
	}
}

func TestListRemoteBranches(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "branch", "feat/x")
	if err := a.Push(ctx, PushOptions{Branch: "main"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.Push(ctx, PushOptions{Branch: "feat/x"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{"origin", bare} {
		heads, err := a.ListRemoteBranches(ctx, remote)
		if err != nil {
			t.Fatal(err)
		}
		want := []RemoteHead{
			{Name: "feat/x", Hash: mustGit(t, a, "rev-parse", "feat/x")},
			{Name: "main", Hash: mustGit(t, a, "rev-parse", "main")},
		}
		got := map[RemoteHead]bool{}
		for _, h := range heads {
			got[h] = true
		}
		for _, w := range want {
			if !got[w] {
				t.Fatalf("remote %q: missing %+v in %+v", remote, w, heads)
			}
		}
		if len(heads) != 2 {
			t.Fatalf("remote %q: %+v", remote, heads)
		}
	}
	if _, err := a.ListRemoteBranches(ctx, ""); err == nil {
		t.Fatal("empty remote accepted")
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.ListRemoteBranches(cctx, "origin"); err != ErrCancelled {
		t.Fatalf("cancelled: %v", err)
	}
}

func TestRemoteSettersUnknownAndOddNames(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	if err := r.SetRemoteFetchRefspecs(ctx, "nope", []string{"+refs/heads/*:refs/remotes/nope/*"}); err == nil || !strings.Contains(err.Error(), "No such remote") {
		t.Fatalf("fetch refspecs unknown: %v", err)
	}
	if err := r.SetRemotePushURL(ctx, "nope", "ssh://e.com/p.git"); err == nil || !strings.Contains(err.Error(), "No such remote") {
		t.Fatalf("push url unknown: %v", err)
	}
	if err := r.SetRemotePushURL(ctx, "nope", ""); err == nil {
		t.Fatal("clearing push url of unknown remote accepted")
	}
	if out, _ := r.RunString(ctx, "config", "--get-regexp", `^remote\.`); out != "" {
		t.Fatalf("phantom config left behind: %q", out)
	}
	if out := mustGit(t, r, "remote"); out != "" {
		t.Fatalf("phantom remote: %q", out)
	}
	mustGit(t, r, "config", "remote.my remote.url", "https://e.com/s.git") // space: only reachable via config
	for _, name := range []string{"my.fork", "my remote"} {
		if name == "my.fork" {
			if err := r.AddRemote(ctx, name, "https://e.com/d.git"); err != nil {
				t.Fatal(err)
			}
		}
		spec := "+refs/heads/main:refs/remotes/x/main"
		if err := r.SetRemotePushURL(ctx, name, "ssh://e.com/p.git"); err != nil {
			t.Fatalf("%s push: %v", name, err)
		}
		if err := r.SetRemoteFetchRefspecs(ctx, name, []string{spec}); err != nil {
			t.Fatalf("%s fetch: %v", name, err)
		}
		l, _ := r.ListRemotes(ctx)
		found := false
		for _, rm := range l {
			if rm.Name == name {
				found = true
				if !rm.PushURLSet || rm.PushURL != "ssh://e.com/p.git" || !reflect.DeepEqual(rm.FetchRefspecs, []string{spec}) {
					t.Fatalf("%s: %+v", name, rm)
				}
			}
		}
		if !found {
			t.Fatalf("%s missing in %+v", name, l)
		}
	}
}
