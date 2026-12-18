//go:build windows

package terminal

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// closeBound is how long Kill waits for ClosePseudoConsole. Before
	// Windows 11 24H2 it can wait for the output to be drained.
	closeBound = 2 * time.Second
	// drainGrace gives the output pump time to read what the shell wrote
	// before it exited, before the console is closed (which ends the output
	// pipe). It stays below the manager's 250 ms drain wait, so the reader
	// normally ends first and the manager does not wait out its timeout.
	drainGrace = 150 * time.Millisecond
)

var errConPTYMissing = errors.New("The console needs Windows 10 version 1809 or later.")

type conProc struct {
	hpcMu  sync.Mutex // guards hpc; 0 once the console was handed to the close path
	hpc    windows.Handle
	job    windows.Handle
	proc   windows.Handle
	thread windows.Handle

	inMu  sync.RWMutex // guards in
	in    windows.Handle
	outMu sync.RWMutex // guards out
	out   windows.Handle

	killed atomic.Bool
	exited chan struct{} // closed when the shell has exited; code is valid then
	code   int

	shutdownOnce sync.Once
	shutdownDone chan struct{}
}

// Start runs spec.Shell on a new pseudo console. The shell is created
// suspended, put into a kill-on-close job object and then resumed, so none of
// its children can escape the job.
func Start(spec Spec) (Process, error) {
	if err := windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find(); err != nil {
		return nil, errConPTYMissing
	}
	env, err := EnvBlock(spec.Env)
	if err != nil {
		return nil, err
	}
	var envPtr *uint16
	if len(env) > 0 {
		envPtr = &env[0]
	}
	shell := ResolveShellPath(spec.Shell, exec.LookPath, os.Getenv("SystemRoot"))
	app, err := windows.UTF16PtrFromString(shell)
	if err != nil {
		return nil, err
	}
	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{shell}, spec.Args...)))
	if err != nil {
		return nil, err
	}
	var dir *uint16
	if spec.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(spec.Dir); err != nil {
			return nil, err
		}
	}

	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		windows.CloseHandle(inRead)
		windows.CloseHandle(inWrite)
		return nil, err
	}
	// The pseudo console owns duplicates of its two ends, so the parent
	// closes them once the process exists (or the start failed).
	defer windows.CloseHandle(inRead)
	defer windows.CloseHandle(outWrite)
	fail := func(err error) (Process, error) {
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		return nil, err
	}

	cols, rows := ConsoleCoord(spec.Size)
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: cols, Y: rows}, inRead, outWrite, 0, &hpc); err != nil {
		return fail(err)
	}
	failConsole := func(err error) (Process, error) {
		// Close our pipe ends first so conhost cannot block on a full pipe.
		windows.CloseHandle(inWrite)
		windows.CloseHandle(outRead)
		windows.ClosePseudoConsole(hpc)
		return nil, err
	}

	al, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return failConsole(err)
	}
	// The attribute value is the HPCON itself, not a pointer to it.
	if err := al.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		al.Delete()
		return failConsole(err)
	}

	job, err := newKillOnCloseJob()
	if err != nil {
		al.Delete()
		return failConsole(err)
	}

	si := windows.StartupInfoEx{ProcThreadAttributeList: al.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	// Without STARTF_USESTDHANDLES the child inherits the parent's standard
	// handles when they are redirected (a pipe, as in CI or when started from
	// another program) and bypasses the pseudo console. Null handles make it use
	// the pseudo console for all three.
	si.Flags |= windows.STARTF_USESTDHANDLES
	var pi windows.ProcessInformation
	err = windows.CreateProcess(app, cmdline, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT|windows.CREATE_SUSPENDED,
		envPtr, dir, &si.StartupInfo, &pi)
	al.Delete()
	if err != nil {
		windows.CloseHandle(job)
		return failConsole(err)
	}
	abort := func(err error) (Process, error) {
		windows.CloseHandle(job) // kills the suspended process if it was assigned
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Thread)
		windows.CloseHandle(pi.Process)
		return failConsole(err)
	}
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		return abort(err)
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		return abort(err)
	}

	p := &conProc{hpc: hpc, job: job, proc: pi.Process, thread: pi.Thread, in: inWrite, out: outRead,
		exited: make(chan struct{}), shutdownDone: make(chan struct{})}
	go p.watch()
	return p, nil
}

func newKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// watch records the exit code from the process handle (the console's output
// pipe stays open after the shell exits), then, after a short grace for the
// pump to read the last output, closes the console so the reader ends.
func (p *conProc) watch() {
	windows.WaitForSingleObject(p.proc, windows.INFINITE)
	var code uint32
	if err := windows.GetExitCodeProcess(p.proc, &code); err != nil || p.killed.Load() {
		p.code = -1
	} else {
		p.code = int(int32(code)) // NTSTATUS codes come out negative
	}
	close(p.exited)
	windows.CloseHandle(p.thread)
	windows.CloseHandle(p.proc)
	select {
	case <-time.After(drainGrace):
	case <-p.shutdownDone:
	}
	p.shutdown()
}

func (p *conProc) Read(b []byte) (int, error) {
	if p.killed.Load() {
		return 0, io.EOF
	}
	p.outMu.RLock()
	defer p.outMu.RUnlock()
	if p.out == 0 {
		return 0, io.EOF
	}
	var n uint32
	err := windows.ReadFile(p.out, b, &n, nil)
	if n > 0 {
		return int(n), nil
	}
	if err == nil || err == windows.ERROR_BROKEN_PIPE {
		return 0, io.EOF
	}
	return 0, err
}

func (p *conProc) Write(b []byte) (int, error) {
	p.inMu.RLock()
	defer p.inMu.RUnlock()
	if p.in == 0 {
		return 0, io.ErrClosedPipe
	}
	var total int
	for len(b) > 0 {
		var n uint32
		if err := windows.WriteFile(p.in, b, &n, nil); err != nil {
			return total, err
		}
		total += int(n)
		b = b[n:]
	}
	return total, nil
}

func (p *conProc) Resize(s Size) error {
	cols, rows := ConsoleCoord(s)
	p.hpcMu.Lock()
	defer p.hpcMu.Unlock()
	if p.hpc == 0 { // the console is closed or closing
		return nil
	}
	return windows.ResizePseudoConsole(p.hpc, windows.Coord{X: cols, Y: rows})
}

func (p *conProc) Wait() (int, error) {
	<-p.exited
	return p.code, nil
}

// Kill ends the whole tree and releases the console. It is safe to call twice.
func (p *conProc) Kill() error {
	p.killed.Store(true)
	p.shutdown()
	return nil
}

// shutdown runs once: terminate and close the job (the tree dies), keep
// draining the output so ClosePseudoConsole cannot block on a full pipe, close
// the console (bounded), then release the pipes after the drainer ends.
func (p *conProc) shutdown() {
	p.shutdownOnce.Do(func() {
		defer close(p.shutdownDone)
		windows.TerminateJobObject(p.job, 1)
		windows.CloseHandle(p.job)

		drained := make(chan struct{})
		go func() {
			defer close(drained)
			buf := make([]byte, 4096)
			for {
				p.outMu.RLock()
				var n uint32
				err := windows.ReadFile(p.out, buf, &n, nil)
				p.outMu.RUnlock()
				if err != nil {
					return
				}
			}
		}()
		p.hpcMu.Lock()
		hpc := p.hpc
		p.hpc = 0
		p.hpcMu.Unlock()
		closed := make(chan struct{})
		go func() {
			windows.ClosePseudoConsole(hpc)
			close(closed)
		}()
		// When the bound expires the close goroutine, the drainer and the
		// pipe handles are left to finish on their own: a leak on purpose,
		// because waiting longer would hang Kill (and the app's shutdown).
		select {
		case <-closed:
		case <-time.After(closeBound):
		}
		go func() {
			<-drained
			p.outMu.Lock()
			windows.CloseHandle(p.out)
			p.out = 0
			p.outMu.Unlock()
			p.inMu.Lock()
			windows.CloseHandle(p.in)
			p.in = 0
			p.inMu.Unlock()
		}()
	})
}
