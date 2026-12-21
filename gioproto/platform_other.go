//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"

	"gioui.org/io/event"
)

// systemLight reports whether the system uses a light theme.
func systemLight() bool {
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output()
		return !strings.Contains(string(out), "Dark")
	}
	// Ubuntu answers 'default' for its light look.
	out, _ := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
	if s := string(out); strings.Contains(s, "prefer-") {
		return !strings.Contains(s, "dark")
	}
	out, _ = exec.Command("gsettings", "get", "org.gnome.desktop.interface", "gtk-theme").Output() // older desktops
	return !strings.Contains(strings.ToLower(string(out)), "dark")
}

// pickFolder shows the folder dialog of the system; "" when cancelled.
func pickFolder(string) (string, error) {
	cmd := exec.Command("zenity", "--file-selection", "--directory")
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("osascript", "-e", "POSIX path of (choose folder)")
	}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", nil // cancelled
	}
	return strings.TrimSpace(string(out)), err
}

// The functions below are only needed on Windows.
func windowHandle(event.Event) uintptr { return 0 }

func placeWindow(uintptr, uintptr) {}

func enableWindow(uintptr, bool) {}

func passFocus(uintptr, uintptr) {}
