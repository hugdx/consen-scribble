//go:build !linux

package main

// forwardExitCode is the exit code of a second process that forwarded its
// command line (cli.Usage documents 0 on Windows and macOS).
const forwardExitCode = 0

// singleInstanceSupported is always true off Linux: no session bus is needed.
func singleInstanceSupported() bool { return true }
