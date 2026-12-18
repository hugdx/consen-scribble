//go:build linux

package terminal

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// watchExit notices the shell's exit without reaping it, so the zombie keeps
// its pid, process group id and session id reserved for the later group kill.
func (p *unixProc) watchExit() {
	var info unix.Siginfo
	var err error
	for {
		err = unix.Waitid(unix.P_PID, p.pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if err != syscall.EINTR {
			break
		}
	}
	p.code = -1
	if err == nil && info.Code == 1 { // CLD_EXITED
		// si_status follows signo, errno, code (padded) and si_pid, si_uid.
		off := 24
		if unsafe.Sizeof(uintptr(0)) == 4 {
			off = 20
		}
		p.code = int(*(*int32)(unsafe.Add(unsafe.Pointer(&info), off)))
	}
	close(p.exited)
}

// reap collects the zombie. It must run only after the last signal was sent.
func (p *unixProc) reap() {
	p.reapOnce.Do(func() { go p.cmd.Wait() })
}

func (p *unixProc) killTree() {
	if !p.treeGone.Load() {
		killGroup(p.pid, syscall.SIGHUP)
		select {
		case <-p.exited:
		case <-time.After(hupGrace):
		}
		killGroup(p.pid, syscall.SIGKILL)
		killSession(p.pid)
		p.treeGone.Store(true)
	}
	p.reap()
	select {
	case <-p.exited:
	case <-time.After(killReaped):
	}
}

func killGroup(pgid int, sig syscall.Signal) { syscall.Kill(-pgid, sig) }
