//go:build linux

package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// forwardExitCode is the exit code of a second process that forwarded its
// command line (cli.Usage documents 1 on Linux).
const forwardExitCode = 1

// singleInstanceSupported reports whether the session bus answers within 1 s.
// v3's single-instance runs on D-Bus and would os.Exit(1) from
// application.New without one, so the app then starts without it.
func singleInstanceSupported() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
