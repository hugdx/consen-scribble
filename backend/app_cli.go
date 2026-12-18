package main

import (
	"context"
	"log"
	"time"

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

// TakeCLIRequests returns the pending command-line requests, oldest first,
// and clears them. It waits (at most 5 s) for startup to finish, so the
// startup command is not missed; the result is never nil.
func (a *App) TakeCLIRequests() []CLIRequest {
	return a.cliQueue.Take(a.started, cliTakeWait)
}

// onSecondInstance runs in the first instance when another process was
// launched. It always raises the window (asynchronously); a command is queued and announced.
func (a *App) onSecondInstance(d application.SecondInstanceData) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("cli: second instance: %v", r)
		}
	}()
	if a.askpassDown.Load() {
		return
	}
	req, ok := clireq.FromSecondInstance(a.requestContext(), clireq.SecondInstanceArgs(d.Args), d.WorkingDir, clireq.IsDir)
	if ok {
		a.cliQueue.Push(req) // synchronous: Take keeps the arrival order
	}
	// v3 calls this listener from the UI thread through a 1-slot buffer;
	// raising and emitting wait on that thread (InvokeSync), so they run in
	// their own goroutine, or a burst of launches would hang the first instance.
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("cli: second instance: %v", r)
			}
		}()
		a.raiseWindow()
		if ok {
			a.emit("cli:request")
		}
	}()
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
