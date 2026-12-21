package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/unit"
	"gioui.org/widget/material"

	"consen-scribble/internal/settings"
)

// prefs are the settings this UI uses. They live in the settings file of the
// main app under the same keys; everything else in it is kept as it is.
type prefsData struct {
	Language        string `json:"language"`
	Theme           string `json:"theme"` // dark, light, system
	RelativeDates   bool   `json:"relativeDates"`
	CodeFontSize    int    `json:"codeFontSize"`
	TabSize         int    `json:"tabSize"`
	HighlightDiff   bool   `json:"highlightDiff"`
	ShowRemotes     bool   `json:"graphShowRemotes"`
	ShowTags        bool   `json:"graphShowTags"`
	ShowStashes     bool   `json:"graphShowStashes"`
	ShowReflog      bool   `json:"graphShowReflog"`
	FirstParent     bool   `json:"graphFirstParent"`
	Order           string `json:"graphOrder"`
	BlameWhitespace bool   `json:"blameIgnoreWhitespace"`
	BlameMoves      int    `json:"blameDetectMoves"`
	FetchMinutes    int    `json:"backgroundFetchMinutes"`
	FetchPrune      bool   `json:"backgroundFetchPrune"`

	// Only this UI has these.
	Artificial     bool   `json:"gioArtificialCommits"`
	GrayOthers     bool   `json:"gioNonRelativesGray"`
	HideGraph      bool   `json:"gioHideGraph"`
	HideAvatar     bool   `json:"gioHideAvatar"`
	HideAuthor     bool   `json:"gioHideAuthor"`
	HideDate       bool   `json:"gioHideDate"`
	HideHash       bool   `json:"gioHideHash"`
	HiddenSections string `json:"gioHiddenSections"` // of the left panel
	DiffWhitespace string `json:"gioDiffWhitespace"`
	DiffContext    int    `json:"gioDiffContext"`
	DiffFull       bool   `json:"gioDiffFull"`
	CloseCommit    bool   `json:"gioCloseCommitWindow"`

	ShowCommitCount bool   `json:"gioCommitCount"`
	ShowArtCount    bool   `json:"gioArtificialCount"`
	ShowStashCount  bool   `json:"gioStashCount"`
	ShowAheadBehind bool   `json:"gioAheadBehind"`
	CloseProcess    bool   `json:"gioCloseProcess"`
	StashUntracked  bool   `json:"gioStashUntracked"`
	OpenLast        bool   `json:"gioOpenLast"`
	CloneDir        string `json:"gioCloneDir"`
	PullAction      string `json:"gioPullAction"`
	HideInfoAvatar  bool   `json:"gioHideInfoAvatar"`
	BranchSort      string `json:"gioBranchSort"`  // "" = name, date
	BranchOrder     string `json:"gioBranchOrder"` // "" = ascending, desc
	PrioBranches    string `json:"gioPrioBranches"`
	PrioRemotes     string `json:"gioPrioRemotes"`
	MultiColor      bool   `json:"gioMultiColor"`
	AltRows         bool   `json:"gioAlternateRows"`
	GrayText        bool   `json:"gioNonRelativesTextGray"`
	HighlightMine   bool   `json:"gioHighlightAuthored"`
	FillRefs        bool   `json:"gioFillRefs"`
	UIFont          string `json:"gioFont"`
	CodeFont        string `json:"gioCodeFont"`
	CheckoutDialog  bool   `json:"gioCheckoutDialog"`
	Normalise       bool   `json:"gioNormaliseBranch"`
	NormaliseWith   string `json:"gioNormaliseSymbol"` // "" = _, none
	PushLease       bool   `json:"gioPushLease"`
	AskCheckout     bool   `json:"gioAskCheckout"`
	AskPrune        bool   `json:"gioAskPrune"`
	AskAmend        bool   `json:"gioAskAmend"`
	AskUndo         bool   `json:"gioAskUndo"`
	AskDetached     bool   `json:"gioAskDetached"`
	AskDrop         bool   `json:"gioAskDrop"`
	AskAbort        bool   `json:"gioAskAbort"`
	HideConsole     bool   `json:"gioHideConsole"`
	HideGPG         bool   `json:"gioHideGPG"`
	HideOutput      bool   `json:"gioHideOutput"`
	RememberAmend   bool   `json:"gioRememberAmend"`
	SecondLine      bool   `json:"gioSecondLine"`
	Messages        int    `json:"gioMessages"`
	AllParents      bool   `json:"gioAllParents"`
	SSH             string `json:"gioSSH"` // program, "" = OpenSSH
	GitPath         string `json:"gioGitPath"`
	ToolsPath       string `json:"gioToolsPath"`
	Home            string `json:"gioHome"`

	Hotkeys map[string]string `json:"gioHotkeys,omitempty"` // default key -> key in use
}

