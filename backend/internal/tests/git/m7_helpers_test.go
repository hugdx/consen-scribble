package gittests

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

// waitProc polls the process registry until a started git process with the
// given directory and first argument shows up.
func waitProc(t *testing.T, dir, arg0 string) GitProcess {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range RunningProcesses() {
			if p.Dir == dir && len(p.Args) > 0 && p.Args[0] == arg0 && p.PID > 0 {
				return p
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no running git %s process in %s", arg0, dir)
	return GitProcess{}
}

// noProcs waits (up to 2 s) until no registered process runs in dir.
func noProcs(t *testing.T, dir string) {
	t.Helper()
	var left []string
	deadline := time.Now().Add(2 * time.Second)
	for {
		left = left[:0]
		for _, p := range RunningProcesses() {
			if p.Dir == dir {
				left = append(left, fmt.Sprintf("%d %v", p.PID, p.Args))
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("processes still registered in %s: %v", dir, left)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// commitAt writes a file and commits it as the given author at a fixed time
// (unix seconds, UTC). It uses t.Setenv, so tests that call it are not parallel.
func commitAt(t *testing.T, r *Runner, rel, content, msg, name, email string, unix int64) string {
	t.Helper()
	date := fmt.Sprintf("@%d +0000", unix)
	t.Setenv("GIT_AUTHOR_NAME", name)
	t.Setenv("GIT_AUTHOR_EMAIL", email)
	t.Setenv("GIT_AUTHOR_DATE", date)
	t.Setenv("GIT_COMMITTER_DATE", date)
	return commitFile(t, r, rel, content, msg)
}

// manyCommits builds n commits on main (each changing f.txt) through one
// fast-import stream, then checks main out.
func manyCommits(t *testing.T, r *Runner, n int) {
	t.Helper()
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		msg := fmt.Sprintf("commit %d", i)
		content := fmt.Sprintf("line %d\n", i)
		fmt.Fprintf(&sb, "commit refs/heads/main\ncommitter T <t@x> %d +0000\ndata %d\n%s\n", 1700000000+i, len(msg), msg)
		fmt.Fprintf(&sb, "M 644 inline f.txt\ndata %d\n%s\n", len(content), content)
	}
	if _, err := r.Run(context.Background(), strings.NewReader(sb.String()), "fast-import", "--quiet"); err != nil {
		t.Fatalf("fast-import: %v", err)
	}
	mustGit(t, r, "reset", "-q", "--hard", "main")
}

func mustGitStdin(t *testing.T, r *Runner, in string, args ...string) string {
	t.Helper()
	out, err := r.Run(context.Background(), strings.NewReader(in), args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}
