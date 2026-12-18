package git

import (
	"context"
	"os/exec"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"consen-scribble/internal/cmdlog"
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

	logID   int64           // command log entry
	cmd     *exec.Cmd       // set by command(); its ProcessState gives the exit code
	parent  context.Context // the caller's ctx, before the per-command WithCancel
	output  string          // redacted stderr tail, set before release on failure
	stopped atomic.Bool     // ended on purpose (ErrStopStream, capped output)
}

var (
	procsMu  sync.Mutex
	procs    = map[int64]*procEntry{}
	procNext atomic.Int64
)

func registerProc(parent context.Context, dir string, args []string, opID string, cancel context.CancelFunc) *procEntry {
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
		parent: parent,
	}
	e.logID = cmdlog.Start("git", dir, red, opID)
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
		e.finishLog()
		e.cancel()
		if e.rel != nil {
			e.rel()
		}
	})
}

// setOutput records the (already redacted) error output for the command log.
func (e *procEntry) setOutput(s string) {
	e.mu.Lock()
	e.output = s
	e.mu.Unlock()
}

// finishLog completes the command log entry. It runs before e.cancel, so a
// cancelled parent context still means the user (or KillProcesses) did it.
func (e *procEntry) finishLog() {
	exit := -1
	if e.cmd != nil && e.cmd.ProcessState != nil {
		exit = e.cmd.ProcessState.ExitCode()
	}
	e.mu.Lock()
	out := e.output
	e.mu.Unlock()
	stopped := e.stopped.Load()
	if stopped {
		exit, out = 0, ""
	}
	cancelled := !stopped && exit != 0 && (e.wasKilled() || (e.parent != nil && e.parent.Err() != nil))
	if cancelled {
		exit = -1 // taskkill on Windows exits 1
	}
	cmdlog.Finish(e.logID, exit, cancelled, out)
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

// PrepareChild gives a child process that is not git (a user script) the same
// treatment as git children: no console window on Windows, its own process
// group on Unix, and a Cancel that kills the whole tree.
func PrepareChild(cmd *exec.Cmd) { hideWindow(cmd) }
