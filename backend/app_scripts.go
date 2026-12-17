package main

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"
	"unicode/utf8"

	"consen-scribble/internal/git"
	"consen-scribble/internal/scripts"
	"consen-scribble/internal/settings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// beforeTimeout bounds a before-event script of an operation that has no
// cancel button (commit, checkout). Fetch, pull and push use their op context.
const beforeTimeout = 2 * time.Minute

// finishedOutput is how much script output script:finished carries.
const finishedOutput = 2 << 10

// ScriptRun is the result of a manual script run in progress mode.
type ScriptRun struct {
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

// ScriptFinished is the payload of the "script:finished" event. Event is ""
// for a manual run.
type ScriptFinished struct {
	Name     string `json:"name"`
	Event    string `json:"event"`
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
	Error    string `json:"error"`
}

// Scripts are read with Store.Peek on every call: a damaged settings file is
// never moved aside from here (only LoadSettings does that), so the warning
// reaches the user. A file written by a newer version is read as it is and its
// scripts run, because the user wrote them; fields this version does not know
// are dropped by the parse and cannot be detected cheaply. Saving is refused.
// A damaged file has no readable scripts: events then run nothing (the
// operation itself must not depend on a file it cannot read), while GetScripts,
// RunScript and StartScript report the damage.

// GetScripts returns the saved scripts; never nil.
func (a *App) GetScripts() ([]settings.Script, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return []settings.Script{}, err
	}
	if f.Scripts == nil {
		return []settings.Script{}, nil
	}
	return f.Scripts, nil
}

// SaveScripts validates the list and stores it.
func (a *App) SaveScripts(list []settings.Script) error {
	if list == nil {
		list = []settings.Script{}
	}
	if err := scripts.Validate(list); err != nil {
		return err
	}
	return a.settings.SaveScripts(list)
}

func (a *App) findScript(id string) (settings.Script, error) {
	list, err := a.GetScripts()
	if err != nil {
		return settings.Script{}, err
	}
	for _, s := range list {
		if s.ID == id {
			return s, nil
		}
	}
	return settings.Script{}, errors.New("script not found")
}

// manualCommand builds the process of a manual run. hashes are the selected
// commits; userInput feeds {UserInput} / CONSEN_USERINPUT.
func (a *App) manualCommand(ctx context.Context, r *git.Runner, s settings.Script, hashes []string, userInput string) (scripts.Command, error) {
	vars, err := r.ScriptVars(ctx, hashes)
	if err != nil {
		return scripts.Command{}, err
	}
	vars["UserInput"] = []string{userInput}
	return scripts.BuildCommandWith(runtime.GOOS, s, vars, r.Dir, scripts.HostFor(runtime.GOOS))
}

// RunScript runs a script and waits for it (progress mode): output goes to
// git:progress under opID, and the op can be cancelled. A non-zero exit is an
// error whose text names the script and the exit code.
func (a *App) RunScript(opID, id string, hashes []string, userInput string) (ScriptRun, error) {
	s, err := a.findScript(id)
	if err != nil {
		return ScriptRun{}, err
	}
	r, err := a.repo()
	if err != nil {
		return ScriptRun{}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	c, err := a.manualCommand(ctx, r, s, hashes, userInput)
	if err != nil {
		return ScriptRun{}, finish(redacted(err))
	}
	res, err := scripts.Run(ctx, c, r.Dir, onLine)
	out := ScriptRun{ExitCode: res.ExitCode, Output: git.RedactURL(res.Output)}
	if err == nil && res.ExitCode != 0 {
		err = fmt.Errorf("script \"%s\" failed with exit code %d", s.Name, res.ExitCode)
	}
	return out, finish(redacted(err))
}

// StartScript starts a script in the background and returns at once. The result
// arrives as a "script:finished" event. It ends with the app.
func (a *App) StartScript(id string, hashes []string, userInput string) error {
	s, err := a.findScript(id)
	if err != nil {
		return err
	}
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx := a.scriptsCtx
	c, err := a.manualCommand(ctx, r, s, hashes, userInput)
	if err != nil {
		return redacted(err)
	}
	go func() {
		res, err := scripts.Run(ctx, c, r.Dir, nil)
		a.emitFinished(ctx, scripts.Done{Name: s.Name, ExitCode: res.ExitCode, Output: res.Output, Err: err}, true)
	}()
	return nil
}

// redacted hides credentials in an error that goes to the user; ErrCancelled
// stays itself.
func redacted(err error) error {
	if err == nil || errors.Is(err, git.ErrCancelled) {
		return err
	}
	return errors.New(git.RedactURL(err.Error()))
}

// tailString returns the last n bytes of s, starting at a UTF-8 boundary.
func tailString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return s
}

