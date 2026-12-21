package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

type ctxT = context.Context

// These tests change the settings file or package state, so they are not
// parallel.

func TestSettingsKeepForeignKeys(t *testing.T) {
	foreign := json.RawMessage(`{"Ctrl+K":"x"}`)
	if err := store().SaveValues(map[string]json.RawMessage{"hotkeys": foreign, "tabSize": json.RawMessage("8"), "theme": json.RawMessage(`"light"`), "graphFirstParent": json.RawMessage(`"broken"`)}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store().SaveValues(nil); loadPrefs() })
	loadPrefs()
	if prefs.TabSize != 8 || prefs.Theme != "light" || colBg != rgb(lightPalette.bg) || prefs.FirstParent {
		t.Fatalf("prefs = %+v", prefs)
	}
	d := open(t, repo(t), false)
	d.u.openSettingsAt("colors")
	d.frame()
	d.click("dark")
	d.click("OK")
	d.wait("the window to close", func() bool { return d.u.findWin(func(w *win) bool { return w.settings != nil }) == nil })
	if colBg != rgb(darkPalette.bg) {
		t.Error("the theme did not change")
	}
	f, err := store().Peek()
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]string
	if json.Unmarshal(f.Values["hotkeys"], &keys) != nil || keys["Ctrl+K"] != "x" {
		t.Errorf("hotkeys = %s", f.Values["hotkeys"])
	}
	eq(t, "theme", string(f.Values["theme"]), `"dark"`)
	eq(t, "tab size", string(f.Values["tabSize"]), "8")
	if _, ok := f.Values["codeFontSize"]; ok {
		t.Error("an unchanged default was written")
	}
}

func TestDamagedSettingsAreNotReplaced(t *testing.T) {
	path := settings.DefaultPath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path); loadPrefs() })
	loadPrefs()
	if err := savePrefs(); err == nil {
		t.Error("want an error")
	}
	b, _ := os.ReadFile(path)
	eq(t, "file", string(b), "{broken")
}

func TestScriptEvents(t *testing.T) {
	// "git" is the one program that is there on every system.
	mk := func(id, event, args string) settings.Script {
		return settings.Script{ID: id, Name: id, Enabled: true, Command: "git", Arguments: args, Mode: "progress", Event: event}
	}
	set := func(list ...settings.Script) {
		if err := store().SaveScripts(list); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = store().SaveScripts(nil) })
	d := open(t, repo(t), false)
	commit := func(msg string) {
		write(t, d.dir, msg, msg)
		d.git("add", ".")
		d.u.m.refresh()
		d.idleReload()
		d.u.message.SetText(msg)
		d.u.commit(false)
		d.idle()
	}
	set(mk("stop", "beforeCommit", "rev-parse --verify nosuchref"))
	commit("refused")
	if len(d.u.dialogs) != 1 || !strings.Contains(d.u.dialogs[0].text, "beforeCommit") {
		t.Fatalf("dialogs = %v", d.dialogTexts())
	}
	d.u.dialogs = nil
	eq(t, "HEAD", d.git("log", "-1", "--format=%s"), "second")
	eq(t, "message is kept", d.u.message.Text(), "refused")

	set(mk("mark", "afterCommit", "tag done-{cHash}"))
	commit("accepted")
	d.noDialogs()
	hash := d.git("rev-parse", "HEAD")
	for end := time.Now().Add(5 * time.Second); d.git("tag", "-l", "done-*") == "" && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	eq(t, "after script", d.git("tag", "-l", "done-*"), "done-"+hash)
}

func TestScriptPageAddsScript(t *testing.T) {
	t.Cleanup(func() { _ = store().SaveScripts(nil) })
	d := open(t, repo(t), false)
	d.u.openScripts()
	d.table()
	d.click("Add…")
	d.typeText("Status")
	x := d.u.dialogs[0]
	x.fields[1].editor.SetText("git")
	x.fields[2].editor.SetText("status")
	d.click("afterPull")
	eq(t, "event", x.choices[0].value, "afterPull")
	d.click("only by hand")
	d.click("Save")
	d.noDialogs()
	f, _ := store().Peek()
	if len(f.Scripts) != 1 || f.Scripts[0].Name != "Status" || f.Scripts[0].Event != "" {
		t.Fatalf("scripts = %+v", f.Scripts)
	}
	d.u.runScript(f.Scripts[0], nil, "")
	d.wait("the output", func() bool { return len(d.u.dialogs) == 1 })
	if !strings.Contains(d.u.dialogs[0].text, "On branch main") {
		t.Errorf("output = %q", d.u.dialogs[0].text)
	}
}

