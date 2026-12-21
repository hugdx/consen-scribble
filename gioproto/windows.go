package main

import (
	"sync/atomic"

	"gioui.org/layout"
	"gioui.org/unit"
)

// win is one window besides the main one.
type win struct {
	u          *ui // its own ui; u.win points back here
	owner      *ui // the window it was opened from
	key        string
	title      func() string
	w, h       unit.Dp // h 0 = as high as the content
	minW, minH unit.Dp
	modal      bool
	body       func(gtx layout.Context) layout.Dimensions
	mayClose   func() bool // false: it asks the user itself
	closed     func()      // after it is gone, once

	settings *settingsPage // non-nil for the settings window

	handle      atomic.Uintptr // of the system window
	closing     bool           // the program closes it: do not ask again
	raise, quit func()
}

// findWin returns the first win for which fn is true, or nil.
func (u *ui) findWin(fn func(*win) bool) *win {
	root := u.main()
	for _, w := range root.wins {
		if fn(w) {
			return w
		}
	}
	return nil
}

// main returns the root (main) ui.
func (u *ui) main() *ui {
	if u.root != nil {
		return u.root
	}
	return u
}

// front returns the topmost modal window, or u if there is none.
func (u *ui) front() *ui {
	wins := u.main().wins // u.wins can be behind: it is a copy made at u.child()
	for i := len(wins) - 1; i >= 0; i-- {
		if w := wins[i]; w.modal {
			return w.u
		}
	}
	return u
}

// blocked returns the modal win that blocks u, or nil.
func (u *ui) blocked() *win {
	root := u.main()
	for _, w := range root.wins {
		if w.modal && w.owner == u {
			return w
		}
	}
	return nil
}

// openWin adds w to the root window list and spawns a system window if needed.
// If w.key is already open, it raises that window instead.
func (u *ui) openWin(w *win) {
	root := u.main()
	// If a window with the same key is already open, raise it.
	if w.key != "" {
		for _, existing := range root.wins {
			if existing.key == w.key {
				if existing.raise != nil {
					existing.raise()
				}
				return
			}
		}
	}
	if w.u != nil && w.u.win == nil {
		w.u.win = w // so its buttons can close it
	}
	root.wins = append(root.wins, w)
	if root.spawn != nil {
		root.spawn(w)
	}
}

// close closes the win. Safe to call multiple times.
func (w *win) close() {
	if w.closing {
		return
	}
	w.closing = true
	root := w.u.main()
	// Remove from root.wins.
	for i, x := range root.wins {
		if x == w {
			root.wins = append(root.wins[:i:i], root.wins[i+1:]...)
			break
		}
	}
	// Close any child windows first.
	for i := len(root.wins) - 1; i >= 0; i-- {
		x := root.wins[i]
		if x.owner == w.u {
			x.close()
		}
	}
	if w.closed != nil {
		w.closed()
	}
	if w.quit != nil {
		w.quit()
	}
	root.invalidate()
}

// ownerBlockedByOther reports whether another modal window blocks the owner.
func (w *win) ownerBlockedByOther() bool {
	for _, x := range w.u.main().wins {
		if x != w && x.modal && x.owner == w.owner {
			return true
		}
	}
	return false
}
