//go:build !windows

package terminal

import (
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const (
	hupGrace   = 2 * time.Second
	killReaped = time.Second
)

type unixProc struct {
	master *os.File
	pid    int
	cmd    *exec.Cmd

	exited   chan struct{} // closed when the shell has exited; code is valid then
	code     int
	treeGone atomic.Bool   // the group and session were signalled for good; no signal may follow
	treeDone chan struct{} // non-Linux: closed when the post-exit tree kill finished
	reapOnce sync.Once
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
	master, err = pollable(master)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return nil, err
	}
	p := &unixProc{master: master, pid: cmd.Process.Pid, cmd: cmd,
		exited: make(chan struct{}), treeDone: make(chan struct{})}
	go p.watchExit()
	return p, nil
}

// pollable returns the master on a non-blocking descriptor owned by the
// runtime poller. creack/pty asks for the descriptor, which leaves the file
// blocking, and then Close neither hangs up nor wakes a pending Read.
func pollable(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0) // atomic: a concurrent fork cannot inherit it
	if err != nil {
		f.Close()
		return nil, err
	}
	f.Close()
	if err := syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "/dev/ptmx"), nil
}

// Pid is the shell's process id.
func (p *unixProc) Pid() int { return p.pid }

func (p *unixProc) Read(b []byte) (int, error)  { return p.master.Read(b) }
func (p *unixProc) Write(b []byte) (int, error) { return p.master.Write(b) }

func (p *unixProc) Resize(s Size) error {
	s = ClampSize(s)
	rc, err := p.master.SyscallConn()
	if err != nil {
		return err
	}
	var ioErr error
	if err := rc.Control(func(fd uintptr) {
		ioErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Row: uint16(s.Rows), Col: uint16(s.Cols)})
	}); err != nil {
		return err
	}
	return ioErr
}

func (p *unixProc) Wait() (int, error) {
	<-p.exited
	return p.code, nil
}

// Kill ends the whole tree. It hangs the terminal up, gives the group two
// seconds to leave, then kills what is left. Signals go to the group only
// while the shell's pid is still reserved (see the platform files).
func (p *unixProc) Kill() error {
	p.killOnce.Do(func() {
		p.master.Close() // the kernel hangs up the foreground group
		p.killTree()
	})
	return nil
}
