//go:build !windows

package terminal

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

const (
	hupGrace   = 2 * time.Second
	killReaped = time.Second
)

type unixProc struct {
	master *os.File
	pid    int

	exited   chan struct{} // closed when the shell was reaped
	code     int
	killOnce sync.Once
}

// Start runs spec.Shell on a new pseudo-terminal. The shell is a session
// leader and the leader of its own process group.
func Start(spec Spec) (Process, error) {
	size := ClampSize(spec.Size)
	cmd := exec.Command(spec.Shell, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	master, err := pty.StartWithAttrs(cmd,
		&pty.Winsize{Rows: uint16(size.Rows), Cols: uint16(size.Cols)},
		&syscall.SysProcAttr{Setsid: true, Setctty: true})
	if err != nil {
		return nil, err
	}
	p := &unixProc{master: master, pid: cmd.Process.Pid, exited: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		p.code = cmd.ProcessState.ExitCode() // -1 when killed by a signal
		_ = err
		close(p.exited)
	}()
	return p, nil
}

func (p *unixProc) Read(b []byte) (int, error)  { return p.master.Read(b) }
func (p *unixProc) Write(b []byte) (int, error) { return p.master.Write(b) }

func (p *unixProc) Resize(s Size) error {
	s = ClampSize(s)
	return pty.Setsize(p.master, &pty.Winsize{Rows: uint16(s.Rows), Cols: uint16(s.Cols)})
}

func (p *unixProc) Wait() (int, error) {
	<-p.exited
	return p.code, nil
}

// Kill hangs the terminal up, gives the group two seconds to leave, then
// kills what is left of the group and of the session.
func (p *unixProc) Kill() error {
	p.killOnce.Do(func() {
		p.master.Close() // the kernel hangs up the foreground group
		syscall.Kill(-p.pid, syscall.SIGHUP)
		select {
		case <-p.exited:
		case <-time.After(hupGrace):
		}
		syscall.Kill(-p.pid, syscall.SIGKILL)
		killSession(p.pid)
		select {
		case <-p.exited:
		case <-time.After(killReaped):
		}
	})
	return nil
}
