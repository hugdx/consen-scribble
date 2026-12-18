//go:build !windows

package main

// attachParentConsole is a no-op: only Windows GUI-subsystem binaries have no
// console of their own.
func attachParentConsole() {}
