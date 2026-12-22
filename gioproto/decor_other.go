//go:build !((linux && !android) || freebsd || openbsd)

package main

import "gioui.org/io/event"

// waylandView reports whether e says the window is a Wayland one: never here.
func waylandView(event.Event) bool { return false }
