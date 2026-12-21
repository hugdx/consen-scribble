//go:build !windows

package main

import (
	"gioui.org/app"
	"gioui.org/io/event"
)

func acceptEmoji(*app.Window, event.Event) {}
