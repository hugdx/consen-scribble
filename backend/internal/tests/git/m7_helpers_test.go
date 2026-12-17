package gittests

import (
	"fmt"
	"testing"
	"time"

	. "consen-scribble/internal/git"
)

// waitProc polls the process registry until a started git process with the
// given directory and first argument shows up.
func waitProc(t *testing.T, dir, arg0 string) GitProcess {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range RunningProcesses() {
			if p.Dir == dir && len(p.Args) > 0 && p.Args[0] == arg0 && p.PID > 0 {
				return p
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no running git %s process in %s", arg0, dir)
	return GitProcess{}
}

// noProcs waits (up to 2 s) until no registered process runs in dir.
func noProcs(t *testing.T, dir string) {
	t.Helper()
	var left []string
	deadline := time.Now().Add(2 * time.Second)
	for {
		left = left[:0]
		for _, p := range RunningProcesses() {
			if p.Dir == dir {
				left = append(left, fmt.Sprintf("%d %v", p.PID, p.Args))
			}
		}
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("processes still registered in %s: %v", dir, left)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
