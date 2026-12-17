package gittests

import (
	"context"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func flowCfg() FlowConfig {
	return FlowConfig{Master: "main", Develop: "develop", Feature: "feature/", Release: "release/",
		Hotfix: "hotfix/", Support: "support/", VersionTag: "v"}
}

func flowRepo(t *testing.T) *Runner {
	t.Helper()
	r := oneCommit(t)
	if err := r.FlowInit(context.Background(), flowCfg()); err != nil {
		t.Fatal(err)
	}
	return r
}

func gitOut(t *testing.T, r *Runner, args ...string) string {
	t.Helper()
	out, err := r.RunString(context.Background(), args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func TestFlowInit(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	got, err := r.FlowGetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := flowCfg()
	want.Initialized = true
	if got != want {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
	if v := gitOut(t, r, "config", "--get", "gitflow.prefix.feature"); v != "feature/" {
		t.Fatalf("prefix.feature = %q", v)
	}
	if gitOut(t, r, "rev-parse", "refs/heads/develop") != gitOut(t, r, "rev-parse", "refs/heads/main") {
		t.Fatal("develop is not at main's tip")
	}
	if b := gitOut(t, r, "symbolic-ref", "--short", "HEAD"); b != "main" {
		t.Fatalf("HEAD = %q", b)
	}

	fresh := oneCommit(t)
	c, err := fresh.FlowGetConfig(ctx)
	if err != nil || c.Initialized || c.Master != "" {
		t.Fatalf("fresh config = %+v, %v", c, err)
	}

	bad := flowCfg()
	bad.Master = "nope"
	wantErr(t, fresh.FlowInit(ctx, bad), `branch "nope" does not exist; commit something first`)
	bad = flowCfg()
	bad.Develop = "main"
	wantErr(t, fresh.FlowInit(ctx, bad), "must be different")
	bad = flowCfg()
	bad.Release = bad.Feature
	wantErr(t, fresh.FlowInit(ctx, bad), "prefixes must be non-empty and different")
	bad = flowCfg()
	bad.Hotfix = ""
	wantErr(t, fresh.FlowInit(ctx, bad), "prefixes must be non-empty and different")
	if c, _ := fresh.FlowGetConfig(ctx); c.Initialized {
		t.Fatal("a failed init wrote the config")
	}
}

func TestFlowStartFinishFeature(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	b, err := r.FlowStart(ctx, "feature", "-x", "")
	if err != nil || b != "feature/-x" {
		t.Fatalf("start = %q, %v", b, err)
	}
	if cur := gitOut(t, r, "symbolic-ref", "--short", "HEAD"); cur != "feature/-x" {
		t.Fatalf("current = %q", cur)
	}
	commitFile(t, r, "f.txt", "f\n", "feature work")

	res, err := r.FlowFinish(ctx, "feature", "-x", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("finish = %+v, %v", res, err)
	}
	if !strings.Contains(res.Output, "Merged feature/-x into develop") || !strings.Contains(res.Output, "Deleted feature/-x") {
		t.Fatalf("output = %q", res.Output)
	}
	if cur := gitOut(t, r, "symbolic-ref", "--short", "HEAD"); cur != "develop" {
		t.Fatalf("current after finish = %q", cur)
	}
	if p := strings.Fields(gitOut(t, r, "log", "-1", "--format=%P", "develop")); len(p) != 2 {
		t.Fatalf("develop tip parents = %v, want a no-ff merge", p)
	}
	if r.RefExists(ctx, "refs/heads/feature/-x") {
		t.Fatal("feature branch still exists")
	}

	_, err = r.FlowStart(ctx, "bugfix", "y", "")
	wantErr(t, err, `unknown git-flow branch type "bugfix"`)
	_, err = r.FlowFinish(ctx, "bugfix", "y", FlowFinishOptions{})
	wantErr(t, err, `unknown git-flow branch type "bugfix"`)

	plain := oneCommit(t)
	_, err = plain.FlowStart(ctx, "feature", "a", "")
	wantErr(t, err, "git-flow is not initialized")
	_, err = plain.FlowFinish(ctx, "feature", "a", FlowFinishOptions{})
	wantErr(t, err, "git-flow is not initialized")

	// a base other than develop
	mustGit(t, r, "branch", "basept", "main")
	if _, err := r.FlowStart(ctx, "feature", "z", "basept"); err != nil {
		t.Fatal(err)
	}
	_, err = r.FlowFinish(ctx, "feature", "nothere", FlowFinishOptions{})
	wantErr(t, err, `branch "feature/nothere" does not exist`)
}

func TestFlowReleaseFinish(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "release", "1.0", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "rel.txt", "r\n", "release work")
	_, err := r.FlowStart(ctx, "release", "2.0", "")
	wantErr(t, err, "finish release/1.0 first")

	res, err := r.FlowFinish(ctx, "release", "1.0", FlowFinishOptions{TagMessage: "First"})
	if err != nil || !res.Success {
		t.Fatalf("finish = %+v, %v", res, err)
	}
	if gitOut(t, r, "cat-file", "-t", "v1.0") != "tag" {
		t.Fatal("v1.0 is not an annotated tag")
	}
	if m := gitOut(t, r, "tag", "-l", "--format=%(contents:subject)", "v1.0"); m != "First" {
		t.Fatalf("tag message = %q", m)
	}
	if gitOut(t, r, "rev-parse", "v1.0^{commit}") != gitOut(t, r, "rev-parse", "main") {
		t.Fatal("v1.0 does not point at main's tip")
	}
	if p := strings.Fields(gitOut(t, r, "log", "-1", "--format=%P", "main")); len(p) != 2 {
		t.Fatalf("main tip parents = %v", p)
	}
	mustGit(t, r, "merge-base", "--is-ancestor", "main", "develop")
	if r.RefExists(ctx, "refs/heads/release/1.0") {
		t.Fatal("release branch still exists")
	}
	if cur := gitOut(t, r, "symbolic-ref", "--short", "HEAD"); cur != "develop" {
		t.Fatalf("current = %q", cur)
	}

	// default tag message is the tag name
	if _, err := r.FlowStart(ctx, "release", "1.1", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "rel2.txt", "r\n", "more")
	if res, err := r.FlowFinish(ctx, "release", "1.1", FlowFinishOptions{}); err != nil || !res.Success {
		t.Fatalf("finish 1.1 = %+v, %v", res, err)
	}
	if m := gitOut(t, r, "tag", "-l", "--format=%(contents:subject)", "v1.1"); m != "v1.1" {
		t.Fatalf("default tag message = %q", m)
	}

	// hotfix
	if b, err := r.FlowStart(ctx, "hotfix", "1.0.1", ""); err != nil || b != "hotfix/1.0.1" {
		t.Fatalf("hotfix start = %q, %v", b, err)
	}
	if gitOut(t, r, "merge-base", "HEAD", "main") != gitOut(t, r, "rev-parse", "main") {
		t.Fatal("hotfix is not based on main")
	}
	commitFile(t, r, "hot.txt", "h\n", "hotfix work")
	res, err = r.FlowFinish(ctx, "hotfix", "1.0.1", FlowFinishOptions{NoTag: true, KeepBranch: true})
	if err != nil || !res.Success {
		t.Fatalf("hotfix finish = %+v, %v", res, err)
	}
	if out := gitOut(t, r, "tag", "-l", "v1.0.1"); out != "" {
		t.Fatalf("tag v1.0.1 exists: %q", out)
	}
	if !r.RefExists(ctx, "refs/heads/hotfix/1.0.1") {
		t.Fatal("hotfix branch was deleted despite KeepBranch")
	}
	mustGit(t, r, "merge-base", "--is-ancestor", "hotfix/1.0.1", "main")
	mustGit(t, r, "merge-base", "--is-ancestor", "hotfix/1.0.1", "develop")
}

func TestFlowFinishTagElsewhere(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	mustGit(t, r, "tag", "v3.0", "main")
	if _, err := r.FlowStart(ctx, "release", "3.0", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "x.txt", "x\n", "x")
	_, err := r.FlowFinish(ctx, "release", "3.0", FlowFinishOptions{})
	wantErr(t, err, "tag v3.0 already exists")
}

func TestFlowFinishConflictResumes(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "feature", "c", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "a.txt", "feature\n", "feature change")
	mustGit(t, r, "switch", "-q", "develop")
	commitFile(t, r, "a.txt", "develop\n", "develop change")

	res, err := r.FlowFinish(ctx, "feature", "c", FlowFinishOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.InProgress || res.Success || len(res.Conflicts) != 1 || res.Conflicts[0] != "a.txt" {
		t.Fatalf("result = %+v", res)
	}
	if st, _ := r.RepoState(ctx); st != RepoMerging {
		t.Fatalf("state = %v", st)
	}
	if !r.RefExists(ctx, "refs/heads/feature/c") {
		t.Fatal("branch was deleted while conflicted")
	}
	_, err = r.FlowFinish(ctx, "feature", "c", FlowFinishOptions{})
	wantErr(t, err, "cannot finish a git-flow branch while a merge is in progress")

	writeFile(t, r, "a.txt", "resolved\n")
	mustGit(t, r, "add", "a.txt")
	mustGit(t, r, "commit", "-q", "--no-edit")
	res, err = r.FlowFinish(ctx, "feature", "c", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	if r.RefExists(ctx, "refs/heads/feature/c") {
		t.Fatal("branch still exists after resume")
	}
}

func TestFlowReleaseConflictResumes(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "release", "9", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "a.txt", "release\n", "release change")
	mustGit(t, r, "switch", "-q", "main")
	commitFile(t, r, "a.txt", "main\n", "main change")

	res, err := r.FlowFinish(ctx, "release", "9", FlowFinishOptions{})
	if err != nil || res.Success || !res.InProgress {
		t.Fatalf("result = %+v, %v", res, err)
	}
	writeFile(t, r, "a.txt", "resolved\n")
	mustGit(t, r, "add", "a.txt")
	mustGit(t, r, "commit", "-q", "--no-edit")
	res, err = r.FlowFinish(ctx, "release", "9", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	if gitOut(t, r, "cat-file", "-t", "v9") != "tag" {
		t.Fatal("tag missing after resume")
	}
	mustGit(t, r, "merge-base", "--is-ancestor", "main", "develop")
	if r.RefExists(ctx, "refs/heads/release/9") {
		t.Fatal("release branch still exists")
	}
}

func TestFlowFinishDirty(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "feature", "d", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "d.txt", "d\n", "d")
	writeFile(t, r, "a.txt", "dirty\n")
	_, err := r.FlowFinish(ctx, "feature", "d", FlowFinishOptions{})
	wantErr(t, err, "commit or stash your changes first")
	if !r.RefExists(ctx, "refs/heads/feature/d") {
		t.Fatal("branch deleted")
	}
}

func TestFlowGetConfigEmptyValue(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	mustGit(t, r, "config", "gitflow.prefix.versiontag", "")
	mustGit(t, r, "config", "gitflow.branch.master", "main")
	c, err := r.FlowGetConfig(ctx)
	if err != nil || c.Master != "main" || c.VersionTag != "" || c.Initialized {
		t.Fatalf("config = %+v, %v", c, err)
	}
}

// Item 13: a tag named like the branch must not shadow it in the merge.
func TestFlowFinishTagShadowsBranchName(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "feature", "t", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "t.txt", "t\n", "feature work")
	tip := gitOut(t, r, "rev-parse", "refs/heads/feature/t")
	mustGit(t, r, "tag", "feature/t", "main") // an older commit, same short name
	res, err := r.FlowFinish(ctx, "feature", "t", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("finish = %+v, %v", res, err)
	}
	mustGit(t, r, "merge-base", "--is-ancestor", tip, "develop")

	// The back-merge of master must not pick a tag named like master either.
	if _, err := r.FlowStart(ctx, "release", "5", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "r.txt", "r\n", "release work")
	mustGit(t, r, "tag", "main", "develop~1")
	res, err = r.FlowFinish(ctx, "release", "5", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("release finish = %+v, %v", res, err)
	}
	mustGit(t, r, "merge-base", "--is-ancestor", "refs/heads/main", "refs/heads/develop")
}

// Item 13: a finish needs master and develop free in this worktree; refuse before any merge.
func TestFlowFinishRefusesBranchInOtherWorktree(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "feature", "w", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "w.txt", "w\n", "feature work")
	mustGit(t, r, "worktree", "add", "-q", t.TempDir()+"/wt", "develop")
	before := gitOut(t, r, "rev-parse", "refs/heads/develop")
	_, err := r.FlowFinish(ctx, "feature", "w", FlowFinishOptions{})
	wantErr(t, err, "develop is checked out in another worktree")
	if after := gitOut(t, r, "rev-parse", "refs/heads/develop"); after != before {
		t.Errorf("develop moved from %s to %s", before, after)
	}
	if cur := gitOut(t, r, "symbolic-ref", "--short", "HEAD"); cur != "feature/w" {
		t.Errorf("current = %q", cur)
	}

	// Releases need master too.
	r2 := flowRepo(t)
	if _, err := r2.FlowStart(ctx, "release", "1", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r2, "x.txt", "x\n", "x")
	mustGit(t, r2, "worktree", "add", "-q", t.TempDir()+"/wm", "main")
	_, err = r2.FlowFinish(ctx, "release", "1", FlowFinishOptions{})
	wantErr(t, err, "main is checked out in another worktree")
}

// Item 13: after a conflicting back-merge, the resumed finish keeps the tag and does not report it again.
func TestFlowReleaseTagSkippedOnResume(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	if _, err := r.FlowStart(ctx, "release", "8", ""); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "a.txt", "release\n", "release change")
	mustGit(t, r, "switch", "-q", "develop")
	commitFile(t, r, "a.txt", "develop\n", "develop change")

	res, err := r.FlowFinish(ctx, "release", "8", FlowFinishOptions{})
	if err != nil || res.Success || !res.InProgress {
		t.Fatalf("first finish = %+v, %v (want the back-merge to conflict)", res, err)
	}
	tag := gitOut(t, r, "rev-parse", "refs/tags/v8")
	writeFile(t, r, "a.txt", "resolved\n")
	mustGit(t, r, "add", "a.txt")
	mustGit(t, r, "commit", "-q", "--no-edit")
	res, err = r.FlowFinish(ctx, "release", "8", FlowFinishOptions{})
	if err != nil || !res.Success {
		t.Fatalf("resume = %+v, %v", res, err)
	}
	if strings.Contains(res.Output, "Tagged") {
		t.Errorf("resume reports the tag again: %q", res.Output)
	}
	if now := gitOut(t, r, "rev-parse", "refs/tags/v8"); now != tag {
		t.Errorf("tag moved from %s to %s", tag, now)
	}
}

