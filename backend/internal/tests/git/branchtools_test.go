package gittests

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func obsoleteNames(t *testing.T, r *Runner, o ObsoleteOptions) []string {
	t.Helper()
	list, err := r.ObsoleteBranches(context.Background(), o)
	if err != nil {
		t.Fatalf("ObsoleteBranches(%+v): %v", o, err)
	}
	names := []string{}
	for _, b := range list {
		names = append(names, b.Name)
	}
	sort.Strings(names)
	return names
}

func eqStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	g := append([]string{}, got...)
	w := append([]string{}, want...)
	sort.Strings(g)
	sort.Strings(w)
	if strings.Join(g, "\x00") != strings.Join(w, "\x00") {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestObsoleteBranches(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	for _, b := range []string{"old", "feat/ố", "develop", "wtb"} {
		mustGit(t, r, "branch", b)
	}
	mustGit(t, r, "branch", "unmerged")
	mustGit(t, r, "branch", "rel")
	mustGit(t, r, "branch", "fb")
	// unmerged and rel get an extra commit each (HEAD returns to main).
	mustGit(t, r, "switch", "-q", "unmerged")
	commitFile(t, r, "u.txt", "u\n", "unmerged work")
	mustGit(t, r, "switch", "-q", "rel")
	commitFile(t, r, "rel.txt", "r\n", "rel work")
	mustGit(t, r, "branch", "-f", "fb", "rel")
	mustGit(t, r, "switch", "-q", "main")

	if _, err := r.AddWorktree(ctx, AddWorktreeOptions{Path: t.TempDir() + "/w", Branch: "wtb"}); err != nil {
		t.Fatal(err)
	}

	prot := "^(main|master|develop)$"
	// fb is not merged into HEAD (main); rel and unmerged neither.
	eqStrings(t, "obsolete", obsoleteNames(t, r, ObsoleteOptions{Protected: prot}), []string{"feat/ố", "old"})

	got, err := r.ObsoleteBranches(ctx, ObsoleteOptions{Protected: prot})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range got {
		if b.Remote || len(b.Hash) != 40 || b.Date <= 0 || b.Author != "Test User" || b.Subject != "c1" {
			t.Errorf("bad entry %+v", b)
		}
	}

	// Without a pattern develop is offered; the worktree branch and main never are.
	eqStrings(t, "no pattern", obsoleteNames(t, r, ObsoleteOptions{}), []string{"develop", "feat/ố", "old"})

	// gitflow branches are excluded even with Protected "".
	mustGit(t, r, "config", "gitflow.branch.develop", "feat/ố")
	eqStrings(t, "gitflow", obsoleteNames(t, r, ObsoleteOptions{}), []string{"develop", "old"})
	mustGit(t, r, "config", "--unset", "gitflow.branch.develop")

	// The target branch itself is never offered.
	eqStrings(t, "into rel", obsoleteNames(t, r, ObsoleteOptions{Into: "rel", Protected: prot}),
		[]string{"fb", "feat/ố", "old"})

	// Item 2: an alias of the target (heads/rel, rel^0, rel~0) must not list or delete it.
	for _, alias := range []string{"heads/rel", "rel^0", "rel~0"} {
		for _, n := range obsoleteNames(t, r, ObsoleteOptions{Into: alias}) {
			if n == "rel" {
				t.Errorf("Into %q lists the target rel", alias)
			}
		}
	}
	for _, alias := range []string{"heads/rel", "rel^0", "refs/heads/rel"} {
		res, err := r.DeleteMergedBranches(ctx, alias, []string{"rel"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Deleted) != 0 || len(res.Failed) != 1 || res.Failed[0].Error != "it is the target branch" {
			t.Errorf("DeleteMergedBranches into %q: %+v", alias, res)
		}
		if !r.RefExists(ctx, "refs/heads/rel") {
			t.Fatalf("rel was deleted through the alias %q", alias)
		}
	}

	// Age filter: every tip is new.
	eqStrings(t, "older", obsoleteNames(t, r, ObsoleteOptions{OlderThanDays: 3650}), []string{})
	// Item 3: a huge day count must not overflow into "everything is older".
	for _, d := range []int{1 << 40, 1<<63 - 1, 200000} {
		eqStrings(t, fmt.Sprintf("older %d", d), obsoleteNames(t, r, ObsoleteOptions{OlderThanDays: d}), []string{})
	}

	if _, err := r.ObsoleteBranches(ctx, ObsoleteOptions{Into: "-x"}); err == nil || !strings.Contains(err.Error(), "invalid revision") {
		t.Errorf("Into -x: %v", err)
	}
	if _, err := r.ObsoleteBranches(ctx, ObsoleteOptions{Protected: "("}); err == nil || !strings.HasPrefix(err.Error(), "invalid protected pattern") {
		t.Errorf("Protected (: %v", err)
	}
	if _, err := r.ObsoleteBranches(ctx, ObsoleteOptions{Remote: "nope"}); err == nil || err.Error() != `unknown remote "nope"` {
		t.Errorf("Remote nope: %v", err)
	}

	// Ruling R5: DeleteMergedBranches checks against Into, not HEAD.
	res, err := r.DeleteMergedBranches(ctx, "rel", []string{"fb", "unmerged"})
	if err != nil {
		t.Fatal(err)
	}
	eqStrings(t, "deleted", res.Deleted, []string{"fb"})
	if len(res.Failed) != 1 || res.Failed[0].Name != "unmerged" || !res.Failed[0].Unmerged ||
		res.Failed[0].Error != "not merged into rel" {
		t.Errorf("failed = %+v", res.Failed)
	}
	if r.RefExists(ctx, "refs/heads/fb") {
		t.Error("fb still exists")
	}
	if !r.RefExists(ctx, "refs/heads/unmerged") {
		t.Error("unmerged was deleted")
	}

	// Protected: current branch, the target, a worktree branch, gitflow branches.
	mustGit(t, r, "config", "gitflow.branch.master", "old")
	res, err = r.DeleteMergedBranches(ctx, "", []string{"main", "wtb", "old", "develop"})
	if err != nil {
		t.Fatal(err)
	}
	eqStrings(t, "deleted 2", res.Deleted, []string{"develop"})
	if len(res.Failed) != 3 {
		t.Errorf("failed = %+v", res.Failed)
	}
	for _, f := range res.Failed {
		if f.Unmerged {
			t.Errorf("%s flagged unmerged: %+v", f.Name, f)
		}
	}
	for _, b := range []string{"main", "wtb", "old"} {
		if !r.RefExists(ctx, "refs/heads/"+b) {
			t.Errorf("%s was deleted", b)
		}
	}
	// A glob or prefix must not match another branch.
	res, err = r.DeleteMergedBranches(ctx, "", []string{"feat/*"})
	if err != nil || len(res.Deleted) != 0 || len(res.Failed) != 1 {
		t.Errorf("glob: %+v %v", res, err)
	}
	if !r.RefExists(ctx, "refs/heads/feat/ố") {
		t.Error("feat/ố was deleted through a glob")
	}
	if _, err := r.DeleteMergedBranches(ctx, "", nil); err == nil || err.Error() != "no branch selected" {
		t.Errorf("empty: %v", err)
	}
	if _, err := r.DeleteMergedBranches(ctx, "-x", []string{"a"}); err == nil || !strings.Contains(err.Error(), "invalid revision") {
		t.Errorf("into -x: %v", err)
	}
}

func remoteClone(t *testing.T) *Runner {
	t.Helper()
	bare := newBare(t)
	r := cloneOf(t, bare)
	commitFile(t, r, "a.txt", "a\n", "init")
	mustGit(t, r, "push", "-q", "origin", "main")
	mustGit(t, r, "remote", "set-head", "origin", "main")
	return r
}

func TestObsoleteRemoteBranches(t *testing.T) {
	ctx := context.Background()
	r := remoteClone(t)
	mustGit(t, r, "push", "-q", "origin", "main:gone1")
	mustGit(t, r, "switch", "-q", "-c", "keep")
	commitFile(t, r, "k.txt", "k\n", "keep work")
	mustGit(t, r, "push", "-q", "origin", "keep")
	mustGit(t, r, "switch", "-q", "main")
	mustGit(t, r, "fetch", "-q", "origin")

	list, err := r.ObsoleteBranches(ctx, ObsoleteOptions{Into: "origin/main", Remote: "origin"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range list {
		switch b.Name {
		case "origin/gone1":
			found = b.Remote
		case "origin/HEAD", "origin/main", "origin/keep":
			t.Errorf("%s must not be offered", b.Name)
		}
		if strings.Contains(b.Name, "/") != b.Remote {
			t.Errorf("Remote flag wrong for %+v", b)
		}
	}
	if !found {
		t.Errorf("origin/gone1 missing: %+v", list)
	}

	// Protected applies to the part after the remote name.
	got := obsoleteNames(t, r, ObsoleteOptions{Into: "origin/main", Remote: "origin", Protected: "^gone1$"})
	for _, n := range got {
		if n == "origin/gone1" {
			t.Error("protected remote branch offered")
		}
	}
}

func TestCreateTrackingBranches(t *testing.T) {
	ctx := context.Background()
	r := remoteClone(t)
	mustGit(t, r, "push", "-q", "origin", "main:gone1")
	mustGit(t, r, "push", "-q", "origin", "main:keep")
	mustGit(t, r, "push", "-q", "origin", "main:a/b")
	mustGit(t, r, "fetch", "-q", "origin")
	mustGit(t, r, "branch", "keep")
	head := mustGit(t, r, "rev-parse", "HEAD")

	res, err := r.CreateTrackingBranches(ctx, "origin")
	if err != nil {
		t.Fatal(err)
	}
	eqStrings(t, "created", res.Created, []string{"a/b", "gone1"})
	skipped := map[string]string{}
	for _, s := range res.Skipped {
		skipped[s.Name] = s.Reason
	}
	const exists = "a local branch with this name exists"
	if skipped["keep"] != exists || skipped["main"] != exists {
		t.Errorf("skipped = %+v", res.Skipped)
	}
	if _, ok := skipped["HEAD"]; ok {
		t.Error("HEAD listed")
	}
	if got := mustGit(t, r, "rev-parse", "--abbrev-ref", "a/b@{upstream}"); got != "origin/a/b" {
		t.Errorf("upstream = %q", got)
	}
	if got := mustGit(t, r, "rev-parse", "HEAD"); got != head {
		t.Error("HEAD moved")
	}
	if mustGit(t, r, "rev-parse", "--abbrev-ref", "HEAD") != "main" {
		t.Error("branch changed")
	}

	if _, err := r.CreateTrackingBranches(ctx, "zzz"); err == nil || err.Error() != `unknown remote "zzz"` {
		t.Errorf("zzz: %v", err)
	}

	// A remote whose name contains '/'.
	bare := newBare(t)
	mustGit(t, r, "remote", "add", "team/x", bare)
	mustGit(t, r, "push", "-q", "team/x", "main:gone1")
	mustGit(t, r, "fetch", "-q", "team/x")
	mustGit(t, r, "branch", "-D", "gone1")
	res, err = r.CreateTrackingBranches(ctx, "team/x")
	if err != nil {
		t.Fatal(err)
	}
	eqStrings(t, "created team/x", res.Created, []string{"gone1"})
	if got := mustGit(t, r, "rev-parse", "--abbrev-ref", "gone1@{upstream}"); got != "team/x/gone1" {
		t.Errorf("upstream = %q", got)
	}
	// "team" is not a remote here, but a shorter remote must not claim team/x refs.
	// (`remote add` refuses the overlap, so write the config directly.)
	mustGit(t, r, "config", "remote.team.url", bare)
	mustGit(t, r, "config", "remote.team.fetch", "+refs/heads/*:refs/remotes/team/*")
	mustGit(t, r, "branch", "-D", "gone1")
	res, err = r.CreateTrackingBranches(ctx, "team")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range res.Created {
		if strings.HasPrefix(c, "x/") {
			t.Errorf("claimed a team/x ref: %q", c)
		}
	}
}
