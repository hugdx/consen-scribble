package main

import (
	"os/exec"
)

// startDetached starts a program without waiting for it (it is reaped in the
// background so it does not linger as a zombie).
func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
