// Package git wraps the system `git` executable. All repository operations go
// through Runner so behaviour (SSH, credential helpers, hooks, config) matches
// the user's command-line git on every OS.
package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Error is returned when git exits with a non-zero status.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = fmt.Sprintf("exit status %d", e.ExitCode)
	}
	return RedactURL(fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), msg))
}

// ErrGitNotFound means no git executable could be located.
var ErrGitNotFound = errors.New("git executable not found in PATH")

// Runner executes git commands inside one working directory.
type Runner struct {
	// Dir is the repository working directory (may be "" for commands like clone/version).
	Dir string
	// GitPath overrides the git binary; empty means look it up in PATH.
	GitPath string

	noRepo bool // NoRepoRunner: git must not look for a repository above Dir
}

var noRepoDirs sync.Map // temp folder -> private empty folder

// NoRepoRunner returns a Runner for commands that must see no repository
// (global and system config, setup checks): it runs in a private empty
// folder under the temp folder, and git does not look above it, so a
// repository planted around the temp folder (another user's /tmp/.git or
// C:\.git) cannot supply config.
func NoRepoRunner() (*Runner, error) {
	base := os.TempDir()
	if v, ok := noRepoDirs.Load(base); ok {
		if st, err := os.Lstat(v.(string)); err == nil && st.IsDir() {
			return &Runner{Dir: v.(string), noRepo: true}, nil
		}
	}
	dir, err := os.MkdirTemp(base, "consen-scribble-norepo-")
	if err != nil {
		return nil, err
	}
	noRepoDirs.Store(base, dir)
	return &Runner{Dir: dir, noRepo: true}, nil
}

// baseArgs are prepended to every invocation to get stable, parseable output.
var baseArgs = []string{
	"-c", "core.quotepath=off",
	"-c", "color.ui=false",
	"-c", "core.pager=cat",
	"--no-optional-locks",
}

func (r *Runner) gitPath() (string, error) {
	if r.GitPath != "" {
		return r.GitPath, nil
	}
	if p, err := exec.LookPath("git"); err == nil {
		return p, nil
	}
	if p := FindGitFallback(); p != "" { // GUI apps often get a minimal PATH
		return p, nil
	}
	return "", ErrGitNotFound
}

// AskpassEnv, when set, is called for every git child process. It returns
// extra environment (so ssh can ask the running app for a passphrase) and a
// release func that is called exactly once after the process has finished.
// It is nil in tests and the CLI.
var AskpassEnv func(opID string) (env []string, release func())

// AskpassQuietEnv is used instead of AskpassEnv for commands run with
// WithoutPrompts. Nil means such commands get no askpass at all.
var AskpassQuietEnv func(opID string) (env []string, release func())

type quietKey struct{}

// WithoutPrompts marks ctx so git never asks the user: the quiet askpass is
// used and credential managers are told not to be interactive.
func WithoutPrompts(ctx context.Context) context.Context {
	return withEnv(context.WithValue(ctx, quietKey{}, true), "GCM_INTERACTIVE=never")
}

type opIDKey struct{}

// WithOpID returns ctx carrying the id of the long-running operation that
// spawns git commands, so passphrase prompts can be tied to that operation.
func WithOpID(ctx context.Context, opID string) context.Context {
	return context.WithValue(ctx, opIDKey{}, opID)
}

// OpIDFrom returns the operation id stored by WithOpID, or "".
func OpIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(opIDKey{}).(string)
	return id
}

type envKey struct{}

// readOnlyCommands never contact a remote and never sign, so they need no
// askpass channel. Leaving it out keeps the hooks, filters, textconv and
// fsmonitor these commands may run from using it to ask for (or replay) a
// passphrase. cat-file is not listed: --filters runs LFS smudge, which may
// download.
var readOnlyCommands = map[string]bool{
	"status": true, "log": true, "show": true, "diff": true, "diff-tree": true, "diff-index": true,
	"diff-files": true, "rev-parse": true, "rev-list": true, "for-each-ref": true, "ls-files": true,
	"ls-tree": true, "config": true, "blame": true, "grep": true, "describe": true, "shortlog": true,
	"merge-base": true, "check-ignore": true, "check-attr": true, "check-ref-format": true,
	"name-rev": true, "count-objects": true, "symbolic-ref": true, "show-ref": true, "var": true,
	"range-diff": true, "whatchanged": true, "cherry": true, "patch-id": true, "hash-object": true,
	"update-index": true, "--version": true, "version": true,
}

