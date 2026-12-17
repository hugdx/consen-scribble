package scripts

import "consen-scribble/internal/settings"

// Events lists the events a script can run on, in display order. The frontend
// keeps the same list (scriptText.ts).
var Events = []string{"beforeCommit", "afterCommit", "beforeCheckout", "afterCheckout", "beforePull", "afterPull", "beforePush", "afterPush", "beforeFetch", "afterFetch", "afterSubmoduleUpdate"}

// ForEvent returns the enabled scripts of one event, in list order. It never
// returns nil.
func ForEvent(list []settings.Script, event string) []settings.Script {
	out := []settings.Script{}
	for _, s := range list {
		if s.Enabled && s.Event == event && event != "" {
			out = append(out, s)
		}
	}
	return out
}
