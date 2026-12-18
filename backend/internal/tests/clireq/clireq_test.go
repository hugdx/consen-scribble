package clireqtests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"consen-scribble/internal/cli"
	. "consen-scribble/internal/clireq"
)

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func gitInit(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput()
	if err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	return dir
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	repo := gitInit(t)
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(plain))
	missing := filepath.Join(plain, "gone")

	cases := []struct {
		name string
		inv  cli.Invocation
		want Request
	}{
		{"empty", cli.Invocation{}, Request{}},
		{"browse from a subfolder", cli.Invocation{Command: "browse", Dir: sub}, Request{Command: "browse", Root: repo}},
		{"commit at root", cli.Invocation{Command: "commit", Dir: repo}, Request{Command: "commit", Root: repo}},
		{"mergeconflicts", cli.Invocation{Command: "mergeconflicts", Dir: repo}, Request{Command: "mergeconflicts", Root: repo}},
		{"blame", cli.Invocation{Command: "blame", Dir: sub, File: filepath.Join(sub, "ố.txt")}, Request{Command: "blame", Root: repo, File: "sub/ố.txt"}},
		{"filehistory missing file", cli.Invocation{Command: "filehistory", Dir: repo, File: filepath.Join(repo, "a.txt")}, Request{Command: "filehistory", Root: repo, File: "a.txt"}},
		{"init has no root", cli.Invocation{Command: "init", Dir: plain}, Request{Command: "init", Dir: plain}},
		{"init in a missing folder is not checked", cli.Invocation{Command: "init", Dir: missing}, Request{Command: "init", Dir: missing}},
		{"clone has no root", cli.Invocation{Command: "clone", Dir: plain, URL: "https://h/r.git"}, Request{Command: "clone", Dir: plain, URL: "https://h/r.git"}},
		{"not a repository", cli.Invocation{Command: "push", Dir: plain}, Request{Command: "push", Error: "not a git repository: " + plain}},
		{"folder missing", cli.Invocation{Command: "pull", Dir: missing}, Request{Command: "pull", Error: "folder not found: " + missing}},
		{"blame outside a repository", cli.Invocation{Command: "blame", Dir: plain, File: filepath.Join(plain, "x")}, Request{Command: "blame", Error: "not a git repository: " + plain}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Resolve(ctx, c.inv)
			if got != c.want {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestQueue(t *testing.T) {
	done := make(chan struct{})
	close(done)
	t.Run("fifo and drained", func(t *testing.T) {
		q := NewQueue()
		q.Push(Request{Command: "a"})
		q.Push(Request{Command: "b"})
		got := q.Take(done, time.Second)
		if len(got) != 2 || got[0].Command != "a" || got[1].Command != "b" {
			t.Errorf("got %+v", got)
		}
		if again := q.Take(done, time.Second); again == nil || len(again) != 0 {
			t.Errorf("second take = %#v, want empty non-nil", again)
		}
	})
	t.Run("keeps the newest eight", func(t *testing.T) {
		q := NewQueue()
		for i := 0; i < MaxPending+3; i++ {
			q.Push(Request{Command: "c", Dir: string(rune('a' + i))})
		}
		got := q.Take(done, time.Second)
		if len(got) != MaxPending || got[0].Dir != "d" || got[MaxPending-1].Dir != "k" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("waits for startup", func(t *testing.T) {
		q := NewQueue()
		started := make(chan struct{})
		res := make(chan []Request)
		go func() { res <- q.Take(started, 5*time.Second) }()
		select {
		case <-res:
			t.Fatal("returned before startup finished")
		case <-time.After(50 * time.Millisecond):
		}
		q.Push(Request{Command: "late"})
		close(started)
		got := <-res
		if len(got) != 1 || got[0].Command != "late" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("gives up after the wait", func(t *testing.T) {
		q := NewQueue()
		q.Push(Request{Command: "x"})
		start := time.Now()
		got := q.Take(make(chan struct{}), 40*time.Millisecond)
		if len(got) != 1 || time.Since(start) < 30*time.Millisecond {
			t.Errorf("got %+v after %v", got, time.Since(start))
		}
	})
	t.Run("concurrent pushes", func(t *testing.T) {
		q := NewQueue()
		var wg sync.WaitGroup
		for i := 0; i < 50; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); q.Push(Request{Command: "p"}) }()
		}
		wg.Wait()
		if got := q.Take(done, time.Second); len(got) != MaxPending {
			t.Errorf("len = %d", len(got))
		}
	})
}

func TestStart(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		args    []string
		exit    int
		stdout  string
		stderrP string // prefix
		run     bool
		cmd     string
	}{
		{"no arguments", nil, 0, "", "", true, ""},
		{"help", []string{"--help"}, 0, cli.Usage, "", false, ""},
		{"help word", []string{"help"}, 0, cli.Usage, "", false, ""},
		{"version", []string{"--version"}, 0, "Consen - Scribble 1.2.3 (abc1234)\n", "", false, ""},
		{"usage error", []string{"nope"}, 2, "", "consen-scribble: unknown command \"nope\"\n\n" + cli.Usage, false, ""},
		{"unknown option", []string{"--nope"}, 2, "", "consen-scribble: unknown option \"--nope\"\n\n" + cli.Usage, false, ""},
		{"command", []string{"commit", dir}, 0, "", "", true, "commit"},
		{"bare dash dash", []string{"--"}, 0, "", "", true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := Start(c.args, dir, isDir, "1.2.3", "abc1234")
			if o.Exit != c.exit || o.Stdout != c.stdout || o.Stderr != c.stderrP || o.Run != c.run || o.Inv.Command != c.cmd {
				t.Errorf("got %+v", o)
			}
		})
	}
}

func TestVersionLine(t *testing.T) {
	if got := VersionLine("1.0.0", "abc"); got != "Consen - Scribble 1.0.0 (abc)\n" {
		t.Errorf("got %q", got)
	}
	if got := VersionLine("dev", ""); got != "Consen - Scribble dev\n" {
		t.Errorf("got %q", got)
	}
}

func TestUniqueID(t *testing.T) {
	if got := UniqueID("1.0.0"); got != "com.consen.scribble" {
		t.Errorf("got %q", got)
	}
	if got := UniqueID("dev"); got != "com.consen.scribble.dev" {
		t.Errorf("got %q", got)
	}
}

func TestForwardOSArgs(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "w")
	prog := "prog"
	cases := []struct {
		name string
		in   []string
		cwd  string
		want []string
	}{
		{"no arguments keep os.Args", []string{prog}, cwd, []string{prog}},
		{"arguments get the cwd", []string{prog, "browse", "."}, cwd, []string{prog, "--cwd=" + cwd, "browse", "."}},
		{"a failed Getwd keeps os.Args", []string{prog, "browse", "."}, "", []string{prog, "browse", "."}},
		{"only dash dash still forwards", []string{prog, "--"}, cwd, []string{prog, "--cwd=" + cwd, "--"}},
		{"only -psn leaves no arguments", []string{prog, "-psn_0_1"}, cwd, []string{prog}},
		{"nothing at all", nil, cwd, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ForwardOSArgs(c.in, c.cwd)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestFromSecondInstance(t *testing.T) {
	ctx := context.Background()
	repo := gitInit(t)
	cases := []struct {
		name string
		args []string
		wd   string
		want Request
		ok   bool
	}{
		{"no arguments only raises", nil, repo, Request{}, false},
		{"dash dash only raises", []string{"--cwd=" + repo, "--"}, repo, Request{}, false},
		{"help is ignored", []string{"--help"}, repo, Request{}, false},
		{"version is ignored", []string{"--cwd=" + repo, "--version"}, repo, Request{}, false},
		{"command", []string{"commit"}, repo, Request{Command: "commit", Root: repo}, true},
		{"forwarded cwd wins over the fallback", []string{"--cwd=" + repo, "browse", "."}, "/elsewhere", Request{Command: "browse", Root: repo}, true},
		{"parse error", []string{"nope"}, repo, Request{Error: "unknown command \"nope\""}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := FromSecondInstance(ctx, c.args, c.wd, isDir)
			if ok != c.ok || got != c.want {
				t.Errorf("got %+v %v, want %+v %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestConsoleStreamNeedsReopen(t *testing.T) {
	const invalid = ^uintptr(0)
	cases := []struct {
		name string
		fd   uintptr
		ft   uint32
		want bool
	}{
		{"null handle", 0, 0, true},
		{"invalid handle", invalid, 0, true},
		{"unknown type", 0x1c, 0, true},
		{"disk file (redirect)", 0x1c, 1, false},
		{"console", 0x1c, 2, false},
		{"pipe", 0x1c, 3, false},
	}
	for _, c := range cases {
		if got := ConsoleStreamNeedsReopen(c.fd, c.ft); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSecondInstanceErrorIsRedacted(t *testing.T) {
	got, ok := FromSecondInstance(context.Background(), []string{"--cwd=" + t.TempDir(), "https://u:tok@host/r"}, "/x", isDir)
	if !ok || strings.Contains(got.Error, "tok@") || !strings.Contains(got.Error, "https://***@host/r") {
		t.Errorf("got %+v", got)
	}
}

func TestStartWithoutWorkingDirectory(t *testing.T) {
	want := "consen-scribble: cannot determine the current folder\n\n" + cli.Usage
	for _, args := range [][]string{{"browse"}, {"clone"}, {"commit", "rel"}} {
		o := Start(args, "", isDir, "1", "")
		if o.Exit != 2 || o.Run || o.Stderr != want {
			t.Errorf("%v: got %+v", args, o)
		}
	}
	abs := t.TempDir()
	for _, args := range [][]string{nil, {"--help"}, {"--version"}, {"commit", abs}, {"blame", filepath.Join(abs, "f")}} {
		if o := Start(args, "", isDir, "1", ""); o.Exit != 0 {
			t.Errorf("%v: got %+v", args, o)
		}
	}
}

func TestResolveClearMessages(t *testing.T) {
	ctx := context.Background()
	repo := gitInit(t)
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"blame", "filehistory"} {
		got := Resolve(ctx, cli.Invocation{Command: cmd, Dir: filepath.Dir(sub), File: sub})
		if want := cmd + " needs a file, not a folder"; got.Error != want {
			t.Errorf("%s: error = %q", cmd, got.Error)
		}
	}
	gitDir := filepath.Join(repo, ".git")
	for _, inv := range []cli.Invocation{
		{Command: "browse", Dir: filepath.Join(gitDir, "refs")},
		{Command: "blame", Dir: gitDir, File: filepath.Join(gitDir, "HEAD")},
	} {
		got := Resolve(ctx, inv)
		if !strings.HasPrefix(got.Error, "not in a work tree") || strings.Contains(got.Error, "fatal") || got.Root != "" {
			t.Errorf("%s: %+v", inv.Command, got)
		}
	}
}

func TestSecondInstanceArgs(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil", nil, nil},
		{"empty", []string{}, nil},
		{"argv0 only", []string{"/usr/bin/consen-scribble"}, nil},
		{"strips argv0", []string{"/usr/bin/consen-scribble", "browse", "--cwd=/r", "."}, []string{"browse", "--cwd=/r", "."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SecondInstanceArgs(c.in); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSecondInstanceArgsFeedFromSecondInstance(t *testing.T) {
	repo := gitInit(t)
	args := SecondInstanceArgs(ForwardOSArgs([]string{"exe", "browse", "."}, repo))
	got, ok := FromSecondInstance(context.Background(), args, "/elsewhere", isDir)
	if !ok || got.Command != "browse" || got.Root != repo {
		t.Errorf("got %+v ok=%v, want browse in %q", got, ok, repo)
	}
}