// Item 13: where a started branch begins, per kind and base.
func TestFlowStartPoints(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	mustGit(t, r, "switch", "-q", "develop")
	commitFile(t, r, "d.txt", "d\n", "develop ahead")
	mustGit(t, r, "switch", "-q", "main")
	dev := gitOut(t, r, "rev-parse", "refs/heads/develop")
	main := gitOut(t, r, "rev-parse", "refs/heads/main")
	if dev == main {
		t.Fatal("fixture: develop must be ahead of main")
	}
	tip := func(b string) string { return gitOut(t, r, "rev-parse", "refs/heads/"+b) }

	b, err := r.FlowStart(ctx, "feature", "f", "")
	if err != nil || tip(b) != dev {
		t.Errorf("feature starts at %s (%v), want develop %s", tip(b), err, dev)
	}
	mustGit(t, r, "switch", "-q", "main")
	b, err = r.FlowStart(ctx, "release", "1", "")
	if err != nil || tip(b) != dev {
		t.Errorf("release starts at %s (%v), want develop %s", tip(b), err, dev)
	}
	mustGit(t, r, "switch", "-q", "main")
	b, err = r.FlowStart(ctx, "hotfix", "1", "")
	if err != nil || tip(b) != main {
		t.Errorf("hotfix starts at %s (%v), want master %s", tip(b), err, main)
	}
	mustGit(t, r, "switch", "-q", "main")
	b, err = r.FlowStart(ctx, "feature", "g", "main")
	if err != nil || tip(b) != main {
		t.Errorf("feature with base main starts at %s (%v), want %s", tip(b), err, main)
	}
}

// Item 13: the "finish X first" guard must see a release branch even when a tag has its short name.
func TestFlowStartGuardWithAmbiguousName(t *testing.T) {
	ctx := context.Background()
	r := flowRepo(t)
	mustGit(t, r, "branch", "release/1", "develop")
	mustGit(t, r, "tag", "release/1", "develop")
	_, err := r.FlowStart(ctx, "release", "2", "")
	wantErr(t, err, "finish release/1 first")
}
