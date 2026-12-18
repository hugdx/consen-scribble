package terminaltests

import (
	"encoding/base64"
	"strings"
	"sync"
	"testing"

	. "consen-scribble/internal/terminal"
)

type recEvent struct {
	name    string
	payload any
}

type recSink struct {
	mu sync.Mutex
	ev []recEvent
}

func (r *recSink) emit(name string, payload any) {
	r.mu.Lock()
	r.ev = append(r.ev, recEvent{name, payload})
	r.mu.Unlock()
}

func TestEventEmitter(t *testing.T) {
	var rec recSink
	down := false
	e := NewEventEmitter(rec.emit, func() bool { return down })

	e.Data("a1", []byte("hi\x00\xff"))
	e.Exit("a1", 3)
	if len(rec.ev) != 2 {
		t.Fatalf("events: %v", rec.ev)
	}
	d := rec.ev[0]
	if d.name != "terminal:data" {
		t.Fatalf("name %q", d.name)
	}
	got := d.payload.(DataEvent)
	if got.ID != "a1" || got.Data != base64.StdEncoding.EncodeToString([]byte("hi\x00\xff")) {
		t.Fatalf("data payload %+v", got)
	}
	x := rec.ev[1]
	if x.name != "terminal:exit" || x.payload.(ExitEvent) != (ExitEvent{ID: "a1", Code: 3}) {
		t.Fatalf("exit event %+v", x)
	}

	down = true
	e.Data("a1", []byte("late"))
	e.Exit("a1", -1)
	if len(rec.ev) != 2 {
		t.Fatalf("events after shutdown: %v", rec.ev[2:])
	}
}

func TestDecodeInput(t *testing.T) {
	b, err := DecodeInput(base64.StdEncoding.EncodeToString([]byte("ls\r")))
	if err != nil || string(b) != "ls\r" {
		t.Fatalf("got %q %v", b, err)
	}
	if _, err := DecodeInput("***not base64***"); err == nil || err.Error() != "invalid terminal input" {
		t.Fatalf("invalid: %v", err)
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, MaxInput+1))
	if _, err := DecodeInput(big); err == nil || err.Error() != "terminal input is too large" {
		t.Fatalf("big: %v", err)
	}
	if _, err := DecodeInput(strings.Repeat("A", 10<<20)); err == nil || err.Error() != "terminal input is too large" {
		t.Fatalf("huge: %v", err)
	}
	ok := base64.StdEncoding.EncodeToString(make([]byte, MaxInput))
	if b, err := DecodeInput(ok); err != nil || len(b) != MaxInput {
		t.Fatalf("exactly MaxInput: %d %v", len(b), err)
	}
}

func TestSaneAck(t *testing.T) {
	for _, c := range []struct {
		n    int
		want bool
	}{{0, false}, {-5, false}, {1, true}, {MaxAck, true}, {MaxAck + 1, false}} {
		if got := SaneAck(c.n); got != c.want {
			t.Errorf("SaneAck(%d) = %v", c.n, got)
		}
	}
}