func defaultPrefs() prefsData {
	return prefsData{Language: "system", Theme: "light", RelativeDates: true, CodeFontSize: 13, TabSize: 4, HighlightDiff: true,
		ShowRemotes: true, ShowTags: true, ShowStashes: true, FetchPrune: true,
		Artificial: true, GrayOthers: true, CloseCommit: true,
		ShowCommitCount: true, ShowArtCount: true, ShowAheadBehind: true, CloseProcess: true, StashUntracked: true,
		MultiColor: true, AltRows: true, HighlightMine: true, Normalise: true, AskUndo: true, AskDrop: true, AskAbort: true, Messages: 12, AllParents: true}
}

var (
	prefs    = defaultPrefs()
	themeGen int // bumped by a theme change: highlighted text is coloured again
)

func store() *settings.Store { return settings.NewStore(settings.DefaultPath()) }

// read takes over the values; the json tags are the keys.
func (p *prefsData) read(values map[string]json.RawMessage) {
	for k, v := range values {
		one, err := json.Marshal(map[string]json.RawMessage{k: v})
		if err == nil {
			_ = json.Unmarshal(one, p) // a value of the wrong type keeps the default
		}
	}
	p.CodeFontSize = min(max(p.CodeFontSize, 9), 24)
	p.TabSize = min(max(p.TabSize, 1), 16)
	p.BlameMoves = min(max(p.BlameMoves, 0), 3)
	p.FetchMinutes = max(p.FetchMinutes, 0)
	p.Messages = min(max(p.Messages, 1), 100)
	p.DiffContext = min(max(p.DiffContext, 0), 9999)
	if !slices.Contains([]string{"", "all", "change", "eol"}, p.DiffWhitespace) {
		p.DiffWhitespace = ""
	}
}

func loadPrefs() {
	f, _ := store().Peek() // a damaged file gives the defaults
	prefs = defaultPrefs()
	prefs.read(f.Values)
	applyLanguage(prefs.Language)
	applyTheme(prefs.Theme)
	applyEnv()
}

// startEnv are the variables as the program was started.
var startEnv = map[string]string{"PATH": os.Getenv("PATH"), "HOME": os.Getenv("HOME"), "GIT_SSH": os.Getenv("GIT_SSH")}

// applyEnv tells git and the programs it starts about the paths chosen.
func applyEnv() {
	set := func(k, v string) {
		if v != "" {
			os.Setenv(k, v)
		} else if startEnv[k] != "" {
			os.Setenv(k, startEnv[k])
		} else {
			os.Unsetenv(k)
		}
	}
	path := startEnv["PATH"]
	if prefs.GitPath != "" {
		path = filepath.Dir(prefs.GitPath) + string(os.PathListSeparator) + path
	}
	if prefs.ToolsPath != "" {
		path += string(os.PathListSeparator) + prefs.ToolsPath
	}
	set("PATH", path)
	set("HOME", prefs.Home)
	set("GIT_SSH", prefs.SSH)
}

// savePrefs writes the changed keys next to the ones this UI does not know.
func savePrefs() error {
	s := store()
	f, err := s.Peek()
	if err != nil {
		return err // never replace a file that cannot be read
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	mine := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &mine); err != nil {
		return err
	}
	old := defaultPrefs()
	old.read(f.Values)
	was, _ := json.Marshal(old)
	before := map[string]json.RawMessage{}
	_ = json.Unmarshal(was, &before)
	if f.Values == nil {
		f.Values = map[string]json.RawMessage{}
	}
	if _, ok := mine["gioHotkeys"]; !ok { // none is changed any more
		delete(f.Values, "gioHotkeys")
	}
	for k, v := range mine {
		if string(before[k]) != string(v) {
			f.Values[k] = v
		}
	}
	return s.SaveValues(f.Values)
}

// ---------- theme ----------

type palette struct {
	bg, bg2, bg3, fg, muted, border, sel, hover, selText    uint32
	accent, primary, button, add, del, err, warn, theirs    uint32
	banner, green                                           uint32
	title, selOff, mine, alt, others, message               uint32 // window title, selection without focus, own commits, every other row, other branches, commit message
	local, remote, tag, hunk, gutter                        uint32
	comment, str, number, typ, keyword, function, attribute uint32
	lanes                                                   [8]uint32
}

