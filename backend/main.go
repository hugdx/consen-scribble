package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/avatar"
	"consen-scribble/internal/clireq"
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

	// Command line. Help, version and usage errors never start Wails; relative
	// paths resolve against the working directory, which a forward to a running
	// instance must carry (macOS would report the executable's folder).
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "" // ForwardOSArgs then keeps os.Args as it is
	}
	out := clireq.Start(os.Args[1:], cwd, clireq.IsDir, version, appInfo().Commit)
	if !out.Run {
		attachParentConsole()
		fmt.Fprint(os.Stdout, out.Stdout)
		fmt.Fprint(os.Stderr, out.Stderr)
		os.Exit(out.Exit)
	}
	os.Args = clireq.ForwardOSArgs(os.Args, cwd)

	// Create an instance of the app structure
	app := NewApp()
	app.startInv = out.Inv
	uniqueID := clireq.UniqueID(version)
	app.deferStart = singleInstanceOwned(uniqueID)

	// The window colour must match the theme before the first paint. Peek
	// never renames a damaged file, so the frontend's LoadSettings still sees it.
	bg := &options.RGBA{R: 30, G: 31, B: 34, A: 255}
	if f, err := app.settings.Peek(); err == nil {
		var theme string
		if json.Unmarshal(f.Values["theme"], &theme) == nil && theme == "light" {
			bg = &options.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
	}

	// Create application with options
	err = wails.Run(&options.App{
		Title:  appName,
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: avatar.Middleware(app.avatarHandler()),
		},
		BackgroundColour: bg,
		// No system title bar: the app's toolbar is the title bar (drag area,
		// minimise / maximise / close buttons; frameless windows stay
		// resizable from their edges). macOS keeps its traffic lights over
		// a hidden, inset title bar instead.
		Frameless: runtime.GOOS != "darwin",
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
		},
		OnStartup:  app.startup,
		OnDomReady: app.domReady,
		OnShutdown: app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               uniqueID,
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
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
