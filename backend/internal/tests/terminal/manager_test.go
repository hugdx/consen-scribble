package terminaltests

import (
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	. "consen-scribble/internal/terminal"
)

type fakeProc struct {
	pr *io.PipeReader
	pw *io.PipeWriter

	mu      sync.Mutex
	written []byte
	resizes []Size
	kills   int
	code    int

	exit     chan struct{}
	exitOnce sync.Once
}

func newFakeProc() *fakeProc {
	pr, pw := io.Pipe()
	return &fakeProc{pr: pr, pw: pw, exit: make(chan struct{})}
}

func (f *fakeProc) Read(p []byte) (int, error) { return f.pr.Read(p) }
func (f *fakeProc) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.written = append(f.written, p...)
	return len(p), nil
}
func (f *fakeProc) Resize(s Size) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resizes = append(f.resizes, s)
	return nil
}
func (f *fakeProc) Kill() error {
	f.mu.Lock()
	f.kills++
	f.mu.Unlock()
	f.pw.Close()
	f.exitOnce.Do(func() { close(f.exit) })
	return nil
}
func (f *fakeProc) Wait() (int, error) {
	<-f.exit
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.code, nil
}

// exitWith makes Wait return code without touching the reader.
func (f *fakeProc) exitWith(code int) {
	f.mu.Lock()
	f.code = code
	f.mu.Unlock()
	f.exitOnce.Do(func() { close(f.exit) })
}
func (f *fakeProc) killCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.kills }
func (f *fakeProc) wrote() string  { f.mu.Lock(); defer f.mu.Unlock(); return string(f.written) }

type exitEvent struct {
	id   string
	code int
}

type recEmitter struct {
	mu    sync.Mutex
	data  map[string][]byte
	exits []exitEvent
	ch    chan struct{}
}

func newRecEmitter() *recEmitter {
	return &recEmitter{data: map[string][]byte{}, ch: make(chan struct{}, 1)}
}
func (r *recEmitter) poke() {
	select {
	case r.ch <- struct{}{}:
	default:
	}
}
func (r *recEmitter) Data(id string, b []byte) {
	r.mu.Lock()
	r.data[id] = append(r.data[id], b...)
	r.mu.Unlock()
	r.poke()
}
func (r *recEmitter) Exit(id string, code int) {
	r.mu.Lock()
	r.exits = append(r.exits, exitEvent{id, code})
	r.mu.Unlock()
	r.poke()
}
func (r *recEmitter) exitList() []exitEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]exitEvent(nil), r.exits...)
}
func (r *recEmitter) output(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return string(r.data[id])
}

