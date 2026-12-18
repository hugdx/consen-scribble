package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func findBranch(t *testing.T, r *Runner, name string) Branch {
	t.Helper()
	list, err := r.ListBranches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range list {
		if b.Name == name && !b.IsRemote {
			return b
		}
	}
	t.Fatalf("branch %q not found", name)
	return Branch{}
}

func TestUpstreamSetUnsetGone(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "push", "-q", "origin", "main", "main:topic")
	mustGit(t, a, "fetch", "-q", "origin")
	mustGit(t, a, "branch", "-q", "local-x")

	if err := a.SetUpstream(ctx, "local-x", "origin/topic"); err != nil {
		t.Fatal(err)
	}
	if got := findBranch(t, a, "local-x").Upstream; got != "origin/topic" {
		t.Fatalf("upstream=%q", got)
	}
	if err := a.UnsetUpstream(ctx, "local-x"); err != nil {
		t.Fatal(err)
	}
	if got := findBranch(t, a, "local-x").Upstream; got != "" {
		t.Fatalf("upstream after unset=%q", got)
	}
	if err := a.SetUpstream(ctx, "local-x", "origin/nope"); err == nil {
		t.Fatal("expected error for unknown upstream")
	}
	if err := a.SetUpstream(ctx, "", "origin/topic"); err == nil {
		t.Fatal("expected error for empty branch")
	}
	if err := a.SetUpstream(ctx, "local-x", ""); err == nil {
		t.Fatal("expected error for empty upstream")
	}

	// gone upstream
	mustGit(t, a, "switch", "-q", "--track", "-c", "topic", "origin/topic")
	other := cloneOf(t, bare)
	mustGit(t, other, "push", "-q", "origin", ":topic")
	if err := a.Fetch(ctx, FetchOptions{Prune: true}, nil); err != nil {
		t.Fatal(err)
	}
	if !findBranch(t, a, "topic").UpstreamGone {
		t.Fatal("topic should have a gone upstream")
	}
	if findBranch(t, a, "main").UpstreamGone {
		t.Fatal("main must not be gone")
	}
	st, err := a.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Upstream != "origin/topic" || !st.UpstreamGone || st.Ahead != 0 || st.Behind != 0 {
		t.Fatalf("status: %+v", st)
	}
	mustGit(t, a, "switch", "-q", "main")
	st, _ = a.Status(ctx)
	if st.UpstreamGone {
		t.Fatalf("main status must not be gone: %+v", st)
	}
}

func TestDeleteBranches(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "1\n", "c1")
	mustGit(t, r, "branch", "merged")
	mustGit(t, r, "switch", "-q", "-c", "wip")
	commitFile(t, r, "g.txt", "2\n", "extra")
	mustGit(t, r, "switch", "-q", "main")

	res, err := r.DeleteBranches(ctx, []string{"merged", "wip", "nope", "main"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Deleted, []string{"merged"}) {
		t.Fatalf("deleted=%v", res.Deleted)
	}
	byName := map[string]BranchDeleteFailure{}
	for _, f := range res.Failed {
		byName[f.Name] = f
	}
	if len(res.Failed) != 3 {
		t.Fatalf("failed=%+v", res.Failed)
	}
	if f := byName["wip"]; !f.Unmerged || f.Error == "" {
		t.Fatalf("wip: %+v", f)
	}
	if f := byName["nope"]; f.Unmerged || !strings.Contains(f.Error, "not found") {
		t.Fatalf("nope: %+v", f)
	}
	if f := byName["main"]; f.Unmerged || f.Error == "" {
		t.Fatalf("main: %+v", f)
	}
	res, err = r.DeleteBranches(ctx, []string{"wip"}, true)
	if err != nil || !reflect.DeepEqual(res.Deleted, []string{"wip"}) || res.Failed == nil || len(res.Failed) != 0 {
		t.Fatalf("force: %+v %v", res, err)
	}
	if _, err := r.DeleteBranches(ctx, nil, false); err == nil {
		t.Fatal("expected error for empty list")
	}
}

func TestMergedBranches(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "1\n", "c1")
	mustGit(t, r, "branch", "merged")
	mustGit(t, r, "switch", "-q", "-c", "wip")
	commitFile(t, r, "g.txt", "2\n", "extra")
	mustGit(t, r, "switch", "-q", "main")

	got, err := r.MergedBranches(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	has := func(l []string, n string) bool {
		for _, x := range l {
			if x == n {
				return true
			}
		}
		return false
	}
	if !has(got, "main") || !has(got, "merged") || has(got, "wip") {
		t.Fatalf("merged into HEAD: %v", got)
	}
	got, err = r.MergedBranches(ctx, "wip")
	if err != nil || !has(got, "main") || !has(got, "merged") || !has(got, "wip") {
		t.Fatalf("merged into wip: %v %v", got, err)
	}
	if _, err := r.MergedBranches(ctx, "-x"); err == nil {
		t.Fatal("expected error for -x")
	}
}

func gitMinorAtLeast(t *testing.T, major, minor int) bool {
	t.Helper()
	out, err := exec.Command("git", "--version").Output()
	if err != nil {
		return false
	}
	var ma, mi int
	fields := strings.Fields(string(out))
	if len(fields) < 3 {
		return false
	}
	fmt.Sscanf(fields[2], "%d.%d", &ma, &mi)
	return ma > major || (ma == major && mi >= minor)
}

func TestVerifyTag(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "1\n", "c1")
	mustGit(t, r, "tag", "lt")
	mustGit(t, r, "tag", "-a", "at", "-m", "annotated")

	v, err := r.VerifyTag(ctx, "lt")
	if err != nil || v.Valid || !strings.Contains(v.Output, "non-tag object") {
		t.Fatalf("lt: %+v %v", v, err)
	}
	v, err = r.VerifyTag(ctx, "at")
	if err != nil || v.Valid || !strings.Contains(v.Output, "no signature found") {
		t.Fatalf("at: %+v %v", v, err)
	}
	if v, err := r.VerifyTag(ctx, "nope"); err == nil && v.Valid {
		t.Fatalf("nope valid: %+v", v)
	}
	if _, err := r.VerifyTag(ctx, ""); err == nil {
		t.Fatal("expected error for empty name")
	}

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}
	if !gitMinorAtLeast(t, 2, 34) {
		t.Skip("git < 2.34 cannot sign with ssh")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "k")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Skipf("ssh-keygen failed: %v %s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	allowed := filepath.Join(dir, "allowed")
	if err := os.WriteFile(allowed, []byte("test@example.com "+string(pub)), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "config", "gpg.format", "ssh")
	mustGit(t, r, "config", "user.signingkey", key+".pub")
	mustGit(t, r, "config", "gpg.ssh.allowedSignersFile", allowed)
	mustGit(t, r, "config", "user.email", "test@example.com")
	mustGit(t, r, "tag", "-s", "st", "-m", "signed")
	v, err = r.VerifyTag(ctx, "st")
	if err != nil || !v.Valid || !strings.Contains(v.Output, "Good") {
		t.Fatalf("st: %+v %v", v, err)
	}
}
