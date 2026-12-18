//go:build linux

package terminal

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// killSession kills every process whose session id is sid. Jobs that an
// interactive shell moved to their own process group stay in the session.
// It repeats until a pass finds nothing (at most 5 passes), because a killed
// process can have forked just before.
func killSession(sid int) {
	for range 5 {
		if !killSessionPass(sid) {
			return
		}
	}
}

func killSessionPass(sid int) (found bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	self := os.Getpid()
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		// pid (comm) state ppid pgrp session ...; comm may hold spaces and ')'.
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		f := strings.Fields(s[i+1:])
		if len(f) < 4 || f[0] == "Z" {
			continue
		}
		if got, err := strconv.Atoi(f[3]); err == nil && got == sid {
			syscall.Kill(pid, syscall.SIGKILL)
			found = true
		}
	}
	return found
}