var (
	darkPalette = palette{bg: 0x292929, bg2: 0x1f1f1f, bg3: 0x141414, fg: 0xe6e6e6, muted: 0x999999, border: 0x525252, sel: 0x3d3d3d, hover: 0x313131, selText: 0x264f78,
		accent: 0x479ef5, primary: 0x115ea3, button: 0x3a3a3a, add: 0x303f30, del: 0x452f2f, err: 0xf1707b, warn: 0xe8c341, theirs: 0x24384d, banner: 0x4a3c12, green: 0x6ccb5f,
		title: 0x202a33, selOff: 0x454545, mine: 0x26303d, alt: 0x2c2c2c, others: 0x5a5a5a, message: 0x333333, local: 0x6ccb5f, remote: 0xe37b7b, tag: 0x8fa8ff, hunk: 0x4ec9b0, gutter: 0x333333,
		comment: 0x6a9955, str: 0xce9178, number: 0xb5cea8, typ: 0x4ec9b0, keyword: 0x569cd6, function: 0xdcdcaa, attribute: 0x9cdcfe,
		lanes: [8]uint32{0x479ef5, 0xf7894a, 0x6ccb5f, 0xe3738b, 0xb18cf2, 0xe8c341, 0x4ec9b0, 0xd78bd0}}
	// The colours of Git Extensions with its light theme.
	lightPalette = palette{bg: 0xffffff, bg2: 0xf0f0f0, bg3: 0xf0f0f0, fg: 0x000000, muted: 0x6d6d6d, border: 0xd5d5d5, sel: 0xcce8ff, hover: 0xe5f3ff, selText: 0xadd6ff,
		accent: 0x0066cc, primary: 0x0078d7, button: 0xfdfdfd, add: 0xc8ffc8, del: 0xffc8c8, err: 0xc00000, warn: 0x835b00, theirs: 0xdcebf9, banner: 0xffffe1, green: 0x008000,
		title: 0xeef4f9, selOff: 0xe5e5e5, mine: 0xeaf1ff, alt: 0xfafafa, others: 0xc8c8c8, message: 0xf4f4f4, local: 0x008000, remote: 0x8b0000, tag: 0x00008b, hunk: 0x00a0a0, gutter: 0xebebeb,
		comment: 0x008000, str: 0xa31515, number: 0x098658, typ: 0x267f99, keyword: 0x0000ff, function: 0x795e26, attribute: 0xb00000,
		lanes: [8]uint32{0xf02475, 0x3498db, 0x2ecc71, 0x8e44ad, 0xe74c3c, 0x2874a6, 0x1abc9c, 0xf1c40f}}
	colours = lightPalette
)

func applyTheme(mode string) {
	p := darkPalette
	if mode == "light" || mode == "system" && systemLight() {
		p = lightPalette
	}
	colours = p
	colBg, colBg2, colBg3 = rgb(p.bg), rgb(p.bg2), rgb(p.bg3)
	colFg, colMuted = rgb(p.fg), rgb(p.muted)
	colBorder, colSel = rgb(p.border), rgb(p.sel)
	colHover, colSelText = rgb(p.hover), rgb(p.selText)
	colAccent, colPrimary = rgb(p.accent), rgb(p.primary)
	colButton = rgb(p.button)
	colAdd, colDel = rgb(p.add), rgb(p.del)
	colError, colWarn = rgb(p.err), rgb(p.warn)
	colTheirs = rgb(p.theirs)
	laneColors = nil
	for _, c := range p.lanes {
		laneColors = append(laneColors, rgb(c))
	}
	themeGen++
}

func (u *ui) applyPalette() {
	u.th.Palette = material.Palette{Bg: colBg, Fg: colFg, ContrastBg: colPrimary, ContrastFg: rgb(0xffffff)}
}

// ---------- sizes and dates ----------

func codeSize() unit.Sp   { return unit.Sp(prefs.CodeFontSize) }
func codeHeight() unit.Dp { return unit.Dp(prefs.CodeFontSize * 3 / 2) }

// when is the date of a commit in the list.
func when(t int64) string {
	if !prefs.RelativeDates {
		return shortDate(t)
	}
	return ago(t)
}

// ago is the time since t in the words of Git Extensions.
func ago(t int64) string {
	d := time.Since(time.Unix(t, 0))
	if d < 0 {
		return shortDate(t)
	}
	days := int(d / (24 * time.Hour))
	for _, x := range []struct {
		n         int
		one, many string
	}{{days / 365, "1 year ago", "%d years ago"}, {days / 30, "1 month ago", "%d months ago"}, {days / 7, "1 week ago", "%d weeks ago"}, {days, "1 day ago", "%d days ago"},
		{int(d / time.Hour), "1 hour ago", "%d hours ago"}, {int(d / time.Minute), "1 minute ago", "%d minutes ago"}} {
		if x.n == 1 {
			return tr(x.one)
		} else if x.n > 1 {
			return trf(x.many, x.n)
		}
	}
	return trf("%d seconds ago", int(d/time.Second))
}

func applyLanguage(lang string) {
	if lang == "" || lang == "system" {
		lang = systemLanguage()
	}
	vietnamese = strings.HasPrefix(lang, "vi")
}
