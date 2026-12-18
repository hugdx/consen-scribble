//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

// forwardExitCode is the exit code of a second process that forwarded its
// command line (cli.Usage documents 1 on Linux).
const forwardExitCode = 1

// singleInstanceSupported reports whether the session bus answers within 1 s.
// v3's single-instance runs on D-Bus and would os.Exit(1) from
// application.New without one, so the app then starts without it. The probe
// is skipped (false) when DBUS_SESSION_BUS_ADDRESS is unset (or "autolaunch:",
// which godbus treats the same) and neither /run/user/<uid>/bus nor
// /run/user/<uid>/dbus-session exists: godbus would then autolaunch dbus-launch,
// which the 1 s timeout does not bound. A bus that answers but refuses
// RequestName (a sandbox) still makes v3 exit with status 1; not detectable here.
func singleInstanceSupported() bool {
	if addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); addr == "" || addr == "autolaunch:" {
		if !sessionBusFileExists() {
			return false
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// sessionBusFileExists reports whether one of the per-user session bus files
// godbus looks for exists.
func sessionBusFileExists() bool {
	for _, name := range []string{"bus", "dbus-session"} {
		if _, err := os.Stat(fmt.Sprintf("/run/user/%d/%s", os.Getuid(), name)); err == nil {
			return true
		}
	}
	return false
}
