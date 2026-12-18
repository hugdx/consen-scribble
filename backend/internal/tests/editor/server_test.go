package editortests

import (
	. "consen-scribble/internal/editor"

	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const waitTimeout = 10 * time.Second

type fakeUI struct {
	shows   chan MessagePrompt
	cancels chan string
}

func newFakeUI() *fakeUI {
	return &fakeUI{shows: make(chan MessagePrompt, 16), cancels: make(chan string, 16)}
}

func (f *fakeUI) Show(p MessagePrompt) { f.shows <- p }
func (f *fakeUI) Cancel(id string)     { f.cancels <- id }

func (f *fakeUI) nextShow(t *testing.T) MessagePrompt {
	t.Helper()
	select {
	case p := <-f.shows:
		return p
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for Show")
	}
	return MessagePrompt{}
}

type serverFixture struct {
	srv  *Server
	ui   *fakeUI
	file string
	hash string
}

func newServerFixture(t *testing.T) *serverFixture {
	t.Helper()
	ui := newFakeUI()
	srv, err := NewServer(ui)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	d := t.TempDir()
	hash := strings.Repeat("a", 40)
	file := filepath.Join(d, "COMMIT_EDITMSG")
	write(t, file, "old\n\n# c\n")
	write(t, filepath.Join(d, "rebase-merge", "done"), "reword "+hash+"\n")
	return &serverFixture{srv: srv, ui: ui, file: file, hash: hash}
}

// start runs the helper in the background and returns a channel for its exit code.
func (fx *serverFixture) start(t *testing.T, env []string) chan int {
	ch := make(chan int, 1)
	go func() { ch <- runHelper(t, append(env, EnvMsgPreset+"="), fx.file) }()
	return ch
}

func waitExit(t *testing.T, ch chan int) int {
	t.Helper()
	select {
	case c := <-ch:
		return c
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for helper exit")
	}
	return -1
}

func TestServerRoundTrip(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	exit := fx.start(t, env)
	p := fx.ui.nextShow(t)
	if p.Action != "reword" || p.Hash != fx.hash || p.Message != "old" || !strings.Contains(p.Comments, "# c") {
		t.Fatalf("prompt = %+v", p)
	}
	if err := fx.srv.Answer(p.ID, "answered\r\nline2", false); err != nil {
		t.Fatal(err)
	}
	if c := waitExit(t, exit); c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if got := read(t, fx.file); got != "answered\nline2\n" {
		t.Errorf("file = %q", got)
	}
}

func TestServerCancel(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	exit := fx.start(t, env)
	p := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p.ID, "", true); err != nil {
		t.Fatal(err)
	}
	if c := waitExit(t, exit); c != 1 {
		t.Fatalf("exit = %d", c)
	}
	if got := read(t, fx.file); got != "old\n\n# c\n" {
		t.Errorf("file changed: %q", got)
	}
}

func TestServerReleaseCancelsPrompt(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	exit := fx.start(t, env)
	p := fx.ui.nextShow(t)
	release()
	release() // idempotent
	select {
	case id := <-fx.ui.cancels:
		if id != p.ID {
			t.Errorf("cancelled %q, want %q", id, p.ID)
		}
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for Cancel")
	}
	if c := waitExit(t, exit); c != 1 {
		t.Fatalf("exit = %d", c)
	}
	if err := fx.srv.Answer(p.ID, "x", false); !errors.Is(err, ErrUnknownPrompt) {
		t.Errorf("Answer err = %v", err)
	}
}

func TestServerWrongToken(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	for i, e := range env {
		if strings.HasPrefix(e, EnvToken+"=") {
			env[i] = EnvToken + "=bad"
		}
	}
	if c := waitExit(t, fx.start(t, env)); c != 1 {
		t.Fatalf("exit = %d", c)
	}
	select {
	case p := <-fx.ui.shows:
		t.Fatalf("unexpected Show: %+v", p)
	default:
	}
}

func TestServerCloseTwice(t *testing.T) {
	fx := newServerFixture(t)
	fx.srv.Close()
	fx.srv.Close()
}

func TestServerCancelAllReleasesEveryPrompt(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	exit := fx.start(t, env)
	p := fx.ui.nextShow(t)
	fx.srv.CancelAll()
	select {
	case id := <-fx.ui.cancels:
		if id != p.ID {
			t.Errorf("cancelled %q, want %q", id, p.ID)
		}
	case <-time.After(waitTimeout):
		t.Fatal("timed out waiting for Cancel")
	}
	if c := waitExit(t, exit); c != 1 {
		t.Fatalf("exit = %d", c)
	}
	if err := fx.srv.Answer(p.ID, "x", false); !errors.Is(err, ErrUnknownPrompt) {
		t.Errorf("Answer err = %v", err)
	}
	// The server keeps working for later commands.
	env2, release2 := fx.srv.Issue("")
	defer release2()
	exit2 := fx.start(t, env2)
	p2 := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p2.ID, "again", false); err != nil {
		t.Fatal(err)
	}
	if c := waitExit(t, exit2); c != 0 {
		t.Fatalf("exit2 = %d", c)
	}
}

func TestServerAnswerTooLargeKeepsPromptOpen(t *testing.T) {
	fx := newServerFixture(t)
	env, release := fx.srv.Issue("")
	defer release()
	exit := fx.start(t, env)
	p := fx.ui.nextShow(t)
	if err := fx.srv.Answer(p.ID, strings.Repeat("x", 2<<20), false); !errors.Is(err, ErrMessageTooLarge) {
		t.Fatalf("Answer err = %v, want ErrMessageTooLarge", err)
	}
	if err := fx.srv.Answer(p.ID, "short", false); err != nil {
		t.Fatalf("prompt should still be open: %v", err)
	}
	if c := waitExit(t, exit); c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if got := read(t, fx.file); got != "short\n" {
		t.Errorf("file = %q", got)
	}
}
