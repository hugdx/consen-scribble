//go:build windows

package git

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideWindow stops a console window from flashing for every git call.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
