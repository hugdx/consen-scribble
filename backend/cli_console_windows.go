//go:build windows

package main

import (
	"os"
	"syscall"
)

// attachParentConsole lets a GUI-subsystem binary print help, version and
// usage errors to the console it was started from. When there is none (started
// from Explorer) nothing is printed. A standard handle that is already valid
// (redirected to a file or pipe) is left alone.
func attachParentConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS = (DWORD)-1
	if r, _, _ := k32.NewProc("AttachConsole").Call(attachParentProcess); r == 0 {
		return
	}
	reopen := func(std *os.File, id int) {
		h, err := syscall.GetStdHandle(id)
		if err == nil && h != 0 && h != syscall.InvalidHandle {
			return
		}
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			*std = *f
		}
	}
	reopen(os.Stdout, syscall.STD_OUTPUT_HANDLE)
	reopen(os.Stderr, syscall.STD_ERROR_HANDLE)
}
