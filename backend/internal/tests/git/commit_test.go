package gittests

import (
	. "consen-scribble/internal/git"

	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCommitAuthorAndDate(t *testing.T) {
	r := newTestRepo(t)
	writeFile(t, r, "a.txt", "1\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "m", Author: "Jane Roe <jane@example.com>", Date: "2001-02-03T04:05:06Z"}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%an|%ae|%at|%cn"); got != "Jane Roe|jane@example.com|981173106|Test User" {
		t.Fatalf("got %q", got)
	}
}

func TestCommitOptionValidation(t *testing.T) {
	cases := []struct {
		name string
		opts CommitOptions
		frag string
	}{
		{"author no email", CommitOptions{Author: "Jane"}, "Name <email>"},
		{"author option-like", CommitOptions{Author: "-x <a@b.c>"}, "Name <email>"},
		{"reset without amend", CommitOptions{ResetAuthor: true}, "requires amend"},
		{"reset with author", CommitOptions{Amend: true, ResetAuthor: true, Author: "A <a@b.c>"}, "cannot be combined"},
		{"bad gpg key", CommitOptions{GPGSign: "-bad"}, "invalid GPG key"},
		{"bad date", CommitOptions{Date: "not a date at all"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTestRepo(t)
			writeFile(t, r, "a.txt", "1\n")
			_ = r.StageAll(bctx)
			c.opts.Message = "m"
			_, err := r.Commit(bctx, c.opts)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), c.frag) {
				t.Fatalf("error %q does not contain %q", err, c.frag)
			}
		})
	}
}

func TestCommitResetAuthor(t *testing.T) {
	r := newTestRepo(t)
	writeFile(t, r, "a.txt", "1\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "m", Author: "Jane Roe <jane@example.com>"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Commit(bctx, CommitOptions{Message: "m2", Amend: true, ResetAuthor: true}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%an"); got != "Test User" {
		t.Fatalf("author %q", got)
	}
	if got := mustGit(t, r, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("count %q", got)
	}
}

func TestCommitNoVerify(t *testing.T) {
	r := newTestRepo(t)
	hooks := mustGit(t, r, "rev-parse", "--git-path", "hooks")
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(r.Dir, hooks)
	}
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, r, "a.txt", "1\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "m"}); err == nil {
		t.Fatal("expected pre-commit hook to reject the commit")
	}
	if _, err := r.Commit(bctx, CommitOptions{Message: "m", NoVerify: true}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("count %q", got)
	}
}

func TestCommitGPGSign(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake gpg is a shell script")
	}
	r := newTestRepo(t)
	logFile := filepath.Join(t.TempDir(), "gpg.log")
	script := filepath.Join(t.TempDir(), "fake-gpg")
	body := fmt.Sprintf(`#!/bin/sh
echo "$*" >> '%s'
cat > /dev/null
printf '\n[GNUPG:] SIG_CREATED D 1 8 00 1234567890 ABCDEF\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\nZmFrZQ==\n-----END PGP SIGNATURE-----\n'
`, logFile)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "config", "gpg.program", script)

	writeFile(t, r, "a.txt", "1\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "s1", GPGSign: "ABCDEF12"}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "cat-file", "commit", "HEAD"); !strings.Contains(got, "gpgsig -----BEGIN PGP SIGNATURE-----") {
		t.Fatalf("commit not signed:\n%s", got)
	}
	logged, _ := os.ReadFile(logFile)
	if !strings.Contains(string(logged), "ABCDEF12") {
		t.Fatalf("gpg not invoked with key id: %q", logged)
	}

	writeFile(t, r, "a.txt", "2\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "s2", GPGSign: "default"}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "cat-file", "commit", "HEAD"); !strings.Contains(got, "gpgsig") {
		t.Fatalf("default sign missing:\n%s", got)
	}

	writeFile(t, r, "a.txt", "3\n")
	_ = r.StageAll(bctx)
	if _, err := r.Commit(bctx, CommitOptions{Message: "s3"}); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "cat-file", "commit", "HEAD"); strings.Contains(got, "gpgsig") {
		t.Fatalf("unexpected signature:\n%s", got)
	}
}

func TestUndoLastCommit(t *testing.T) {
	r := newTestRepo(t)
	if _, err := r.UndoLastCommit(bctx); err == nil || !strings.Contains(err.Error(), "no commit") {
		t.Fatalf("unborn: %v", err)
	}
	h1 := commitFile(t, r, "a.txt", "1\n", "first")
	if _, err := r.UndoLastCommit(bctx); err == nil || !strings.Contains(err.Error(), "first commit") {
		t.Fatalf("root: %v", err)
	}
	commitFile(t, r, "a.txt", "2\n", "second\n\nbody")
	msg, err := r.UndoLastCommit(bctx)
	if err != nil || msg != "second\n\nbody" {
		t.Fatalf("%q %v", msg, err)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != h1 {
		t.Fatal("HEAD not moved back")
	}
	if c := findChange(mustStatus(t, r).Staged, "a.txt"); c == nil {
		t.Fatal("changes not kept staged")
	}
}

func TestUndoLastCommitRefusedDuringMerge(t *testing.T) {
	r := setupConflict(t)
	if res, err := r.Merge(bctx, MergeOptions{Branch: "feature"}); err != nil || res.Success {
		t.Fatalf("expected conflict: %+v %v", res, err)
	}
	head := mustGit(t, r, "rev-parse", "HEAD")
	if _, err := r.UndoLastCommit(bctx); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("err = %v", err)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != head {
		t.Fatal("HEAD changed")
	}
}

func TestRecentCommitMessages(t *testing.T) {
	r := newTestRepo(t)
	got, err := r.RecentCommitMessages(bctx, 10)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("unborn: %#v %v", got, err)
	}
	commitFile(t, r, "a.txt", "1\n", "one")
	commitFile(t, r, "a.txt", "2\n", "two\n\nbody")
	commitFile(t, r, "a.txt", "3\n", "one")
	got, err = r.RecentCommitMessages(bctx, 10)
	if err != nil || strings.Join(got, "|") != "one|two\n\nbody" {
		t.Fatalf("%q %v", got, err)
	}
	got, err = r.RecentCommitMessages(bctx, 1)
	if err != nil || len(got) != 1 || got[0] != "one" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestCommitTemplate(t *testing.T) {
	r := newTestRepo(t)
	if got, err := r.CommitTemplate(bctx); err != nil || got != "" {
		t.Fatalf("unset: %q %v", got, err)
	}
	writeFile(t, r, ".gitmessage", "Subject\r\n\r\n# explain why\r\n")
	mustGit(t, r, "config", "commit.template", ".gitmessage")
	if got, err := r.CommitTemplate(bctx); err != nil || got != "Subject\n\n# explain why\n" {
		t.Fatalf("%q %v", got, err)
	}
	mustGit(t, r, "config", "commit.template", "missing.txt")
	if _, err := r.CommitTemplate(bctx); err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Fatalf("err = %v", err)
	}
}
