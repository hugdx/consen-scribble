package main

import (
	"context"
	"log"
	"time"

	"consen-scribble/internal/cli"
	"consen-scribble/internal/clireq"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// CLIRequest is a command line the window should act on (the "cli:request"
// event announces it, TakeCLIRequests delivers it).
type CLIRequest = clireq.Request

// cliTakeWait bounds how long TakeCLIRequests waits for startup to finish.
const cliTakeWait = 5 * time.Second

// requestContext is the context for resolving a request. A second launch can
// arrive before startup stored the window context.
func (a *App) requestContext() context.Context {
	if c := a.loadCtx(); c != nil {
		return c
	}
	return context.Background()
}

// resolveCLI finds the repository for inv. It never opens it: the frontend
// does that through its own tab queue, so Go's root changes only with the UI.
func (a *App) resolveCLI(inv cli.Invocation) CLIRequest {
	return clireq.Resolve(a.requestContext(), inv)
}

// TakeCLIRequests returns the pending command-line requests, oldest first,
// and clears them. It waits (at most 5 s) for startup to finish, so the
// startup command is not missed; the result is never nil.
func (a *App) TakeCLIRequests() []CLIRequest {
	return a.cliQueue.Take(a.started, cliTakeWait)
}

// onSecondInstance runs in the first instance when another process was
// launched. It always raises the window; a command is queued and announced.
func (a *App) onSecondInstance(d application.SecondInstanceData) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("cli: second instance: %v", r)
		}
	}()
	if a.askpassDown.Load() {
		return
	}
	a.raiseWindow()
	req, ok := clireq.FromSecondInstance(a.requestContext(), d.Args, d.WorkingDir, clireq.IsDir)
	if !ok {
		return
	}
	a.cliQueue.Push(req)
	a.emit("cli:request")
}

// loadCtx returns the application context once start-up is done, else nil.
// It is safe to call from the single-instance goroutine: started closes after
// ServiceStartup stored a.ctx.
func (a *App) loadCtx() context.Context {
	select {
	case <-a.started:
		return a.ctx
	default:
		return nil
	}
}
