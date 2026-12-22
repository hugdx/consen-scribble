//go:build (linux && !android) || freebsd || openbsd

package main

import (
	"gioui.org/app"
	"gioui.org/io/event"
)

// waylandView reports whether e says the window is a Wayland one.
func waylandView(e event.Event) bool {
	v, ok := e.(app.WaylandViewEvent)
	return ok && v.Valid()
}
