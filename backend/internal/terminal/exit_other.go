//go:build !linux && !windows

package terminal

import (
	"syscall"
	"time"
)

// watchExit reaps the shell as soon as it exits, which frees its pid for
// reuse. The group is therefore killed right here, once, and never again.
func (p *unixProc) watchExit() {
	p.cmd.Wait()
	p.code = -1
	if p.cmd.ProcessState != nil {
		p.code = p.cmd.ProcessState.ExitCode() // -1 when killed by a signal
	}
	close(p.exited)

	syscall.Kill(-p.pid, syscall.SIGHUP)
	deadline := time.Now().Add(hupGrace)
	for time.Now().Before(deadline) && syscall.Kill(-p.pid, 0) == nil {
		time.Sleep(50 * time.Millisecond)
	}
	syscall.Kill(-p.pid, syscall.SIGKILL)
	p.treeGone.Store(true)
	close(p.treeDone)
}

func (p *unixProc) reap() {}

func (p *unixProc) killTree() {
	select {
	case <-p.exited:
	default:
		syscall.Kill(-p.pid, syscall.SIGHUP)
		select {
		case <-p.exited:
		case <-time.After(hupGrace):
			syscall.Kill(-p.pid, syscall.SIGKILL)
		}
	}
	select {
	case <-p.treeDone:
	case <-time.After(hupGrace + killReaped):
	}
}
