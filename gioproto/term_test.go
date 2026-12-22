package main

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func (t *term) screen() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var b strings.Builder
	for y := range t.emu.ScrollbackLen() + t.emu.Height() {
		b.WriteString(t.lineText(y, 0, t.emu.Width()) + "\n")
	}
	return b.String()
}

func TestTerminal(t *testing.T) {
	d := start(t)
	d.click("tab Console")
	tm := d.u.m.term
	if tm == nil {
		t.Fatalf("no terminal: %v", d.dialogTexts())
	}
	d.wait("the prompt", func() bool { return strings.TrimSpace(tm.screen()) != "" })
	d.typeText("git log --format=XX%sXX")
	d.key(key.NameReturn, 0)
	d.wait("the output", func() bool { return strings.Contains(tm.screen(), "XXfirstXX") })
	d.typeText("echo 'Tiếng Việt'")
	d.wait("the typed text", func() bool { return strings.Contains(tm.screen(), "echo 'Tiếng Việt'") }) // without a later key
	d.key(key.NameReturn, 0)
	d.wait("Unicode", func() bool { return strings.Count(tm.screen(), "Tiếng Việt") >= 2 })
	d.typeText("exit")
	d.key(key.NameReturn, 0)
	d.wait("the end", func() bool { _, ok := d.find("Start again"); return ok })
	d.click("Start again")
	d.frame()
	if d.u.m.term == tm || d.u.m.term == nil {
		t.Error("no new shell")
	}
}
