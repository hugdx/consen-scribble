package main

import "consen-scribble/internal/cmdlog"

// CommandLog returns the logged commands that changed after seq (0 = all),
// oldest first, and the current seq.
func (a *App) CommandLog(seq int64) cmdlog.Page {
	return cmdlog.Since(seq)
}

// ClearCommandLog empties the command log and returns the new seq.
func (a *App) ClearCommandLog() int64 {
	return cmdlog.Clear()
}
