//go:build windows

package terminaltests

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	. "consen-scribble/internal/terminal"
)

type conOut struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *conOut) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

func (o *conOut) waitFor(t *testing.T, d time.Duration, what string, ok func(string) bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if ok(o.String()) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; output so far: %q", what, o.String())
}

// startCmd starts cmd.exe on a pseudo console and collects its output.
func startCmd(t *testing.T, dir string) (Process, *conOut) {
	t.Helper()
	p, err := Start(Spec{
		Shell: os.Getenv("ComSpec"),
		Args:  []string{"/d", "/q", "/k"},
		Dir:   dir,
		Env:   os.Environ(),
		Size:  Size{Cols: 80, Rows: 24},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Kill() })
	out := &conOut{}
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := p.Read(b)
			if n > 0 {
				out.mu.Lock()
				out.buf.Write(b[:n])
				out.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	return p, out
}

func TestConPTYEcho(t *testing.T) {
	p, out := startCmd(t, t.TempDir())
	if _, err := p.Write([]byte("set /a 6*7\r\n")); err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, 10*time.Second, "42", func(s string) bool { return strings.Contains(strings.ReplaceAll(s, "6*7", ""), "42") })
}

func TestConPTYWorkingDir(t *testing.T) {
	dir := t.TempDir()
	p, out := startCmd(t, dir)
	p.Write([]byte("cd\r\n"))
	out.waitFor(t, 10*time.Second, dir, func(s string) bool { return strings.Contains(s, dir) })
}

func TestConPTYResize(t *testing.T) {
	p, out := startCmd(t, t.TempDir())
	if err := p.Resize(Size{Cols: 120, Rows: 30}); err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("mode con\r\n"))
	out.waitFor(t, 10*time.Second, "120", func(s string) bool { return strings.Contains(s, "120") })
}

func TestConPTYExitCode(t *testing.T) {
	p, _ := startCmd(t, t.TempDir())
	p.Write([]byte("exit 7\r\n"))
	done := make(chan int, 1)
	go func() {
		code, _ := p.Wait()
		done <- code
	}()
	select {
	case code := <-done:
		if code != 7 {
			t.Fatalf("exit code %d, want 7", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Wait did not return")
	}
}

func pingPids(t *testing.T) map[string]bool {
	t.Helper()
	b, err := exec.Command("tasklist", "/fi", "imagename eq PING.EXE", "/fo", "csv", "/nh").Output()
	if err != nil {
		t.Fatal(err)
	}
	pids := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(strings.TrimSpace(line), `","`)
		if len(f) >= 2 && strings.EqualFold(strings.Trim(f[0], `"`), "PING.EXE") {
			pids[strings.Trim(f[1], `"`)] = true
		}
	}
	return pids
}

func TestConPTYCloseKillsTree(t *testing.T) {
	before := pingPids(t)
	p, _ := startCmd(t, t.TempDir())
	p.Write([]byte("start /b ping -n 300 127.0.0.1 >NUL\r\n"))
	var added []string
	end := time.Now().Add(10 * time.Second)
	for len(added) == 0 && time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
		for pid := range pingPids(t) {
			if !before[pid] {
				added = append(added, pid)
			}
		}
	}
	if len(added) == 0 {
		t.Fatal("the ping child never appeared")
	}
	p.Kill()
	end = time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		now := pingPids(t)
		gone := true
		for _, pid := range added {
			if now[pid] {
				gone = false
			}
		}
		if gone {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("ping processes %v survived Close", added)
}
