package main

import (
	"unicode/utf16"

	"golang.org/x/sys/windows"

	"gioui.org/app"
	"gioui.org/io/event"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	callWindowProc = user32.NewProc("CallWindowProcW")
	gioProc        uintptr // Gio's window procedure
	highSurrogate  rune
	emojiHwnd      uintptr
	emojiProc      = windows.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
		const wmChar, wmUnichar = 0x102, 0x109
		if msg == wmChar {
			switch r := rune(w); {
			case r >= 0xd800 && r < 0xdc00:
				highSurrogate = r
				return 0
			case r >= 0xdc00 && r < 0xe000:
				msg, w = wmUnichar, uintptr(utf16.DecodeRune(highSurrogate, r))
				highSurrogate = 0
			}
		}
		res, _, _ := callWindowProc.Call(gioProc, hwnd, msg, w, l)
		return res
	})
)

// acceptEmoji makes characters outside the BMP work: Windows sends them as two
// WM_CHAR messages, and Gio drops both halves. It runs on the window's event
// loop; Windows calls the procedure on the thread of the window.
func acceptEmoji(w *app.Window, e event.Event) {
	v, ok := e.(app.Win32ViewEvent)
	if !ok || v.HWND == 0 || v.HWND == emojiHwnd {
		return
	}
	emojiHwnd = v.HWND
	w.Run(func() {
		const gwlpWndProc = ^uintptr(3) // -4
		get, set := user32.NewProc("GetWindowLongPtrW"), user32.NewProc("SetWindowLongPtrW")
		if gioProc, _, _ = get.Call(v.HWND, gwlpWndProc); gioProc != 0 {
			set.Call(v.HWND, gwlpWndProc, emojiProc)
		}
	})
}
