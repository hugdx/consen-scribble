package gittests

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"consen-scribble/internal/scripts"
)

func TestScriptVars(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	r := oneCommit(t)
	head := mustGit(t, r, "rev-parse", "HEAD")
	mustGit(t, r, "branch", "feat/ố")
	mustGit(t, r, "tag", "v1")
	mustGit(t, r, "tag", "-a", "-m", "annotated", "v2")
	bare := newBare(t)
	mustGit(t, r, "remote", "add", "origin", bare)
	mustGit(t, r, "push", "-q", "origin", "main")
	mustGit(t, r, "fetch", "-q", "origin")

	v, err := r.ScriptVars(ctx, []string{head})
	if err != nil {
		t.Fatal(err)
	}
	eq := func(name string, want ...string) {
		t.Helper()
		if want == nil {
			want = []string{}
		}
		if !reflect.DeepEqual(v[name], want) {
			t.Errorf("%s = %q, want %q", name, v[name], want)
		}
	}
	eq("cBranch", "main")
	eq("cHash", head)
	eq("sHash", head)
	eq("sHashes", head)
	eq("cTag", "v1", "v2")
	eq("sTag", "v1", "v2")
	eq("cMessage", "c1")
	eq("sMessage", "c1")
	eq("cAuthor", "Test User")
	eq("sAuthorEmail", "test@example.com")
	eq("cDefaultRemote", "origin")
	eq("cDefaultRemoteUrl", bare)
	eq("WorkingDir", r.Dir)
	eq("RepoName", filepath.Base(r.Dir))
	eq("sRemoteBranch", "origin/main")
	if got := v["sBranch"]; !reflect.DeepEqual(got, []string{"feat/ố", "main"}) {
		t.Errorf("sBranch = %q", got)
	}
	if d := v["sAuthorDate"]; len(d) != 1 || !strings.Contains(d[0], "T") || len(d[0]) < 20 {
		t.Errorf("sAuthorDate = %q", d)
	}
	for _, n := range scripts.VarNames {
		if _, ok := v[n]; !ok && n != "UserInput" {
			t.Errorf("variable %s missing", n)
		}
	}
	if _, ok := v["UserInput"]; ok {
		t.Error("UserInput must be supplied by the caller")
	}

	// Without a selection every s* variable is present and empty.
	none, err := r.ScriptVars(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"sHash", "sHashes", "sMessage", "sAuthor", "sAuthorEmail", "sAuthorDate", "sBranch", "sRemoteBranch", "sTag"} {
		if got, ok := none[n]; !ok || len(got) != 0 {
			t.Errorf("no selection: %s = %#v", n, got)
		}
	}

	// Detached HEAD: no current branch.
	mustGit(t, r, "checkout", "-q", "--detach")
	if d, err := r.ScriptVars(ctx, nil); err != nil || len(d["cBranch"]) != 0 || len(d["cHash"]) != 1 {
		t.Errorf("detached: %v, %v", d, err)
	}

	if _, err := r.ScriptVars(ctx, []string{"-x"}); err == nil {
		t.Error("leading dash accepted")
	}
	if _, err := r.ScriptVars(ctx, []string{head, ""}); err == nil {
		t.Error("empty hash accepted")
	}
}

// A hostile subject arrives byte for byte, one value.
func TestScriptVarsHostileSubject(t *testing.T) {
	isolateGitConfig(t)
	r := newTestRepo(t)
	subj := "'; touch pwned; ' $(id) `x` {cHash}"
	head := commitFile(t, r, "a.txt", "a\n", subj)
	v, err := r.ScriptVars(context.Background(), []string{head})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v["sMessage"], []string{subj}) || !reflect.DeepEqual(v["cMessage"], []string{subj}) {
		t.Errorf("message = %q", v["sMessage"])
	}
}

func TestScriptVarsUnbornHead(t *testing.T) {
	isolateGitConfig(t)
	r := newTestRepo(t)
	v, err := r.ScriptVars(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v["cHash"]) != 0 || len(v["cMessage"]) != 0 || len(v["cTag"]) != 0 {
		t.Errorf("unborn: %v", v)
	}
	for _, n := range scripts.VarNames {
		if _, ok := v[n]; !ok && n != "UserInput" {
			t.Errorf("variable %s missing", n)
		}
	}
}

// The default remote is the upstream's remote, else origin, else the first.
func TestScriptVarsDefaultRemote(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	r := oneCommit(t)
	if v, err := r.ScriptVars(ctx, nil); err != nil || len(v["cDefaultRemote"]) != 0 || len(v["cDefaultRemoteUrl"]) != 0 {
		t.Errorf("no remotes: %v, %v", v, err)
	}
	mustGit(t, r, "remote", "add", "zeta", "/z")
	mustGit(t, r, "remote", "add", "alpha", "/a")
	if v, _ := r.ScriptVars(ctx, nil); !reflect.DeepEqual(v["cDefaultRemote"], []string{"alpha"}) || !reflect.DeepEqual(v["cDefaultRemoteUrl"], []string{"/a"}) {
		t.Errorf("first remote: %v", v)
	}
	mustGit(t, r, "remote", "add", "origin", "/o")
	if v, _ := r.ScriptVars(ctx, nil); !reflect.DeepEqual(v["cDefaultRemote"], []string{"origin"}) {
		t.Errorf("origin: %v", v)
	}
	mustGit(t, r, "config", "branch.main.remote", "zeta")
	mustGit(t, r, "config", "branch.main.merge", "refs/heads/main")
	if v, _ := r.ScriptVars(ctx, nil); !reflect.DeepEqual(v["cDefaultRemote"], []string{"zeta"}) {
		t.Errorf("upstream: %v", v)
	}
}
