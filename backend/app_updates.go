package main

import (
	"time"

	"consen-scribble/internal/settings"
	"consen-scribble/internal/updates"
)

// CheckForUpdates asks GitHub for the latest release. An automatic check
// (manual false) sends nothing unless the mode is "on" and the last check is
// older than 24 h; it then returns NotChecked. A manual check always asks.
// A successful check stores the time.
func (a *App) CheckForUpdates(opID string, manual bool) (updates.Result, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return updates.Result{}, err
	}
	if !manual && !updates.ShouldAutoCheck(f.Updates, time.Now(), version) {
		return updates.Result{Current: version, NotChecked: true}, nil
	}
	c, err := a.netClient()
	if err != nil {
		return updates.Result{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	rel, found, err := updates.Latest(ctx, c, updates.LatestURL)
	if err = finish(err); err != nil {
		return updates.Result{}, err
	}
	res, err := updates.Evaluate(version, rel, found, f.Updates.Skipped, manual)
	if err != nil {
		return updates.Result{}, err
	}
	if err := a.settings.SaveUpdates(func(u *settings.UpdatePrefs) error {
		u.LastCheck = time.Now().Unix()
		return nil
	}); err != nil {
		return updates.Result{}, err
	}
	return res, nil
}
