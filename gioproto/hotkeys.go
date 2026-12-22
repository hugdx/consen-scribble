package main

import (
	"errors"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
)

// hotkey is a command of the main window with its default key, which is also
// its name in the settings.
type hotkey struct {
	keys, label string
	busy        bool // not while an operation runs
	do          func(u *ui)
}

var hotkeys []hotkey

func init() { // the commands use the list
	parent := func(u *ui) {
		if c := u.m.commit(); c != nil && len(c.Parents) > 0 {
			u.goTo(c.Parents[0])
		}
	}
	hotkeys = []hotkey{
		{"Ctrl+Space", "Commit…", false, (*ui).showCommitTab}, {"Ctrl+Down", "Pull/Fetch…", true, (*ui).askPullDialog}, {"Ctrl+Up", "Push…", true, (*ui).askPush},
		{"Ctrl+B", "Create branch…", true, func(u *ui) { u.askBranch(u.selectedRev()) }}, {"Ctrl+.", "Checkout branch…", true, func(u *ui) { u.askCheckout("") }},
		{"Ctrl+M", "Merge branches…", true, func(u *ui) { u.askMerge("") }}, {"Ctrl+Shift+E", "Rebase…", true, func(u *ui) { u.askRebase("") }},
		{"Ctrl+T", "Create tag…", true, func(u *ui) { u.askTag(u.selectedRev()) }},
		{"Ctrl+O", "Open…", false, (*ui).askOpen}, {"Ctrl+W", "Close repository", false, (*ui).closeCurrent}, {"Ctrl+Q", "Exit", false, func(u *ui) { u.quit() }},
		{"Ctrl+,", "Settings…", false, (*ui).openSettings}, {"Ctrl+G", "Git bash", false, (*ui).showTerm}, {"F12", "Git command log", false, (*ui).openCommands},
		{"Ctrl+Shift+O", "File Explorer", false, (*ui).openExplorer}, {"Ctrl+Shift+C", "Go to current revision", false, (*ui).goHead}, {"Ctrl+Shift+G", "Go to commit…", false, (*ui).askGoTo},
		{"Ctrl+\\", "Toggle between artificial and HEAD commits", false, (*ui).toggleArtificial},
		{"Ctrl+N", "Go to child commit", false, (*ui).goChild}, {"Ctrl+P", "Go to parent commit", false, parent},
		{"Alt+Left", "Navigate backward", false, func(u *ui) { u.navigate(-1) }}, {"Alt+Right", "Navigate forward", false, func(u *ui) { u.navigate(1) }},
		{"Ctrl+Shift+A", "Show all branches", false, func(u *ui) { u.setBranches("") }}, {"Ctrl+Shift+U", "Show current branch only", false, func(u *ui) { u.setBranches("current") }},
		{"Ctrl+Shift+T", "Show filtered branches", false, func(u *ui) { u.setBranches("filtered") }},
		{"Ctrl+1", "Show the Commit tab", false, func(u *ui) { u.bottom = bottomCommit }}, {"Ctrl+2", "Show the Diff tab", false, func(u *ui) { u.bottom = bottomDiff }},
		{"Ctrl+3", "Show the File tree tab", false, func(u *ui) { u.bottom = bottomTree }},
	}
}

// keyOf is the key in use for the command with the default key std.
func keyOf(own map[string]string, std string) string {
	if k, ok := own[std]; ok {
		return k
	}
	return std
}

type keyCombo struct {
	mods key.Modifiers
	name key.Name
}

type keyMod struct {
	mod  key.Modifiers
	name string
}

var (
	keyMods  = []keyMod{{key.ModShortcut, "Ctrl"}, {key.ModAlt, "Alt"}, {key.ModShift, "Shift"}}
	keyNames = map[string]key.Name{"Space": key.NameSpace, "Up": key.NameUpArrow, "Down": key.NameDownArrow, "Left": key.NameLeftArrow, "Right": key.NameRightArrow,
		"Home": key.NameHome, "End": key.NameEnd, "PageUp": key.NamePageUp, "PageDown": key.NamePageDown, "Delete": key.NameDeleteForward, "Backspace": key.NameDeleteBackward}
	functionKeys = []string{"F1", "F2", "F3", "F4", "F6", "F7", "F8", "F9", "F10", "F11", "F12"} // F5 always refreshes
)

// parseKeys reads a key such as Ctrl+Shift+B.
func parseKeys(s string) (keyCombo, error) {
	bad := errors.New(trf("%s cannot be used as a key.", s))
	var k keyCombo
	for {
		word, rest, more := strings.Cut(s, "+")
		if !more || rest == "" {
			break
		}
		i := slices.IndexFunc(keyMods, func(m keyMod) bool { return strings.EqualFold(m.name, strings.TrimSpace(word)) })
		if i < 0 {
			return k, bad
		}
		k.mods |= keyMods[i].mod
		s = rest
	}
	s = strings.ToUpper(strings.TrimSpace(s))
	if slices.Contains(functionKeys, s) {
		k.name = key.Name(s)
		return k, nil
	}
	if k.mods&^key.ModShift == 0 {
		return k, bad // alone these type text or move in lists
	}
	for n, name := range keyNames {
		if strings.EqualFold(n, s) {
			k.name = name
			return k, nil
		}
	}
	if len(s) != 1 || s[0] <= ' ' || s[0] > '~' {
		return k, bad
	}
	k.name = key.Name(s)
	return k, nil
}

func (k keyCombo) String() string {
	s := ""
	for _, m := range keyMods {
		if k.mods.Contain(m.mod) {
			s += m.name + "+"
		}
	}
	for n, name := range keyNames {
		if name == k.name {
			return s + n
		}
	}
	return s + string(k.name)
}

// mainKeys handles the shortcuts of the main window.
func (u *ui) mainKeys(gtx layout.Context) {
	m := u.m
	if len(u.dialogs) > 0 || len(u.pages) > 0 || u.menu != nil || u.blocked() != nil || m.term != nil && gtx.Focused(m.term) {
		return // the shell gets every key
	}
	typing := gtx.Focused(&u.search) || gtx.Focused(&u.branchBox) || gtx.Focused(&u.sideBox)
	for _, h := range hotkeys {
		k, err := parseKeys(keyOf(prefs.Hotkeys, h.keys))
		if err != nil || typing && k.mods == key.ModAlt {
			continue
		}
		if _, ok := nextKey(gtx, keyFilter{Required: k.mods, Name: k.name}); ok && !(h.busy && m.op != nil) {
			h.do(u)
			return
		}
	}
}