// emitFinished sends script:finished for d. It does nothing once the app is
// shutting down (ctx is the scripts context, cancelled first), because the
// Wails runtime must not be called then; onDone can still fire up to WaitDelay
// after the cancel. A finished after-event script that succeeded is not
// reported (always: a manual run reports its success).
func (a *App) emitFinished(ctx context.Context, d scripts.Done, always bool) {
	if ctx.Err() != nil || a.askpassDown.Load() {
		return
	}
	if !always && d.Err == nil && d.ExitCode == 0 {
		return
	}
	ev := ScriptFinished{Name: d.Name, Event: d.Event, ExitCode: d.ExitCode, Output: tailString(git.RedactURL(d.Output), finishedOutput)}
	if d.Err != nil {
		ev.Error = git.RedactURL(d.Err.Error())
	}
	wruntime.EventsEmit(a.ctx, "script:finished", ev)
}

// beforeEvent runs the enabled before-scripts of event and returns the first
// failure; the operation must not run then. It returns at once, with no git
// call, when no script is enabled for event. ctx is the op's context (cancel
// stops the script) or a timeout context (see beforeEventTimed).
func (a *App) beforeEvent(ctx context.Context, r *git.Runner, event string, onLine func(string)) error {
	f, _ := a.settings.Peek()
	list := f.Scripts
	if len(scripts.ForEvent(list, event)) == 0 {
		return nil
	}
	vars, err := r.ScriptVars(ctx, nil)
	if err != nil {
		if errors.Is(err, git.ErrCancelled) {
			return err
		}
		return fmt.Errorf("script variables (%s): %s", event, git.RedactURL(err.Error()))
	}
	return scripts.RunBefore(ctx, list, event, r.Dir, vars, onLine)
}

// beforeEventTimed is beforeEvent for an operation without an op context: the
// scripts get beforeTimeout and the app context.
func (a *App) beforeEventTimed(r *git.Runner, event string) error {
	ctx, cancel := context.WithTimeout(a.ctx, beforeTimeout)
	defer cancel()
	err := a.beforeEvent(ctx, r, event, nil)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) && errors.Is(err, git.ErrCancelled) {
		return fmt.Errorf("a script (%s) timed out after 2 minutes", event)
	}
	return err
}

// afterEvent starts the enabled after-scripts of event in the background, one
// at a time in list order, after the operation succeeded. The variables are
// read now (after the operation); failures go to script:finished, every result
// to the command log. It never blocks on the scripts.
func (a *App) afterEvent(r *git.Runner, event string) {
	f, _ := a.settings.Peek()
	list := f.Scripts
	if len(scripts.ForEvent(list, event)) == 0 {
		return
	}
	ctx := a.scriptsCtx
	vars, err := r.ScriptVars(ctx, nil)
	if err != nil {
		for _, s := range scripts.ForEvent(list, event) {
			a.emitFinished(ctx, scripts.Done{Name: s.Name, Event: event, Err: fmt.Errorf("script variables: %w", err)}, false)
		}
		return
	}
	scripts.StartAfter(ctx, list, event, r.Dir, vars, func(d scripts.Done) { a.emitFinished(ctx, d, false) })
}
