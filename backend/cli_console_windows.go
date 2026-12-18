//go:build windows

package main

import (
	"os"

	"consen-scribble/internal/clireq"

	"golang.org/x/sys/windows"
)

// attachParentConsole lets a GUI-subsystem binary print help, version and
// usage errors to the console it was started from. When there is none (started
// from Explorer) nothing is printed.
//
// Which streams need it is decided before attaching, from the handles Go
// captured at start: after AttachConsole, GetStdHandle would return the new
// console handle and hide that os.Stdout / os.Stderr are still invalid. A
// stream that is redirected (file or pipe) is left alone.
func attachParentConsole() {
	need := func(f *os.File) bool {
		fd := f.Fd()
		var ft uint32
		if fd != 0 && fd != ^uintptr(0) {
			ft, _ = windows.GetFileType(windows.Handle(fd))
		}
		return clireq.ConsoleStreamNeedsReopen(fd, ft)
	}
	out, errs := need(os.Stdout), need(os.Stderr)
	if !out && !errs {
		return
	}
	attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS = (DWORD)-1
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return
	}
	// Assign the variables: they may be nil when the start-up handle was invalid.
	if out {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
		}
	}
	if errs {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stderr = f
		}
	}
}
