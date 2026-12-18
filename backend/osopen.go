package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"consen-scribble/internal/openfile"
)

// refuseRunnable fails when opening file with its default application would
// run it (a program, script or launcher from the repository) rather than
// show it. mode is the file's mode (0 when it does not exist yet).
func refuseRunnable(file string, mode os.FileMode) error {
	if openfile.Runnable(file, mode, runtime.GOOS, os.Getenv("PATHEXT")) {
		return fmt.Errorf("%s is a program or script and would run instead of opening; use Show in folder to open it deliberately", filepath.Base(file))
	}
	return nil
}

// openSafely opens file with its default application unless that would run
// it. A symlink is judged by its own name and by its target's.
func openSafely(file string) error {
	st, err := os.Stat(file)
	if err != nil {
		return err
	}
	if err := refuseRunnable(file, st.Mode()); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(file); err == nil && real != file {
		if err := refuseRunnable(real, st.Mode()); err != nil {
			return err
		}
	}
	return openDefault(file)
}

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
