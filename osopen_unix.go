//go:build !windows && !darwin

package main

import (
	"net/url"
	"os/exec"
	"path/filepath"
)

// openDefault opens file with its associated application.
func openDefault(file string) error { return startDetached("xdg-open", file) }

// showInFolder opens the file manager with path selected through the
// freedesktop FileManager1 D-Bus interface, falling back to opening the
// parent folder.
func showInFolder(path string) error {
	u := (&url.URL{Scheme: "file", Path: path}).String()
	err := exec.Command("dbus-send", "--session", "--print-reply", "--dest=org.freedesktop.FileManager1",
		"--type=method_call", "/org/freedesktop/FileManager1", "org.freedesktop.FileManager1.ShowItems",
		"array:string:"+u, "string:").Run()
	if err == nil {
		return nil
	}
	return startDetached("xdg-open", filepath.Dir(path))
}
