package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"runtime"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/avatar"
	"consen-scribble/internal/clireq"
	"consen-scribble/internal/editor"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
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

	// The window colour must match the theme before the first paint. Peek
	// never renames a damaged file, so the frontend's LoadSettings still sees it.
	bg := application.NewRGB(30, 31, 34)
	if f, err := app.settings.Peek(); err == nil {
		var theme string
		if json.Unmarshal(f.Values["theme"], &theme) == nil && theme == "light" {
			bg = application.NewRGB(255, 255, 255)
		}
	}

	// v2 set the icon only through Linux options; on macOS v3 would replace
	// the .icns dock icon.
	var icon []byte
	if runtime.GOOS == "linux" {
		icon = appIcon
	}
	// v3 exits the second process inside application.New, before any service
	// starts. Without a session bus (Linux) the app runs without it.
	var single *application.SingleInstanceOptions
	if singleInstanceSupported() {
		single = &application.SingleInstanceOptions{
			UniqueID:               clireq.UniqueID(version),
			OnSecondInstanceLaunch: app.onSecondInstance,
			ExitCode:               forwardExitCode,
		}
	}
	wapp := application.New(application.Options{
		SingleInstance: single,
		Name:           appName,
		Description:    appDescription,
		Icon:           icon,
		Services:       []application.Service{application.NewService(app)},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: avatar.Middleware(app.avatarHandler()),
		},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Linux:      application.LinuxOptions{ProgramName: "consen-scribble"}, // WM_CLASS, matches the .desktop StartupWMClass
		OnShutdown: app.shutdown,
	})
	app.wails.app.Store(wapp)
	if runtime.GOOS == "darwin" {
		// v3's default macOS menu adds File > Close Window (Cmd+W) and View
		// (Cmd+R reload, Cmd+0 reset zoom), which clash with the app's own
		// shortcuts. Keep v2's set: app, edit and window menus only.
		m := application.NewMenu()
		m.AddRole(application.AppMenu)
		m.AddRole(application.EditMenu)
		m.AddRole(application.WindowMenu)
		wapp.Menu.SetApplicationMenu(m)
	}

	win := wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appName,
		Width:            1280,
		Height:           800,
		URL:              "/",
		BackgroundColour: bg,
		// No system title bar: the app's toolbar is the title bar (drag area,
		// minimise / maximise / close buttons; frameless windows stay
		// resizable from their edges). macOS keeps its traffic lights over
		// a hidden, inset title bar instead.
		Frameless: runtime.GOOS != "darwin",
		Mac:       application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
	})
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { app.markWindowReady() })
	app.wails.win.Store(win)

	if err := wapp.Run(); err != nil {
		log.Printf("Error: %v", err)
		os.Exit(1)
	}
}
