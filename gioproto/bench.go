package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
)

// benchmark drives the UI through the scenario used to measure the WebView2
// app. After each stage it prints "STAGE <name>" and waits, so that the
// caller can read the memory of the process.
type benchmark struct {
	u      *ui
	hwnd   uintptr
	stages []stage
	cur    int
	n      int
	next   time.Time
	hold   bool
	pause  time.Duration // after each stage
	times  []time.Duration
}

type stage struct {
	name  string
	every time.Duration
	// do runs one step and reports whether the stage is complete.
	do func(gtx layout.Context, n int) bool
}

const benchHold = 4 * time.Second

// commitHwnd is the handle of the system window that shows the commit view, or
// the handle of the main window when it is not open.
func (b *benchmark) commitHwnd() uintptr {
	for _, w := range b.u.main().wins {
		if len(w.u.pages) > 0 {
			if _, ok := w.u.pages[0].(*commitPage); !ok {
				continue
			}
			if h := w.handle.Load(); h != 0 {
				return h
			}
		}
	}
	return b.hwnd
}

func newBenchmark(u *ui) *benchmark {
	b := &benchmark{u: u, pause: benchHold}
	m := u.m
	end := func(l *layout.Position, count int) {
		l.First, l.Offset, l.BeforeEnd = count, 0, true
	}
	b.stages = []stage{
		{"open", 100 * time.Millisecond, func(_ layout.Context, n int) bool { return n > 20 && m.diff != nil }},
		{"scroll history 40 pages", 150 * time.Millisecond, func(_ layout.Context, n int) bool {
			end(&u.history.list.Position, len(m.rows)-u.history.list.Position.Count)
			return n >= 40
		}},
		{"smooth scroll history", 0, func(_ layout.Context, n int) bool {
			if n == 0 {
				u.history.list.Position.First = 0
			}
			u.history.list.Position.Offset += 60
			u.history.list.Position.BeforeEnd = true
			return n >= 300
		}},
		{"scroll diff to end", 50 * time.Millisecond, func(_ layout.Context, n int) bool {
			if n == 0 {
				m.selectCommit(1)
				m.selectCommit(0)
				return false
			}
			if m.diff == nil {
				b.n = 0 // still loading; the step counter restarts at 1
				return false
			}
			end(&u.diff.list.Position, max(0, len(m.diff.rows)*n/100-u.diff.list.Position.Count))
			return n >= 100
		}},
		{"smooth scroll diff", 0, func(_ layout.Context, n int) bool {
			if n == 0 {
				u.diff.list.Position.First = 0
			}
			u.diff.list.Position.Offset += 60
			u.diff.list.Position.BeforeEnd = true
			return n >= 300
		}},
		{"typing", 120 * time.Millisecond, func(gtx layout.Context, n int) bool {
			if n == 0 {
				u.showCommitTab() // the commit view is a window of its own
				return false
			}
			if n == 3 {
				postText(b.commitHwnd(), typingSample)
			}
			if n == 8 {
				got := u.message.Text()
				fmt.Printf("TYPING vietnamese ok=%v got=%q\n", got == typingWant, got)
				u.message.SetText("")
				postText(b.commitHwnd(), "👍")
			}
			if n < 14 {
				return false
			}
			fmt.Printf("TYPING emoji ok=%v\n", u.message.Text() == "👍")
			return true
		}},
	}
	return b
}

// What UniKey-like tools send for Telex "Tieengs Vieetj ddaays": the corrected
// text is retyped after backspaces (\b).
const (
	typingSample = "Tie\bêng\b\b\bếng Vie\bêt\b\bệt đa\bâ\bấy"
	typingWant   = "Tiếng Việt đấy"
)

func (b *benchmark) view(e event.Event) { b.hwnd = max(b.hwnd, viewHandle(e)) }

// step advances the scenario; true ends the program.
func (b *benchmark) step(gtx layout.Context) bool {
	defer gtx.Execute(op.InvalidateCmd{})
	if gtx.Now.Before(b.next) {
		return false
	}
	if b.hold {
		b.hold, b.n = false, 0
		b.times = b.times[:0]
		if b.cur++; b.cur == len(b.stages) {
			return true
		}
	}
	s := b.stages[b.cur]
	done := s.do(gtx, b.n)
	b.n++
	b.next = gtx.Now.Add(s.every)
	if done {
		b.report(s.name)
		b.hold, b.next = true, gtx.Now.Add(b.pause)
	}
	return false
}

func (b *benchmark) frame(d time.Duration) {
	if !b.hold {
		b.times = append(b.times, d)
	}
}

func (b *benchmark) report(name string) {
	t := slices.Clone(b.times)
	slices.Sort(t)
	if len(t) > 0 && strings.HasPrefix(name, "smooth") {
		at := func(p int) time.Duration { return t[(len(t)-1)*p/100].Round(10 * time.Microsecond) }
		fmt.Printf("FRAMES %s: n=%d p50=%v p95=%v max=%v\n", name, len(t), at(50), at(95), at(100))
	}
	if p := os.Getenv("GIO_HEAP"); p != "" {
		runtime.GC()
		if f, err := os.Create(p + strings.ReplaceAll(name, " ", "-") + ".pb.gz"); err == nil {
			_ = pprof.Lookup("heap").WriteTo(f, 0)
			f.Close()
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	mb := func(n uint64) uint64 { return n >> 20 }
	fmt.Printf("STAGE %s | commits=%d diffrow=%d goHeapLive=%dMB goHeapHeld=%dMB goTotal=%dMB\n", name, len(b.u.m.rows),
		b.u.diff.list.Position.First, mb(ms.HeapAlloc), mb(ms.HeapSys-ms.HeapReleased), mb(ms.Sys-ms.HeapReleased))
}
