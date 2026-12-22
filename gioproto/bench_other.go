//go:build !windows

package main

import "gioui.org/io/event"

func viewHandle(event.Event) uintptr { return 0 }

func postText(uintptr, string) {}
