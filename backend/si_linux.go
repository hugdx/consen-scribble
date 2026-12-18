//go:build linux

package main

import (
	"strings"

	"github.com/godbus/dbus/v5"
)

// singleInstanceOwned reports whether another process already owns the Wails
// single-instance D-Bus name. Wails then forwards the command line and exits
// from inside its own start-up (after starting OnStartup), so the caller
// postpones start-up work. The name is Wails v2.17.3's:
// "org.wails_app_<id with '-' and '.' replaced by '_'>.SingleInstance"
// (internal/frontend/desktop/linux/single_instance.go). Any error means false.
func singleInstanceOwned(uniqueID string) bool {
	name := "org.wails_app_" + strings.ReplaceAll(strings.ReplaceAll(uniqueID, "-", "_"), ".", "_") + ".SingleInstance"
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	var owned bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil {
		return false
	}
	return owned
}
