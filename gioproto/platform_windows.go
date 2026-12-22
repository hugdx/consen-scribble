package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"gioui.org/app"
	"gioui.org/io/event"
)

// Gio makes only the threads of its windows aware of the scale of the screen.
// While a button is held Windows then goes by the process and reports pointer
// positions divided by the scale, so that dragged things jump away.
func init() {
	const perMonitorV2 = ^uintptr(3)                                                                           // -4
	if f := windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext"); f.Find() == nil { // Windows 10 1703
		f.Call(perMonitorV2)
	}
}

// systemLight reports whether Windows uses the light theme for apps.
func systemLight() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 1
}

type browseInfo struct {
	owner, root uintptr
	display     *uint16
	title       *uint16
	flags       uint32
	callback    uintptr
	param       uintptr
	image       int32
}

// pickFolder shows the folder dialog of Windows; "" when cancelled.
func pickFolder(string) (string, error) {
	// COM belongs to a thread: keep this one until the dialog is done.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	const onlyFolders, editBox, newStyle = 0x1, 0x10, 0x40
	shell := windows.NewLazySystemDLL("shell32.dll")
	var name [windows.MAX_PATH]uint16
	title, err := syscall.UTF16PtrFromString(tr("Choose a folder"))
	if err != nil {
		return "", err
	}
	owner, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("GetForegroundWindow").Call()
	info := browseInfo{owner: owner, display: &name[0], title: title, flags: onlyFolders | editBox | newStyle}
	id, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return "", nil
	}
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree").Call(id)
	var path [32768]uint16
	ok, _, err := shell.NewProc("SHGetPathFromIDListEx").Call(id, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0)
	if ok == 0 {
		return "", err
	}
	return windows.UTF16ToString(path[:]), nil
}

// windowHandle is the handle that e tells, else 0.
func windowHandle(e event.Event) uintptr {
	if v, ok := e.(app.Win32ViewEvent); ok {
		return v.HWND
	}
	return 0
}

type winRect struct{ left, top, right, bottom int32 }

// placeWindow makes owner the owner of h, so that h stays in front of it, and
// puts h over the middle of owner. Call it on the thread of h.
func placeWindow(h, owner uintptr) {
	if h == 0 || owner == 0 {
		return
	}
	const hwndParent = ^uintptr(7) // GWLP_HWNDPARENT = -8: sets the owner
	user32.NewProc("SetWindowLongPtrW").Call(h, hwndParent, owner)
	var a, b winRect
	rect := user32.NewProc("GetWindowRect")
	rect.Call(owner, uintptr(unsafe.Pointer(&a)))
	rect.Call(h, uintptr(unsafe.Pointer(&b)))
	x := (a.left+a.right)/2 - (b.right-b.left)/2
	y := max((a.top+a.bottom)/2-(b.bottom-b.top)/2, 0)
	const noSize, noZOrder, noActivate = 0x1, 0x4, 0x10
	user32.NewProc("SetWindowPos").Call(h, 0, uintptr(x), uintptr(y), 0, 0, noSize|noZOrder|noActivate)
}

// enableWindow lets the user click and type in h, or not. Windows sends
// messages to h and waits for them: never call it with uiLock held.
func enableWindow(h uintptr, on bool) {
	if h == 0 {
		return
	}
	var v uintptr
	if on {
		v = 1
	}
	user32.NewProc("EnableWindow").Call(h, v)
}

// passFocus activates to when from is the active window. The program may do
// that only while it is active itself: call it before from is gone.
func passFocus(from, to uintptr) {
	if h, _, _ := user32.NewProc("GetForegroundWindow").Call(); h != 0 && h == from {
		user32.NewProc("SetForegroundWindow").Call(to)
	}
}
