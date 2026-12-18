//go:build !linux && !windows

package terminal

// killSession does nothing: only Linux can list a session's processes.
func killSession(sid int) {}
