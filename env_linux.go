//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// When the app is started from a terminal inside a snap-packaged app (IntelliJ,
// VS Code, ...), the snap's SNAP_* variables leak into our environment.
// WebKitGTK then believes it runs inside snap confinement and its helper
// processes fail, so the window closes silently right after start.
// Strip them unless the app itself is the snap. Runs before GTK initialises.
func init() {
	snap := os.Getenv("SNAP")
	if snap == "" {
		return
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil && strings.HasPrefix(real, snap+"/") {
			return // we are the snap: keep its environment
		}
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "SNAP") || strings.HasPrefix(name, "GIO_LAUNCHED_DESKTOP_FILE") {
			_ = os.Unsetenv(name)
		}
	}
}