func TestRepositoryTabs(t *testing.T) {
	d := start(t)
	other := repo(t)
	gitRun(t, other, "commit", "--allow-empty", "-qm", "in the other one")
	first := d.u.m
	d.u.message.SetText("draft")
	d.u.tab = tabCommit

	hold := make(chan struct{}) // an operation goes on while another tab is shown
	first.run("Slow", func(ctx ctxT, _ func(string)) (git.OpResult, error) {
		select {
		case <-hold:
		case <-ctx.Done():
		}
		return git.OpResult{}, ctx.Err()
	}, func() { first.note = "finished" })
	if err := d.u.open(other); err != nil {
		t.Fatal(err)
	}
	d.wait("the other repository", func() bool { return d.u.m != first && len(d.u.m.rows) == 3 })
	eq(t, "message of the new tab", d.u.message.Text(), "")
	close(hold)
	if err := d.u.open(d.dir); err != nil { // open already: its tab comes back
		t.Fatal(err)
	}
	if d.u.m != first || len(d.u.repos) != 2 {
		t.Fatalf("tabs = %d", len(d.u.repos))
	}
	d.wait("the operation", func() bool { return first.op == nil })
	eq(t, "note", first.note, "finished")
	eq(t, "message", d.u.message.Text(), "draft")
	d.u.tab = tabHistory // the commit window covers the tabs
	d.click("×")
	d.frame()
	if len(d.u.repos) != 1 || d.u.m == first {
		t.Fatal("the tab did not close")
	}
	d.u.closeRepo(d.u.current())
	d.frame()
	if _, ok := d.find("Create new repository"); !ok {
		t.Error("no start screen after the last tab")
	}
}

func TestClosingTabDuringOperationAsks(t *testing.T) {
	d := start(t)
	d.u.m.run("Slow", func(ctx ctxT, _ func(string)) (git.OpResult, error) { <-ctx.Done(); return git.OpResult{}, ctx.Err() }, nil)
	d.u.closeRepo(d.u.current())
	if len(d.u.repos) != 1 || len(d.u.dialogs) != 1 {
		t.Fatal("must ask")
	}
}

func TestCloneAndInit(t *testing.T) {
	d := start(t)
	into := t.TempDir()
	d.u.runClone(git.CloneOptions{URL: d.dir, Directory: filepath.Join(into, "copy")})
	d.wait("the clone", func() bool { return len(d.u.repos) == 2 && len(d.u.dialogs) == 0 })
	eq(t, "clone", filepath.Base(d.u.m.root), "copy")
	d.u.askInit()
	d.frame()
	d.typeText(filepath.Join(into, "fresh"))
	d.key(key.NameReturn, 0)
	d.noDialogs()
	eq(t, "new repository", filepath.Base(d.u.m.root), "fresh")
	d.idleReload() // an empty repository shows no errors
	if d.u.m.logErr != nil {
		t.Errorf("log of an empty repository: %v", d.u.m.logErr)
	}
}

func TestMenuClosesWithEscape(t *testing.T) {
	d := start(t)
	d.u.openMenu(d.u.commandsMenu()...)
	d.key(key.NameEscape, 0)
	if d.u.menu != nil {
		t.Error("the menu is still open")
	}
}

func TestDragSplit(t *testing.T) {
	d := start(t)
	before := d.u.splitSide.ratio
	d.drag(float32(1280)*before, 400, 400, 400)
	if r := d.u.splitSide.ratio; r < 0.29 || r > 0.34 {
		t.Errorf("ratio = %v", r)
	}
}

// Reads a public repository from GitHub; only with GIO_NET=1.
func TestPullRequestsOnline(t *testing.T) {
	if os.Getenv("GIO_NET") == "" {
		t.Skip("needs the network")
	}
	d := start(t)
	d.git("remote", "add", "origin", "https://github.com/octocat/Hello-World.git")
	d.u.openPulls("open")
	p := d.table()
	if len(p.rows) == 0 {
		t.Fatal("no pull requests")
	}
	t.Log(p.rows[0].cells, len(p.doc.rows))
	p.open(p.rows[0])
	f := d.table()
	t.Log(f.column(1))
}
