package main

import (
	"context"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// This file is the only place (besides main.go and app_cli.go) that talks to
// the Wails runtime. Every helper does nothing while the window or the
// application does not exist yet (a second launch can arrive early).

// wailsHost holds the Wails application and its main window. main stores both
// before Run; the window is nil until then.
type wailsHost struct {
	app   atomic.Pointer[application.App]
	win   atomic.Pointer[application.WebviewWindow]
	ready atomic.Bool // set once the window's runtime is loaded (native handle exists)
}

// wapp returns the Wails application, nil until main stored it. The
// single-instance listener starts inside application.New, before that.
func (a *App) wapp() *application.App { return a.wails.app.Load() }

// mainWindow returns the main window, nil until main created it.
func (a *App) mainWindow() *application.WebviewWindow {
	return a.wails.win.Load()
}

// ServiceStartup is called by Wails when the application starts; App is the
// one bound service. ctx is cancelled when the application shuts down.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx
	a.begin()
	return nil
}

// fileFilter is one entry of a file dialog's type list.
type fileFilter struct{ Name, Pattern string }

// dialogOpts describes a native file dialog.
type dialogOpts struct {
	Title, Dir, Filename string
	ShowHidden           bool
	Filters              []fileFilter
}

func toV3Filters(fs []fileFilter) []application.FileFilter {
	if len(fs) == 0 {
		return nil
	}
	out := make([]application.FileFilter, len(fs))
	for i, f := range fs {
		out[i] = application.FileFilter{DisplayName: f.Name, Pattern: f.Pattern}
	}
	return out
}

// isDialogCancel reports Windows' cancel error: v3 returns it instead of an
// empty result (wails/v3/internal/go-common-file-dialog/cfd/errors.go, which
// is internal and cannot be imported).
func isDialogCancel(err error) bool { return err != nil && err.Error() == "cancelled by user" }

// emit sends a Go to JS event.
func (a *App) emit(name string, data ...any) {
	if a.askpassDown.Load() {
		return // shutting down: nothing more reaches the closing window
	}
	if wa := a.wapp(); wa != nil {
		wa.Event.Emit(name, data...)
	}
}

func (a *App) setWindowTitle(title string) {
	if w := a.mainWindow(); w != nil {
		w.SetTitle(title)
	}
}

// setWindowBackground sets the native window colour (opaque).
func (a *App) setWindowBackground(r, g, b uint8) {
	if w := a.mainWindow(); w != nil {
		w.SetBackgroundColour(application.NewRGB(r, g, b))
	}
}

// raiseWindow unminimises and focuses the window. It does nothing until the
// window's runtime is ready (the native handle then exists; before that
// w.impl is assigned by the pending w.Run() without synchronisation); the
// request stays queued and TakeCLIRequests delivers it. The window is never
// hidden, so there is no Show(). It waits on the UI thread (InvokeSync), so
// the single-instance listener must call it from its own goroutine.
func (a *App) raiseWindow() {
	if !a.wails.ready.Load() {
		return
	}
	if w := a.mainWindow(); w != nil {
		w.UnMinimise()
		w.Focus()
	}
}

// markWindowReady is the WindowRuntimeReady handler.
func (a *App) markWindowReady() { a.wails.ready.Store(true) }

func (a *App) openDialog(o dialogOpts, dirs bool) *application.OpenFileDialogStruct {
	return a.wapp().Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		CanChooseDirectories: dirs,
		CanChooseFiles:       !dirs,
		CanCreateDirectories: dirs,
		ShowHiddenFiles:      o.ShowHidden,
		Title:                o.Title,
		Directory:            o.Dir,
		Filters:              toV3Filters(o.Filters),
		Window:               a.mainWindow(),
	})
}

// dialogReady reports whether a dialog can be shown.
func (a *App) dialogReady() bool { return a.wapp() != nil && a.mainWindow() != nil }

// dialogPickDir shows the folder chooser; "" when cancelled.
func (a *App) dialogPickDir(o dialogOpts) (string, error) {
	if !a.dialogReady() {
		return "", nil
	}
	p, err := a.openDialog(o, true).PromptForSingleSelection()
	if isDialogCancel(err) {
		return "", nil
	}
	return p, err
}

// dialogOpenFile shows the file chooser; "" when cancelled.
func (a *App) dialogOpenFile(o dialogOpts) (string, error) {
	if !a.dialogReady() {
		return "", nil
	}
	p, err := a.openDialog(o, false).PromptForSingleSelection()
	if isDialogCancel(err) {
		return "", nil
	}
	return p, err
}

// dialogOpenFiles shows the multi-file chooser; empty (never nil) when cancelled.
func (a *App) dialogOpenFiles(o dialogOpts) ([]string, error) {
	if !a.dialogReady() {
		return []string{}, nil
	}
	files, err := a.openDialog(o, false).PromptForMultipleSelection()
	if isDialogCancel(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []string{}
	}
	return files, nil
}

// dialogSaveFile shows the save dialog; "" when cancelled.
func (a *App) dialogSaveFile(o dialogOpts) (string, error) {
	if !a.dialogReady() {
		return "", nil
	}
	p, err := a.wapp().Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:                o.Title,
		Directory:            o.Dir,
		Filename:             o.Filename,
		ShowHiddenFiles:      o.ShowHidden,
		Filters:              toV3Filters(o.Filters),
		CanCreateDirectories: true,
		Window:               a.mainWindow(),
	}).PromptForSingleSelection()
	if isDialogCancel(err) {
		return "", nil
	}
	return p, err
}

// openBrowser opens url in the system browser.
func (a *App) openBrowser(url string) error {
	if a.wapp() == nil {
		return nil
	}
	return a.wapp().Browser.OpenURL(url)
}
