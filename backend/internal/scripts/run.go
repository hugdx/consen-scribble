package scripts

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"consen-scribble/internal/cmdlog"
	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

// Result is the outcome of a finished script. Output is the raw tail (last
// 64 KiB) of stdout and stderr together.
type Result struct {
	ExitCode int
	Output   string
}

const maxOutput = 64 << 10

// tail keeps the last maxOutput bytes written to it.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*maxOutput {
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-maxOutput:]...)
	}
	return len(p), nil
}

// String returns the kept bytes, starting at a UTF-8 boundary.
func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.buf
	if len(b) > maxOutput {
		b = b[len(b)-maxOutput:]
		for len(b) > 0 && !utf8.RuneStart(b[0]) {
			b = b[1:]
		}
	}
	return string(b)
}

// resolve finds the executable. A bare name is searched in the enriched PATH
// (a GUI app starts with a minimal one), not in the process PATH. On Windows
// the lookup applies PATHEXT, so the .bat / .cmd guard runs on the result.
func resolve(name string) (string, error) {
	if strings.ContainsAny(name, `/\`) {
		return exec.LookPath(name)
	}
	for _, dir := range filepath.SplitList(git.EnrichedPath(os.Getenv("PATH"))) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s: executable file not found in PATH", name)
}

// Run starts c in dir and waits for it. stdout and stderr are merged; each
// line (split on \n, \r\n or \r) goes to onLine, which may be nil. A non-zero
// exit is a result, not an error; a start failure is an error; cancelling ctx
// kills the process tree and returns git.ErrCancelled. The run is recorded in
// the command log as Kind "script".
func Run(ctx context.Context, c Command, dir string, onLine func(string)) (Result, error) {
	if onLine != nil {
		raw := onLine
		onLine = func(l string) { raw(git.RedactURL(l)) } // credentials in a URL never reach the UI
	}
	logID := cmdlog.Start("script", dir, []string{git.RedactURL(c.Display)}, git.OpIDFrom(ctx))
	res, cancelled, err := run(ctx, c, dir, onLine)
	switch {
	case cancelled:
		cmdlog.Finish(logID, -1, true, git.RedactURL(res.Output))
	case err != nil:
		cmdlog.Finish(logID, -1, false, git.RedactURL(err.Error()))
	default:
		cmdlog.Finish(logID, res.ExitCode, false, git.RedactURL(res.Output))
	}
	if cancelled {
		return res, git.ErrCancelled
	}
	return res, err
}

func run(ctx context.Context, c Command, dir string, onLine func(string)) (res Result, cancelled bool, err error) {
	path, err := resolve(c.Name)
	if err != nil {
		return Result{}, ctx.Err() != nil, err
	}
	if runtime.GOOS == "windows" && isBatch(path) {
		return Result{}, false, errBatNeedsShell
	}
	cmd := exec.CommandContext(ctx, path, c.Args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+git.EnrichedPath(os.Getenv("PATH")), "GIT_TERMINAL_PROMPT=0")
	cmd.Env = append(cmd.Env, c.Env...)
	git.PrepareChild(cmd)
	// A grandchild that keeps the pipe open must not block Wait after a cancel.
	cmd.WaitDelay = 3 * time.Second

	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var kept tail
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		src := io.TeeReader(pr, &kept)
		sc := bufio.NewScanner(src)
		sc.Buffer(make([]byte, 0, 64<<10), 256<<10)
		sc.Split(git.ScanLinesCR)
		for sc.Scan() {
			if l := strings.TrimSpace(sc.Text()); l != "" && onLine != nil {
				onLine(l)
			}
		}
		_, _ = io.Copy(io.Discard, src) // keep draining if the scanner gave up
	}()

	if err := cmd.Start(); err != nil {
		pw.Close()
		<-readDone
		return Result{}, ctx.Err() != nil, err
	}
	werr := cmd.Wait()
	pw.Close()
	<-readDone
	res.Output = kept.String()
	if ctx.Err() != nil {
		return res, true, nil
	}
	var ee *exec.ExitError
	switch {
	case werr == nil:
	case errors.As(werr, &ee):
		res.ExitCode = ee.ExitCode()
	case errors.Is(werr, exec.ErrWaitDelay):
		// The program ended, but a child still held the pipe: not a failure.
		if cmd.ProcessState != nil {
			res.ExitCode = cmd.ProcessState.ExitCode()
		}
	default:
		return res, false, werr
	}
	return res, false, nil
}

// lastLines returns the last n non-empty lines of s, joined with newlines.
func lastLines(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"))
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// RunBefore runs the enabled scripts of event one after another. The first
// failure (exit code, start error or cancel) stops the chain and is returned;
// the operation must then not run.
func RunBefore(ctx context.Context, list []settings.Script, event, root string, vars map[string][]string, onLine func(string)) error {
	host := HostFor(runtime.GOOS)
	for _, s := range ForEvent(list, event) {
		c, err := BuildCommandWith(runtime.GOOS, s, vars, root, host)
		if err != nil {
			return fmt.Errorf("script \"%s\" (%s): %w", s.Name, event, err)
		}
		res, err := Run(ctx, c, root, onLine)
		if err != nil {
			if errors.Is(err, git.ErrCancelled) {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return &TimeoutError{Name: s.Name, Event: event}
				}
				return err
			}
			return fmt.Errorf("script \"%s\" (%s): %s", s.Name, event, git.RedactURL(err.Error()))
		}
		if res.ExitCode != 0 {
			msg := fmt.Sprintf("script \"%s\" (%s) failed with exit code %d", s.Name, event, res.ExitCode)
			if out := lastLines(res.Output, 20); out != "" {
				msg += ":\n" + out
			}
			return errors.New(git.RedactURL(msg))
		}
	}
	return nil
}

// Done reports one finished after-event script.
type Done struct {
	Name, Event string
	ExitCode    int
	Output      string
	Err         error
}

// StartAfter runs every enabled script of event in the background, one at a
// time in list order (like RunBefore), and calls onDone (which may be nil)
// after each. It returns at once; vars is only read. Cancelling ctx stops it.
func StartAfter(ctx context.Context, list []settings.Script, event, root string, vars map[string][]string, onDone func(Done)) {
	scripts := ForEvent(list, event)
	if len(scripts) == 0 {
		return
	}
	go func() {
		host := HostFor(runtime.GOOS)
		for _, s := range scripts {
			d := Done{Name: s.Name, Event: event}
			if c, err := BuildCommandWith(runtime.GOOS, s, vars, root, host); err != nil {
				d.Err = err
			} else if res, err := Run(ctx, c, root, nil); err != nil {
				d.Err = err
			} else {
				d.ExitCode, d.Output = res.ExitCode, res.Output
			}
			if onDone != nil {
				onDone(d)
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
}

// TimeoutError is returned by RunBefore when the context deadline ended a
// script. It unwraps to git.ErrCancelled.
type TimeoutError struct{ Name, Event string }

func (e *TimeoutError) Error() string { return fmt.Sprintf("script \"%s\" timed out", e.Name) }
func (e *TimeoutError) Unwrap() error { return git.ErrCancelled }

// Tail returns the last n bytes of s, starting at a UTF-8 boundary.
func Tail(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

// Reportable says whether a finished script goes to script:finished: always
// for a manual run, only on failure for an after-event script.
func Reportable(d Done, manual bool) bool {
	return manual || d.Err != nil || d.ExitCode != 0
}

// PullEvents returns the before and after event of a pull: a pull in "fetch"
// mode is a fetch.
func PullEvents(mode string) (before, after string) {
	if mode == "fetch" {
		return "beforeFetch", "afterFetch"
	}
	return "beforePull", "afterPull"
}
