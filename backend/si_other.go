//go:build !linux

package main

// singleInstanceOwned is only needed on Linux: Windows and macOS forward the
// command line before OnStartup runs.
func singleInstanceOwned(string) bool { return false }
