package main

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
)

// uiLock is held while a window is laid out. The windows have an event loop
// each, but share the repositories, the fonts and the settings.
type uiLock struct {
	mu        sync.Mutex
	drain     func()         // takes over the results of background work
	main      atomic.Uintptr // handle of the main window, for the system calls
	mainWin   *app.Window    // the main Gio window, to keep visible when popups close
	windowsMu sync.Mutex
	windows   []*app.Window
}

// invalidate redraws all open popup windows (not the main window,
// which is invalidated separately by the main event loop).
func (l *uiLock) invalidate() {
	l.windowsMu.Lock()
	for _, w := range l.windows {
		w.Invalidate()
	}
	l.windowsMu.Unlock()
}

// addWindow registers a system window with the lock.
func (l *uiLock) addWindow(w *app.Window) {
	l.windowsMu.Lock()
	l.windows = append(l.windows, w)
	l.windowsMu.Unlock()
}

// removeWindow removes a system window from the lock.
func (l *uiLock) removeWindow(w *app.Window) {
	l.windowsMu.Lock()
	for i, x := range l.windows {
		if x == w {
			l.windows = append(l.windows[:i:i], l.windows[i+1:]...)
			break
		}
	}
	l.windowsMu.Unlock()
}

// closeAllWindows closes all system windows when the program ends.
func (l *uiLock) closeAllWindows() {
	l.windowsMu.Lock()
	windows := slices.Clone(l.windows)
	l.windows = nil
	l.windowsMu.Unlock()
	for _, w := range windows {
		w.Perform(system.ActionClose)
	}
	if l.mainWin != nil {
		l.mainWin.Perform(system.ActionClose)
	}
	for end := time.Now().Add(time.Second); l.windows != nil && time.Now().Before(end); {
		l.windowsMu.Lock()
		windows := l.windows
		l.windowsMu.Unlock()
		if windows == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// openWindow shows w in a system window. Generalizes openSettingsWindow.
func (l *uiLock) openWindow(w *win) {
	aw := new(app.Window)
	title := w.title()
	opts := []app.Option{app.Title(title)}
	if w.w > 0 {
		opts = append(opts, app.Size(w.w, w.h))
	}
	if w.minW > 0 || w.minH > 0 {
		opts = append(opts, app.MinSize(w.minW, w.minH))
	}
	aw.Option(opts...)
	l.addWindow(aw)

	w.quit = func() { go aw.Perform(system.ActionClose) }
	w.raise = func() { go aw.Perform(system.ActionRaise) }

	go func() {
		var ops op.Ops
		var owner uintptr // the window that w blocks, 0 = none
		release := func(gone bool) {
			l.mu.Lock()
			free := !w.ownerBlockedByOther()
			l.mu.Unlock()
			if free {
				enableWindow(owner, true)
			}
			if free && !gone {
				// On the thread of w: from another one Windows returns before
				// the owner is active, and w is gone too early.
				h, o := w.handle.Load(), owner
				aw.Run(func() { passFocus(h, o) })
			}
			owner = 0
		}
		var decor winDecor
		for {
			ev := aw.Event()
			decor.event(aw, ev)
			switch e := ev.(type) {
			case app.DestroyEvent:
				if owner != 0 { // destroyed without a ClosingEvent
					release(true)
				}
				l.removeWindow(aw)
				l.mu.Lock()
				w.quit = func() {}
				w.close()
				l.mu.Unlock()
				return
			case *app.ClosingEvent:
				l.mu.Lock()
				stay := !w.closing && w.mayClose != nil && !w.mayClose()
				l.mu.Unlock()
				if stay {
					e.Abort()
					aw.Invalidate()
				} else if owner != 0 {
					// Before the window is gone: otherwise Windows activates
					// another program.
					release(false)
				}
			case app.FrameEvent:
				l.mu.Lock()
				l.drain()
				gtx := app.NewContext(&ops, e)
				decor.layout(gtx, w.u.th, aw, func(gtx layout.Context) {
					w.u.screen(gtx, func(gtx layout.Context) { w.body(gtx) })
				})
				now := w.title()
				l.mu.Unlock()
				if now != title {
					title = now
					aw.Option(app.Title(now))
				}
				e.Frame(gtx.Ops)
			default:
				if h := windowHandle(e); h != 0 && w.handle.Swap(h) != h {
					l.mu.Lock()
					o := l.handleOf(w.owner)
					l.mu.Unlock()
					// Run uses the thread of the window, before its first frame.
					aw.Run(func() { placeWindow(h, o) })
					if w.modal {
						owner = o
						enableWindow(o, false)
					}
				}
				acceptEmoji(aw, e)
			}
		}
	}()
}

// handleOf is the handle of the system window that shows u.
func (l *uiLock) handleOf(u *ui) uintptr {
	for _, w := range u.main().wins {
		if w.u == u {
			return w.handle.Load()
		}
	}
	return l.main.Load()
}

// layout is referenced but not used here — just to satisfy the import.
var _ layout.Context
