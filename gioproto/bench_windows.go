package main

import (
	"unicode/utf16"

	"gioui.org/app"
	"gioui.org/io/event"
	"golang.org/x/sys/windows"
)

var postMessage = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")

func viewHandle(e event.Event) uintptr {
	if v, ok := e.(app.Win32ViewEvent); ok {
		return v.HWND
	}
	return 0
}

// postText posts s to the window as the messages keyboard tools cause: a
// Backspace key press for \b, WM_CHAR units for everything else.
func postText(hwnd uintptr, s string) {
	const wmKeyDown, wmKeyUp, wmChar, vkBack = 0x100, 0x101, 0x102, 0x08
	for _, r := range s {
		if r == '\b' {
			postMessage.Call(hwnd, wmKeyDown, vkBack, 0x000E0001)
			postMessage.Call(hwnd, wmKeyUp, vkBack, 0xC00E0001)
			continue
		}
		for _, c := range utf16.Encode([]rune{r}) {
			postMessage.Call(hwnd, wmChar, uintptr(c), 1)
		}
	}
}
