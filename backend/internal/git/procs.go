package git

import (
	"context"
	"os/exec"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// GitProcess describes one running git child started by a Runner.
type GitProcess struct {
	ID      int64    `json:"id"`
	PID     int      `json:"pid"` // 0 until started
	Dir     string   `json:"dir"`
	Args    []string `json:"args"` // without baseArgs, RedactURL applied
	OpID    string   `json:"opId"`
	Started int64    `json:"started"` // unix milliseconds
}

// procEntry is one registered process. command() creates it; release removes it.
type procEntry struct {
	mu     sync.Mutex
	info   GitProcess
	cancel context.CancelFunc
	killed atomic.Bool
	done   sync.Once
	rel    func() // askpass release
}

var (
	procsMu  sync.Mutex
	procs    = map[int64]*procEntry{}
	procNext atomic.Int64
)

func registerProc(dir string, args []string, opID string, cancel context.CancelFunc) *procEntry {
	red := make([]string, len(args))
	for i, a := range args {
		red[i] = RedactURL(a)
	}
	e := &procEntry{
		info: GitProcess{
			ID: procNext.Add(1), Dir: dir, Args: red, OpID: opID,
			Started: time.Now().UnixMilli(),
		},
		cancel: cancel,
	}
	procsMu.Lock()
	procs[e.info.ID] = e
	procsMu.Unlock()
	return e
}

func (e *procEntry) setPID(pid int) {
	e.mu.Lock()
	e.info.PID = pid
	e.mu.Unlock()
}

// release unregisters the process, cancels its context and runs the askpass
// release. It is safe to call more than once.
func (e *procEntry) release() {
	e.done.Do(func() {
		procsMu.Lock()
		delete(procs, e.info.ID)
		procsMu.Unlock()
		e.cancel()
		if e.rel != nil {
			e.rel()
		}
	})
}

// wasKilled reports whether KillProcesses cancelled this process.
func (e *procEntry) wasKilled() bool { return e.killed.Load() }

// startCmd starts cmd and records its PID in the registry entry.
func startCmd(cmd *exec.Cmd, e *procEntry) error {
	if err := cmd.Start(); err != nil {
		if e.wasKilled() {
			return ErrCancelled
		}
		return err
	}
	e.setPID(cmd.Process.Pid)
	return nil
}

// RunningProcesses lists the git processes started by this app, sorted by ID.
func RunningProcesses() []GitProcess {
	procsMu.Lock()
	list := make([]*procEntry, 0, len(procs))
	for _, e := range procs {
		list = append(list, e)
	}
	procsMu.Unlock()
	out := make([]GitProcess, 0, len(list))
	for _, e := range list {
		e.mu.Lock()
		g := e.info
		e.mu.Unlock()
		g.Args = append([]string{}, g.Args...)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// KillProcesses cancels every registered process and returns how many there were.
// Their callers get ErrCancelled.
func KillProcesses() int {
	procsMu.Lock()
	list := make([]*procEntry, 0, len(procs))
	for _, e := range procs {
		list = append(list, e)
	}
	procsMu.Unlock()
	for _, e := range list {
		e.killed.Store(true)
		e.cancel()
	}
	return len(list)
}
