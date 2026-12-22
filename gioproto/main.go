// Command gioproto is the Gio user interface of Consen - Scribble: pure Go, no
// webview. It uses the git and friends packages of backend/internal.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"runtime/debug"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"consen-scribble/internal/askpass"
	"consen-scribble/internal/bgfetch"
	"consen-scribble/internal/editor"
	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"
)

// Build info (injected via ldflags at build time).
var (
	buildVersion = "dev"
	buildTime    = "unknown"
	gitCommit    = ""
)

func main() {
	// git and ssh start this program again to ask for a password.
	if askpass.HelperRequested() {
		os.Exit(askpass.RunHelper(os.Args[1:], os.Stdout))
	}
	if editor.IsHelperInvocation(os.Args[1:]) {
		os.Exit(editor.RunHelper(os.Args[2:]))
	}
	bench := flag.Bool("bench", false, "run the measurement scenario, print results and exit")
	tour := flag.Bool("tour", false, "show one screen after the other, for screenshots, and exit")
	sysFonts := flag.Bool("sysfonts", false, "also use every installed font (colour emoji, CJK); costs memory")
	flag.Parse()
	// Most allocations are short-lived git output: collect sooner, hold less.
	debug.SetGCPercent(20)
	loadPrefs()

	go func() {
		if err := run(flag.Arg(0), *bench, *tour, *sysFonts); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(dir string, bench, tour, sysFonts bool) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := new(app.Window)
	w.Option(app.Title("Consen - Scribble (Gio)"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(800), unit.Dp(500)))

	var lock uiLock
	lock.mainWin = w
	u := newUI(ctx, func() { w.Invalidate(); lock.invalidate() }, func(s string) { w.Option(app.Title(s)) }, sysFonts)
	// Results that do not belong to one repository.
	posted := make(chan func(), 16)
	post := func(f func()) { posted <- f; u.invalidate() }
	u.post = post
	u.quit = func() { w.Perform(system.ActionClose) }
	defer startAskpass(u, post)()
	defer startEditor(u, post)()

	var shown atomic.Pointer[model]
	u.fetcher = bgfetch.New(bgfetch.Config{
		Busy: func() bool { m := shown.Load(); return m == nil || m.busy.Load() || !git.QuietAskpassAvailable() },
		Fetch: func(ctx context.Context) {
			m := shown.Load()
			if changed, err := m.git.BackgroundFetch(ctx, u.fetchPrune.Load()); err == nil && changed {
				post(func() { m.refresh() })
			}
		}})
	defer u.fetcher.Stop()
	defer u.shutdown()
	u.applyFetch()

	if list := recent.Load(); dir == "" && prefs.OpenLast && len(list) > 0 {
		dir = list[0]
	}
	if dir != "" {
		if err := u.open(dir); err != nil {
			u.startErr = err.Error()
		} else if !bench && !tour {
			u.remember()
		}
	}
	var b *benchmark
	if bench && u.m != nil {
		b = newBenchmark(u)
	} else if tour && u.m != nil {
		b = newTour(u)
	}
	lock.drain = func() {
		for more := true; more; {
			select {
			case f := <-posted:
				f()
			default:
				more = false
			}
		}
		if u.m != nil {
			u.m.apply()
		}
	}
	if b == nil {
		u.spawn = lock.openWindow
	}
	defer lock.closeAllWindows()
	focused := true
	var ops op.Ops
	var decor winDecor
	for {
		ev := w.Event()
		decor.event(w, ev)
		switch e := ev.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ConfigEvent:
			// Files may have changed while another program had the focus.
			lock.mu.Lock()
			if e.Config.Focused && !focused && u.m != nil && u.m.op == nil {
				u.m.reloadStatus()
			}
			lock.mu.Unlock()
			focused = e.Config.Focused
		case app.FrameEvent:
			start := time.Now()
			lock.mu.Lock()
			lock.drain()
			shown.Store(u.m)
			gtx := app.NewContext(&ops, e)
			if b != nil && b.step(gtx) {
				lock.mu.Unlock()
				return nil
			}
			decor.layout(gtx, u.th, w, func(gtx layout.Context) { u.layout(gtx) })
			lock.mu.Unlock()
			e.Frame(gtx.Ops)
			if b != nil {
				b.frame(time.Since(start))
			}
		default:
			if h := windowHandle(e); h != 0 {
				lock.main.Store(h)
			}
			acceptEmoji(w, e)
			if b != nil {
				b.view(e)
			}
		}
	}
}

func shortDate(unix int64) string { return time.Unix(unix, 0).Format("2006-01-02 15:04") }

func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}
