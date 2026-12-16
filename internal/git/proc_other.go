//go:build !windows

package git

import (
	"os/exec"
	"syscall"
)

// hideWindow (Unix): run git in its own session so that
//   - it has no controlling terminal: ssh/credential prompts fail fast instead
//     of blocking on the terminal the app was started from;
//   - cancelling kills the whole process group (git-remote-https, ssh, ...),
//     not just git, so pipes close and Wait returns.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
