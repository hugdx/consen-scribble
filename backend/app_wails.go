package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// This file is the only place (besides main.go and app_cli.go) that talks to
// the Wails runtime. Every helper takes the window context from loadCtx and
// does nothing while it is nil: v2's runtime calls log.Fatalf on a nil one,
// and a second launch can arrive before startup stored it.

// fileFilter is one entry of a file dialog's type list.
type fileFilter struct{ Name, Pattern string }

// dialogOpts describes a native file dialog.
type dialogOpts struct {
	Title, Dir, Filename string
	ShowHidden           bool
	Filters              []fileFilter
}

func (o dialogOpts) open() runtime.OpenDialogOptions {
	return runtime.OpenDialogOptions{Title: o.Title, DefaultDirectory: o.Dir, DefaultFilename: o.Filename, ShowHiddenFiles: o.ShowHidden, Filters: toRuntimeFilters(o.Filters)}
}

func (o dialogOpts) save() runtime.SaveDialogOptions {
	return runtime.SaveDialogOptions{Title: o.Title, DefaultDirectory: o.Dir, DefaultFilename: o.Filename, ShowHiddenFiles: o.ShowHidden, Filters: toRuntimeFilters(o.Filters)}
}

func toRuntimeFilters(fs []fileFilter) []runtime.FileFilter {
	if len(fs) == 0 {
		return nil
	}
	out := make([]runtime.FileFilter, len(fs))
	for i, f := range fs {
		out[i] = runtime.FileFilter{DisplayName: f.Name, Pattern: f.Pattern}
	}
	return out
}

// emit sends a Go to JS event.
func (a *App) emit(name string, data ...any) {
	if ctx := a.loadCtx(); ctx != nil {
		runtime.EventsEmit(ctx, name, data...)
	}
}

func (a *App) setWindowTitle(title string) {
	if ctx := a.loadCtx(); ctx != nil {
		runtime.WindowSetTitle(ctx, title)
	}
}

// setWindowBackground sets the native window colour (opaque).
func (a *App) setWindowBackground(r, g, b uint8) {
	if ctx := a.loadCtx(); ctx != nil {
		runtime.WindowSetBackgroundColour(ctx, r, g, b, 255)
	}
}

// raiseWindow unminimises and shows the window; nothing before startup.
func (a *App) raiseWindow() {
	if ctx := a.loadCtx(); ctx != nil {
		runtime.WindowUnminimise(ctx)
		runtime.WindowShow(ctx)
	}
}

// dialogPickDir shows the folder chooser; "" when cancelled.
func (a *App) dialogPickDir(o dialogOpts) (string, error) {
	ctx := a.loadCtx()
	if ctx == nil {
		return "", nil
	}
	return runtime.OpenDirectoryDialog(ctx, o.open())
}

// dialogOpenFile shows the file chooser; "" when cancelled.
func (a *App) dialogOpenFile(o dialogOpts) (string, error) {
	ctx := a.loadCtx()
	if ctx == nil {
		return "", nil
	}
	return runtime.OpenFileDialog(ctx, o.open())
}

// dialogOpenFiles shows the multi-file chooser; empty (never nil) when cancelled.
func (a *App) dialogOpenFiles(o dialogOpts) ([]string, error) {
	ctx := a.loadCtx()
	if ctx == nil {
		return []string{}, nil
	}
	files, err := runtime.OpenMultipleFilesDialog(ctx, o.open())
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
	ctx := a.loadCtx()
	if ctx == nil {
		return "", nil
	}
	return runtime.SaveFileDialog(ctx, o.save())
}

// openBrowser opens url in the system browser.
func (a *App) openBrowser(url string) error {
	if ctx := a.loadCtx(); ctx != nil {
		runtime.BrowserOpenURL(ctx, url)
	}
	return nil
}
