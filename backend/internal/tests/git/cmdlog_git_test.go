package gittests

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"consen-scribble/internal/cmdlog"
	. "consen-scribble/internal/git"
)

// logFor returns the logged entries for dir whose first arg is arg0.
func logFor(dir, arg0 string) []cmdlog.Entry {
	var out []cmdlog.Entry
	for _, e := range cmdlog.Since(0).Entries {
		if e.Dir == dir && len(e.Args) > 0 && e.Args[0] == arg0 {
			out = append(out, e)
		}
	}
	return out
}

func waitLog(t *testing.T, dir, arg0 string) cmdlog.Entry {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if es := logFor(dir, arg0); len(es) > 0 && es[len(es)-1].Duration >= 0 {
			return es[len(es)-1]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no finished log entry for git %s in %s", arg0, dir)
	return cmdlog.Entry{}
}

func TestCommandLogRecordsGit(t *testing.T) {
	isolateGitConfig(t)
	r := oneCommit(t)
	cmdlog.Clear() // oneCommit's own commands are not under test
	ctx := context.Background()
	if _, err := r.RunString(ctx, "rev-parse", "HEAD"); err != nil {
		t.Fatal(err)
	}
	es := logFor(r.Dir, "rev-parse")
	if len(es) != 1 {
		t.Fatalf("entries = %+v", es)
	}
	e := es[0]
	if e.Kind != "git" || !reflect.DeepEqual(e.Args, []string{"rev-parse", "HEAD"}) || e.ExitCode != 0 || e.Duration < 0 {
		t.Errorf("entry = %+v", e)
	}
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "nope"); err == nil {
		t.Fatal("want error")
	}
	var bad cmdlog.Entry
	for _, x := range logFor(r.Dir, "rev-parse") {
		if x.ExitCode != 0 {
			bad = x
		}
	}
	if bad.ExitCode != 128 || !strings.Contains(bad.Output, "Needed a single revision") || bad.Cancelled {
		t.Errorf("failed entry = %+v", bad)
	}
}

func TestCommandLogRedacts(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	// checkout echoes its pathspec on stderr, so the secret reaches the output unless it is redacted.
	_, _ = r.Run(context.Background(), nil, "checkout", "https://u:s3cret@x/y")
	es := logFor(r.Dir, "checkout")
	if len(es) != 1 {
		t.Fatalf("entries = %+v", es)
	}
	if es[0].ExitCode == 0 || es[0].Output == "" {
		t.Errorf("expected a failure with output, got %+v", es[0])
	}
	for _, e := range cmdlog.Since(0).Entries {
		if strings.Contains(strings.Join(e.Args, " "), "s3cret") || strings.Contains(e.Output, "s3cret") {
			t.Errorf("secret in %+v", e)
		}
	}
}

func TestCommandLogRedactsStream(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	_ = r.RunStream(context.Background(), nil, "checkout", "https://u:s3cret@x/y")
	_ = r.StreamLines(context.Background(), nil, func(string) error { return nil }, nil, "checkout", "https://u:s3cret@x/z")
	n := 0
	for _, e := range cmdlog.Since(0).Entries {
		if e.Dir == r.Dir && len(e.Args) > 0 && e.Args[0] == "checkout" {
			n++
			if e.ExitCode == 0 || e.Output == "" {
				t.Errorf("entry = %+v", e)
			}
		}
		if strings.Contains(strings.Join(e.Args, " "), "s3cret") || strings.Contains(e.Output, "s3cret") {
			t.Errorf("secret in %+v", e)
		}
	}
	if n != 2 {
		t.Errorf("checkout entries = %d", n)
	}
}

func TestCommandLogKilled(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	errc := make(chan error, 1)
	go func() {
		_, err := r.Run(context.Background(), pr, "hash-object", "--stdin")
		errc <- err
	}()
	waitProc(t, r.Dir, "hash-object")
	KillProcesses()
	<-errc
	e := waitLog(t, r.Dir, "hash-object")
	if !e.Cancelled || e.ExitCode != -1 {
		t.Errorf("entry = %+v", e)
	}
}

func TestCommandLogCancelled(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	pr, pw := io.Pipe()
	defer pw.Close()
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := r.Run(ctx, pr, "hash-object", "--stdin")
		errc <- err
	}()
	waitProc(t, r.Dir, "hash-object")
	cancel()
	<-errc
	e := waitLog(t, r.Dir, "hash-object")
	if !e.Cancelled || e.ExitCode != -1 {
		t.Errorf("entry = %+v", e)
	}
}

func TestCommandLogRunStreamOutput(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	_ = r.RunStream(context.Background(), nil, "rev-parse", "--verify", "nope")
	e := waitLog(t, r.Dir, "rev-parse")
	if e.ExitCode != 128 || !strings.Contains(e.Output, "Needed a single revision") {
		t.Errorf("entry = %+v", e)
	}
}

func TestCommandLogEarlyStopIsSuccess(t *testing.T) {
	cmdlog.Clear()
	isolateGitConfig(t)
	r := oneCommit(t)
	mustGit(t, r, "commit", "--allow-empty", "-m", "two")
	err := r.StreamLines(context.Background(), nil, func(string) error { return ErrStopStream }, nil, "log", "--format=%H")
	if err != nil {
		t.Fatal(err)
	}
	e := waitLog(t, r.Dir, "log")
	if e.ExitCode != 0 || e.Cancelled || e.Output != "" {
		t.Errorf("entry = %+v", e)
	}
}
