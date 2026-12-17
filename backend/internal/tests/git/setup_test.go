package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"errors"
	"reflect"
	"testing"
)

func issueIDs(is []SetupIssue) []string {
	ids := []string{}
	for _, i := range is {
		ids = append(ids, i.ID)
	}
	return ids
}

func TestSetupIssues(t *testing.T) {
	cases := []struct {
		name       string
		out        string
		err        error
		n, e, tool string
		want       []string
		severities []string
	}{
		{"missing", "", errors.New("exec: not found"), "n", "e", "t", []string{"git-missing"}, []string{"error"}},
		{"old", "git version 2.29.2", nil, "n", "e", "t", []string{"git-old"}, []string{"error"}},
		{"partial", "git version 2.53.0", nil, "", "e", "", []string{"user-name", "merge-tool"}, []string{"warning", "info"}},
		{"ok", "git version 2.53.0", nil, "n", "e", "t", []string{}, nil},
	}
	for _, c := range cases {
		got := SetupIssues(c.out, c.err, c.n, c.e, c.tool)
		if got == nil {
			t.Fatalf("%s: nil result", c.name)
		}
		if ids := issueIDs(got); !reflect.DeepEqual(ids, c.want) {
			t.Fatalf("%s: ids = %v, want %v", c.name, ids, c.want)
		}
		for i, s := range c.severities {
			if got[i].Severity != s {
				t.Fatalf("%s: severity[%d] = %q, want %q", c.name, i, got[i].Severity, s)
			}
		}
	}
	got := SetupIssues("git version 2.29.2", nil, "n", "e", "t")
	if got[0].Message != "git 2.29.2 is older than 2.30; some features will fail. Update git." || got[0].Fix != "install-git" {
		t.Fatalf("git-old = %+v", got[0])
	}
}

func TestCheckSetup(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	ids := issueIDs((&Runner{Dir: t.TempDir()}).CheckSetup(ctx))
	has := func(id string) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	if !has("user-name") || !has("user-email") {
		t.Fatalf("no identity: ids = %v", ids)
	}
	ids = issueIDs(newTestRepo(t).CheckSetup(ctx))
	if has("user-name") || has("user-email") {
		t.Fatalf("repo with identity: ids = %v", ids)
	}
	ids = issueIDs((&Runner{GitPath: "/nonexistent/git"}).CheckSetup(ctx))
	if !reflect.DeepEqual(ids, []string{"git-missing"}) {
		t.Fatalf("missing git: ids = %v", ids)
	}
}