// subcommand returns git's subcommand in args, skipping global options
// ("-c k=v" and "-C dir" take a value).
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-c" || a == "-C":
			i++
		case a == "--version":
			return a
		case strings.HasPrefix(a, "-"):
		default:
			return a
		}
	}
	return ""
}

// mayAuthenticate reports whether the git command in args may need the
// askpass channel (credentials, SSH passphrases, SSH signing). Unknown
// commands (aliases included) may.
func mayAuthenticate(args []string) bool { return !readOnlyCommands[subcommand(args)] }

// withEnv returns ctx carrying extra environment for every git child process
// started with it; entries are appended after command's defaults, so they win.
func withEnv(ctx context.Context, env ...string) context.Context {
	prev, _ := ctx.Value(envKey{}).([]string)
	return context.WithValue(ctx, envKey{}, append(append([]string{}, prev...), env...))
}

// command builds the git process and registers it (see RunningProcesses). The
// returned entry's release must be called once after the process has finished
// (it is never nil when err is nil); start the process with startCmd.
func (r *Runner) command(ctx context.Context, args []string) (cmd *exec.Cmd, ent *procEntry, err error) {
	bin, err := r.gitPath()
	if err != nil {
		return nil, nil, err
	}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	cmd = exec.CommandContext(ctx, bin, append(append([]string{}, baseArgs...), args...)...)
	cmd.Dir = r.Dir
	cmd.Env = append(os.Environ(),
		"LC_ALL=C",
		"LANG=C",
		"GIT_TERMINAL_PROMPT=0", // never block on a hidden terminal prompt
		"GIT_EDITOR=true",       // merge/rebase --continue must not open an editor
		"GIT_SEQUENCE_EDITOR=true",
		"PATH="+EnrichedPath(os.Getenv("PATH")), // GUI apps may start with a minimal PATH
	)
	if r.noRepo {
		cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(r.Dir))
	}
	ent = registerProc(parent, r.Dir, args, OpIDFrom(ctx), cancel)
	ent.cmd = cmd
	askpassEnv := AskpassEnv
	if quiet, _ := ctx.Value(quietKey{}).(bool); quiet {
		askpassEnv = AskpassQuietEnv
	}
	if askpassEnv != nil && mayAuthenticate(args) {
		env, rel := askpassEnv(OpIDFrom(ctx))
		cmd.Env = append(cmd.Env, env...)
		ent.rel = rel
	}
	if extra, _ := ctx.Value(envKey{}).([]string); len(extra) > 0 {
		cmd.Env = append(cmd.Env, extra...)
	}
	hideWindow(cmd) // OS-specific: no console flash on Windows
	// If a grandchild (ssh, git-remote-https) keeps our pipes open after git
	// exits or is killed, stop waiting for them after a grace period.
	cmd.WaitDelay = 3 * time.Second
	return cmd, ent, nil
}

