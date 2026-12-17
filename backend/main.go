package main

import (
	"embed"
	"os"
	"runtime"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/editor"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

// appicon.png is a copy of ../build/appicon.png (go:embed cannot read outside the module);
// TestAppIconCopyMatchesBuildIcon keeps the two in sync.
//
//go:embed appicon.png
var appIcon []byte

func main() {
	// Helper mode must run before anything else so Wails/GTK never initialise.
	// Before askpass: git children inherit the askpass environment.
	if editor.IsHelperInvocation(os.Args[1:]) {
		os.Exit(editor.RunHelper(os.Args[2:]))
	}
	if askpass.HelperRequested() {
		os.Exit(askpass.RunHelper(os.Args[1:], os.Stdout))
	}

	// Create an instance of the app structure
	app := NewApp()

	// Create application with options
	err := wails.Run(&options.App{
		Title:  appName,
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 30, G: 31, B: 34, A: 1},
		// No system title bar: the app's toolbar is the title bar (drag area,
		// minimise / maximise / close buttons; frameless windows stay
		// resizable from their edges). macOS keeps its traffic lights over
		// a hidden, inset title bar instead.
		Frameless: runtime.GOOS != "darwin",
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Linux: &linux.Options{
			Icon:        appIcon,
			ProgramName: "consen-scribble", // WM_CLASS, matches the .desktop StartupWMClass
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
