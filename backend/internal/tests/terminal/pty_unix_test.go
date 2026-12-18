//go:build !windows

package terminaltests

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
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

func TestKillReleasesMasterWhenSetsidChildHoldsSlave(t *testing.T) {
	spec := realSpec(t.TempDir())
	p, err := Start(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Resize(Size{Cols: 90, Rows: 30}); err != nil { // the old code went blocking here
		t.Fatal(err)
	}
	var mu sync.Mutex
	var out []byte
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 4096)
		for {
			n, err := p.Read(buf)
			mu.Lock()
			out = append(out, buf[:n]...)
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	p.Write([]byte("setsid sleep 30 & echo READY=$!\n"))
	re := regexp.MustCompile(`READY=(\d+)`)
	deadline := time.Now().Add(5 * time.Second)
	var pid int
	for pid == 0 {
		mu.Lock()
		mm := re.FindSubmatch(out)
		mu.Unlock()
		if mm != nil {
			pid, _ = strconv.Atoi(string(mm[1]))
		} else if time.Now().After(deadline) {
			t.Fatal("no READY")
		} else {
			time.Sleep(5 * time.Millisecond)
		}
	}
	defer syscall.Kill(pid, syscall.SIGKILL) // the setsid child leaves the session; clean it up
	p.Kill()
	select {
	case <-readerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("the reader is still blocked after Kill: the master was not released")
	}
}

func TestKillAfterExitDoesNotSignalAReusedGroup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the zombie is kept only on Linux")
	}
	p, err := Start(realSpec(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	pid := p.(interface{ Pid() int }).Pid()
	go io.Copy(io.Discard, p)
	p.Write([]byte("exit 3\n"))
	code, _ := p.Wait()
	if code != 3 {
		t.Fatalf("code %d", code)
	}
	// The shell has exited but stays unreaped, so its pid, group id and
	// session id cannot be handed to another process yet.
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatalf("pid %d vanished before Kill: %v", pid, err)
	}
	if s := string(b); s[strings.LastIndexByte(s, ')')+2] != 'Z' {
		t.Fatalf("shell is not a zombie: %s", s)
	}
	p.Kill()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat("/proc/" + strconv.Itoa(pid)); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the zombie was never reaped after Kill")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if code2, _ := p.Wait(); code2 != 3 {
		t.Fatalf("code after Kill %d", code2)
	}
}