// Run executes git with args and returns stdout. stdin may be nil.
func (r *Runner) Run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd, ent, err := r.command(ctx, args)
	if err != nil {
		return nil, err
	}
	defer ent.release()
	var stdout, stderr bytes.Buffer
	if err := feedStdin(cmd, stdin); err != nil {
		return nil, err
	}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := startCmd(cmd, ent); err != nil {
		return nil, cancelled(ctx, err)
	}
	if err := cmd.Wait(); err != nil {
		if ent.wasKilled() {
			return nil, ErrCancelled
		}
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			ent.setOutput(RedactURL(stderr.String()))
			return stdout.Bytes(), &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

// RunString is Run returning stdout as a string with trailing newline trimmed.
func (r *Runner) RunString(ctx context.Context, args ...string) (string, error) {
	out, err := r.Run(ctx, nil, args...)
	return strings.TrimRight(string(out), "\r\n"), err
}

// RunStream executes git and calls onLine for every line written to stderr or
// stdout (progress output uses '\r' as a separator, which is also split on).
// Used for long operations: clone, fetch, pull, push.
func (r *Runner) RunStream(ctx context.Context, onLine func(line string), args ...string) error {
	cmd, ent, err := r.command(ctx, args)
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	stderr := &tailWriter{max: maxStderrTail}
	cmd.Stderr = io.MultiWriter(pw, stderr)
	if err := startCmd(cmd, ent); err != nil {
		ent.release()
		return cancelled(ctx, err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		sc.Split(ScanLinesCR)
		for sc.Scan() {
			if line := strings.TrimSpace(sc.Text()); line != "" && onLine != nil {
				onLine(RedactURL(line))
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	waitErr := cmd.Wait()
	if ee, ok := waitErr.(*exec.ExitError); ok && ee != nil && !ent.wasKilled() {
		ent.setOutput(RedactURL(stderr.String()))
	}
	ent.release()
	_ = pw.Close()
	<-done
	if waitErr != nil {
		if ent.wasKilled() {
			return ErrCancelled
		}
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			return &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return waitErr
	}
	return nil
}

// maxStderrTail bounds the stderr RunStream keeps for its error.
const maxStderrTail = 16 << 10

// tailWriter keeps the last max bytes written; String prefixes "…" when
// earlier output was dropped.
type tailWriter struct {
	max     int
	buf     []byte
	dropped bool
}

func (w *tailWriter) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) >= w.max {
		w.dropped = w.dropped || len(w.buf) > 0 || len(p) > w.max
		w.buf = append(w.buf[:0], p[len(p)-w.max:]...)
		return n, nil
	}
	if over := len(w.buf) + len(p) - w.max; over > 0 {
		w.buf = append(w.buf[:0], w.buf[over:]...)
		w.dropped = true
	}
	w.buf = append(w.buf, p...)
	return n, nil
}

func (w *tailWriter) String() string {
	if w.dropped {
		return "…" + string(w.buf)
	}
	return string(w.buf)
}

// ScanLinesCR splits on '\n', '\r\n' or a lone '\r'. A line longer than
// maxStreamToken bytes is returned in pieces.
func ScanLinesCR(data []byte, atEOF bool) (int, []byte, error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		adv := i + 1
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			adv++
		}
		return adv, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	if len(data) >= maxStreamToken {
		// A line longer than the scanner buffer: emit it in pieces instead
		// of letting the scanner stop with ErrTooLong.
		return maxStreamToken, data[:maxStreamToken], nil
	}
	return 0, nil, nil
}

// maxStreamToken bounds one token of ScanLinesCR; the scanner buffer is larger.
const maxStreamToken = 32 << 10

// versions caches `git --version` per git binary: the installed git does not
// change while the app runs, and ListWorktrees asks on every call.
var versions sync.Map // binary path -> version output

// Version returns the output of `git --version` (cached per git binary; a
// failed call is not cached).
func (r *Runner) Version(ctx context.Context) (string, error) {
	bin, err := r.gitPath()
	if err != nil {
		return "", err
	}
	if v, ok := versions.Load(bin); ok {
		return v.(string), nil
	}
	out, err := r.RunString(ctx, "--version")
	if err == nil {
		versions.Store(bin, out)
	}
	return out, err
}

// TopLevel returns the absolute repository root for r.Dir.
func (r *Runner) TopLevel(ctx context.Context) (string, error) {
	return r.RunString(ctx, "rev-parse", "--show-toplevel")
}

// runCapped runs git and returns at most maxBytes of stdout; when more arrives
// the process is killed and truncated is true (no error). Exit status 1 with
// empty stdout is returned as (nil, false, nil) only when ok1 is true (e.g.
// `git grep` without matches).
func (r *Runner) runCapped(ctx context.Context, maxBytes int, ok1 bool, args ...string) (out []byte, truncated bool, err error) {
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd, ent, err := r.command(cctx, args)
	if err != nil {
		return nil, false, err
	}
	defer ent.release()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err := startCmd(cmd, ent); err != nil {
		return nil, false, cancelled(ctx, err)
	}
	out, readErr := io.ReadAll(io.LimitReader(pipe, int64(maxBytes)+1))
	if len(out) > maxBytes {
		out, truncated = out[:maxBytes], true
		ent.stopped.Store(true)
		cancel() // stop git producing more
	}
	waitErr := cmd.Wait()
	if truncated {
		return out, true, nil
	}
	if readErr != nil {
		if ent.wasKilled() {
			return nil, false, ErrCancelled
		}
		return nil, false, readErr
	}
	if waitErr != nil {
		if ent.wasKilled() {
			return nil, false, ErrCancelled
		}
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			if ok1 && ee.ExitCode() == 1 && len(out) == 0 {
				return nil, false, nil
			}
			ent.setOutput(RedactURL(stderr.String()))
			return out, false, &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return nil, false, waitErr
	}
	return out, false, nil
}

// ErrStopStream, returned by StreamLines' onLine, stops the process early.
var ErrStopStream = errors.New("stop stream")

// maxStdoutLine bounds the StreamLines stdout scanner buffer; longer lines
// arrive in pieces.
const maxStdoutLine = 1 << 20

// StreamLines runs git; onLine gets every stdout line ('\n'-split, '\r'
// trimmed); stderr lines (split on '\r' and '\n', redacted) go to onProgress
// when non-nil (from another goroutine than onLine) and its last 16 KiB are
// kept for the *Error. onLine returning ErrStopStream kills the process and
// returns nil; any other error kills it and is returned as-is. When the
// caller's ctx is done, or KillProcesses killed the process, the result is
// ErrCancelled even if git exited 0.
func (r *Runner) StreamLines(ctx context.Context, stdin io.Reader, onLine func(line string) error, onProgress func(line string), args ...string) error {
	cmd, ent, err := r.command(ctx, args)
	if err != nil {
		return err
	}
	defer ent.release()
	if err := feedStdin(cmd, stdin); err != nil {
		return err
	}
	stderr := &tailWriter{max: maxStderrTail}
	// Non-file writers make exec run its own copy goroutines, which Wait bounds
	// with WaitDelay even when a grandchild keeps the pipes open.
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	cmd.Stdout = outW
	cmd.Stderr = errW
	if err := startCmd(cmd, ent); err != nil {
		return cancelled(ctx, err)
	}
	errDone := make(chan struct{})
	var progErr error // a panic in onProgress, read after errDone
	go func() {
		defer close(errDone)
		sc := bufio.NewScanner(errR)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		sc.Split(ScanLinesCR)
		for sc.Scan() {
			line := RedactURL(sc.Text())
			_, _ = stderr.Write([]byte(line + "\n"))
			if t := strings.TrimSpace(line); t != "" && onProgress != nil && progErr == nil {
				if e := safeCall(func() error { onProgress(t); return nil }); e != nil {
					progErr = e
					ent.cancel() // per-command context only
				}
			}
		}
		_, _ = io.Copy(io.Discard, errR)
	}()

	var cbErr error // set when onLine asked to stop or failed
	outDone := make(chan struct{})
	go func() {
		defer close(outDone)
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 0, 64<<10), maxStdoutLine)
		sc.Split(scanLinesLF)
		for sc.Scan() {
			if cbErr != nil {
				continue // drain
			}
			line := strings.TrimSuffix(sc.Text(), "\r")
			if e := safeCall(func() error { return onLine(line) }); e != nil {
				cbErr = e
				ent.cancel() // per-command context only
			}
		}
		_, _ = io.Copy(io.Discard, outR)
	}()
	waitErr := cmd.Wait()
	_ = outW.Close()
	_ = errW.Close()
	<-outDone
	<-errDone
	if cbErr == ErrStopStream && progErr == nil {
		ent.stopped.Store(true)
	} else if ee, ok := waitErr.(*exec.ExitError); ok && ee != nil && !ent.wasKilled() {
		ent.setOutput(stderr.String()) // already redacted line by line
	}

	if cbErr != nil && cbErr != ErrStopStream {
		return cbErr
	}
	if progErr != nil {
		return progErr // our own cancel above must not read as a user cancel
	}
	if ctx.Err() != nil || (ent.wasKilled() && cbErr == nil) {
		return ErrCancelled
	}
	if cbErr == ErrStopStream {
		return nil
	}
	if waitErr != nil {
		if ent.wasKilled() {
			return ErrCancelled
		}
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			return &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return waitErr
	}
	return nil
}

// safeCall runs f and turns a panic into an error: a callback bug must not take
// the whole app down from a background goroutine.
func safeCall(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error: %v", p)
		}
	}()
	return f()
}

// scanLinesLF splits on '\n' only. A line longer than the scanner buffer is
// returned in pieces.
func scanLinesLF(data []byte, atEOF bool) (int, []byte, error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	if len(data) >= maxStdoutLine/2 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// feedStdin connects stdin to cmd. A reader that is not a file is copied by our
// own goroutine, so a killed process is not held in Wait by a Read that is
// blocked on the reader (exec would wait for its own copy goroutine).
func feedStdin(cmd *exec.Cmd, stdin io.Reader) error {
	if stdin == nil {
		return nil
	}
	if f, ok := stdin.(*os.File); ok {
		cmd.Stdin = f
		return nil
	}
	w, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(w, stdin)
		_ = w.Close()
	}()
	return nil
}
