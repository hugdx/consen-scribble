//go:build !windows

package terminaltests

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	. "consen-scribble/internal/terminal"
)

func realManager(t *testing.T) (*Manager, *recEmitter) {
	t.Helper()
	em := newRecEmitter()
	m := NewManager(em, Start)
	t.Cleanup(m.CloseAll)
	return m, em
}

func realSpec(dir string) Spec {
	return Spec{
		Shell: "/bin/sh",
		Dir:   dir,
		Env:   Environ(os.Environ(), runtime.GOOS, "t", func(p string) string { return p }),
		Size:  Size{Cols: 80, Rows: 24},
	}
}

func TestRealShellEcho(t *testing.T) {
	m, em := realManager(t)
	id, err := m.Open(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Input(id, []byte("echo hi-$((1+1))\n")); err != nil {
		t.Fatal(err)
	}
	em.waitFor(t, 5*time.Second, "hi-2", func() bool { return strings.Contains(em.output(id), "hi-2") })
}

func TestWorkingDir(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m, em := realManager(t)
	id, err := m.Open(realSpec(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Input(id, []byte("pwd\n"))
	em.waitFor(t, 5*time.Second, "cwd", func() bool { return strings.Contains(em.output(id), dir) })
}

func TestResize(t *testing.T) {
	m, em := realManager(t)
	id, err := m.Open(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Resize(id, Size{Cols: 100, Rows: 40}); err != nil {
		t.Fatal(err)
	}
	m.Input(id, []byte("stty size\n"))
	em.waitFor(t, 5*time.Second, "40 100", func() bool { return strings.Contains(em.output(id), "40 100") })
}

func TestRealExitCode(t *testing.T) {
	m, em := realManager(t)
	id, err := m.Open(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	m.Input(id, []byte("exit 7\n"))
	em.waitFor(t, 5*time.Second, "exit", func() bool { return len(em.exitList()) == 1 })
	if got := em.exitList()[0]; got != (exitEvent{id, 7}) {
		t.Fatalf("exit %v", got)
	}
}

func TestExitWithBackgroundJobHoldingPty(t *testing.T) {
	m, em := realManager(t)
	id, err := m.Open(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	m.Input(id, []byte("sleep 300 &\nexit 4\n"))
	em.waitFor(t, 5*time.Second, "exit", func() bool { return len(em.exitList()) == 1 })
	if got := em.exitList()[0]; got != (exitEvent{id, 4}) {
		t.Fatalf("exit %v", got)
	}
}

var pidRe = regexp.MustCompile(`PID=(\d+)`)

func pidGone(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err == syscall.ESRCH {
		return true
	}
	if runtime.GOOS == "linux" {
		b, rerr := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if rerr != nil {
			return true
		}
		s := string(b)
		if i := strings.LastIndexByte(s, ')'); i >= 0 && len(s) > i+2 && s[i+2] == 'Z' {
			return true
		}
	}
	return false
}

func TestCloseKillsBackgroundJob(t *testing.T) {
	m, em := realManager(t)
	id, err := m.Open(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	cmd := "sleep 300 & echo PID=$!\n"
	if runtime.GOOS == "linux" {
		cmd = "set -m; " + cmd
	}
	m.Input(id, []byte(cmd))
	var pid int
	em.waitFor(t, 5*time.Second, "PID", func() bool {
		mm := pidRe.FindStringSubmatch(em.output(id))
		if mm == nil {
			return false
		}
		pid, _ = strconv.Atoi(mm[1])
		return true
	})
	if pidGone(pid) {
		t.Fatalf("job %d was not running before Close", pid)
	}
	if err := m.Close(id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !pidGone(pid) {
		if time.Now().After(deadline) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("job %d survived Close", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