// waitFor polls cond whenever the emitter signals, until the deadline.
func (r *recEmitter) waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(d)
	for !cond() {
		select {
		case <-r.ch:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

type fakeFarm struct {
	mu    sync.Mutex
	procs []*fakeProc
}

func (f *fakeFarm) start(Spec) (Process, error) {
	p := newFakeProc()
	f.mu.Lock()
	f.procs = append(f.procs, p)
	f.mu.Unlock()
	return p, nil
}
func (f *fakeFarm) at(i int) *fakeProc { f.mu.Lock(); defer f.mu.Unlock(); return f.procs[i] }

func TestOpenLimit(t *testing.T) {
	farm := &fakeFarm{}
	m := NewManager(newRecEmitter(), farm.start)
	defer m.CloseAll()
	for i := 0; i < MaxSessions; i++ {
		if _, err := m.Open(Spec{}); err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
	}
	_, err := m.Open(Spec{})
	if err == nil || err.Error() != "too many terminals are open (8)" {
		t.Fatalf("9th open: %v", err)
	}
}

func TestOpenIDFormat(t *testing.T) {
	farm := &fakeFarm{}
	m := NewManager(newRecEmitter(), farm.start)
	defer m.CloseAll()
	a, _ := m.Open(Spec{})
	b, _ := m.Open(Spec{})
	if len(a) != 16 || a == b || strings.Trim(a, "0123456789abcdef") != "" {
		t.Fatalf("ids %q %q", a, b)
	}
	ids := m.IDs()
	if !sort.StringsAreSorted(ids) || len(ids) != 2 {
		t.Fatalf("IDs() = %v", ids)
	}
}

func TestInputResizeRouting(t *testing.T) {
	farm := &fakeFarm{}
	m := NewManager(newRecEmitter(), farm.start)
	defer m.CloseAll()
	id1, _ := m.Open(Spec{})
	m.Open(Spec{})
	if err := m.Input(id1, []byte("ls\n")); err != nil {
		t.Fatal(err)
	}
	if got := farm.at(0).wrote(); got != "ls\n" {
		t.Fatalf("process 1 got %q", got)
	}
	if got := farm.at(1).wrote(); got != "" {
		t.Fatalf("process 2 got %q", got)
	}
	if err := m.Resize(id1, Size{Cols: 0, Rows: 0}); err != nil {
		t.Fatal(err)
	}
	rs := farm.at(0).resizes
	if len(rs) != 1 || rs[0] != (Size{Cols: 80, Rows: 24}) {
		t.Fatalf("resizes %v", rs)
	}
}

func TestUnknownID(t *testing.T) {
	m := NewManager(newRecEmitter(), (&fakeFarm{}).start)
	if err := m.Input("nope", []byte("x")); err == nil || err.Error() != "no terminal nope" {
		t.Fatalf("Input: %v", err)
	}
	if err := m.Resize("nope", Size{Cols: 1, Rows: 1}); err == nil || err.Error() != "no terminal nope" {
		t.Fatalf("Resize: %v", err)
	}
	m.Ack("nope", 5)
	if err := m.Close("nope"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if ids := m.IDs(); ids == nil || len(ids) != 0 {
		t.Fatalf("IDs() = %#v", ids)
	}
}

func TestOutputIsEmitted(t *testing.T) {
	em := newRecEmitter()
	farm := &fakeFarm{}
	m := NewManager(em, farm.start)
	defer m.CloseAll()
	id, _ := m.Open(Spec{})
	farm.at(0).pw.Write([]byte("hello"))
	em.waitFor(t, 2*time.Second, "output", func() bool { return em.output(id) == "hello" })
}

func TestExitEmitted(t *testing.T) {
	em := newRecEmitter()
	farm := &fakeFarm{}
	m := NewManager(em, farm.start)
	id, _ := m.Open(Spec{})
	p := farm.at(0)
	p.pw.Write([]byte("bye"))
	p.pw.Close()
	p.exitWith(3)
	em.waitFor(t, 2*time.Second, "exit", func() bool { return len(em.exitList()) == 1 })
	if got := em.exitList()[0]; got != (exitEvent{id, 3}) {
		t.Fatalf("exit %v", got)
	}
	if em.output(id) != "bye" {
		t.Fatalf("output %q lost before exit", em.output(id))
	}
	if err := m.Close(id); err != nil {
		t.Fatal(err)
	}
	if n := len(em.exitList()); n != 1 {
		t.Fatalf("%d exits after Close", n)
	}
}

func TestExitWhenReaderStaysOpen(t *testing.T) {
	em := newRecEmitter()
	farm := &fakeFarm{}
	m := NewManager(em, farm.start)
	defer m.CloseAll()
	id, _ := m.Open(Spec{})
	farm.at(0).exitWith(0) // reader never ends: a background job holds the pty
	em.waitFor(t, time.Second, "exit", func() bool { return len(em.exitList()) == 1 })
	if got := em.exitList()[0]; got != (exitEvent{id, 0}) {
		t.Fatalf("exit %v", got)
	}
	if got := m.IDs(); len(got) != 1 {
		t.Fatalf("session should stay listed until Close, IDs() = %v", got)
	}
	time.Sleep(300 * time.Millisecond)
	if n := len(em.exitList()); n != 1 {
		t.Fatalf("%d exits", n)
	}
}

func TestCloseReportsMinusOne(t *testing.T) {
	em := newRecEmitter()
	farm := &fakeFarm{}
	m := NewManager(em, farm.start)
	id, _ := m.Open(Spec{})
	farm.at(0).code = 0
	if err := m.Close(id); err != nil {
		t.Fatal(err)
	}
	em.waitFor(t, 2*time.Second, "exit", func() bool { return len(em.exitList()) == 1 })
	if got := em.exitList()[0]; got != (exitEvent{id, -1}) {
		t.Fatalf("exit %v, want code -1", got)
	}
}

func TestCloseIdempotent(t *testing.T) {
	farm := &fakeFarm{}
	m := NewManager(newRecEmitter(), farm.start)
	id, _ := m.Open(Spec{})
	if err := m.Close(id); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(id); err != nil {
		t.Fatal(err)
	}
	if n := farm.at(0).killCount(); n != 1 {
		t.Fatalf("Kill called %d times", n)
	}
	if len(m.IDs()) != 0 {
		t.Fatalf("IDs() = %v", m.IDs())
	}
}

func TestCloseAllStopsEverySession(t *testing.T) {
	em := newRecEmitter()
	farm := &fakeFarm{}
	m := NewManager(em, farm.start)
	for i := 0; i < 3; i++ {
		if _, err := m.Open(Spec{}); err != nil {
			t.Fatal(err)
		}
	}
	m.CloseAll()
	if ids := m.IDs(); len(ids) != 0 {
		t.Fatalf("IDs() = %v", ids)
	}
	em.waitFor(t, 2*time.Second, "3 exits", func() bool { return len(em.exitList()) == 3 })
}
