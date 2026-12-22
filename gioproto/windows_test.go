package main

import "testing"

// A blocked window must not raise the modal one with every frame: the two
// windows would fight over the focus.
func TestModalIsRaisedOnlyByAPress(t *testing.T) {
	d := open(t, repo(t), false)
	raised := 0
	d.u.spawn = func(w *win) { w.raise = func() { raised++ } }
	d.u.openSettings()
	for range 5 {
		d.frame()
	}
	if raised != 0 {
		t.Errorf("raised %d times without a press", raised)
	}
	raised = 0
	d.click("Settings")
	if raised == 0 {
		t.Error("a press on the blocked window does not raise the modal one")
	}
	if n := len(d.u.wins); n != 1 {
		t.Errorf("%d windows", n)
	}
}

func TestOwnerStaysBlockedByAnotherModal(t *testing.T) {
	d := open(t, repo(t), false)
	d.u.spawn = func(*win) {}
	title := func() string { return "x" }
	a := &win{u: d.u.child(), owner: d.u, title: title, modal: true}
	b := &win{u: d.u.child(), owner: d.u, title: title, modal: true}
	d.u.openWin(a)
	if a.ownerBlockedByOther() {
		t.Error("blocked by itself")
	}
	d.u.openWin(b)
	if !a.ownerBlockedByOther() || !b.ownerBlockedByOther() {
		t.Error("the other modal window is not seen")
	}
	b.close()
	if a.ownerBlockedByOther() {
		t.Error("blocked by a closed window")
	}
}
