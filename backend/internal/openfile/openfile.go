// Package openfile guards "open with the default application": it refuses
// files the system would run rather than show, and gives every opened copy of
// a repository file a private temporary folder.
package openfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// defaultPathext is Windows' PATHEXT when the variable is unset.
const defaultPathext = ".COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC;.CPL"

func set(exts ...string) map[string]bool {
	m := map[string]bool{}
	for _, e := range exts {
		m[e] = true
	}
	return m
}

// runnableExt lists, per system, extensions whose default action runs code,
// installs something or follows a link to a program (besides PATHEXT on
// Windows and the execute bit elsewhere). A .js or .ps1 file only opens in an
// editor on macOS and Linux, so it is refused on Windows alone.
var runnableExt = map[string]map[string]bool{
	"windows": set(".com", ".exe", ".bat", ".cmd", ".vbs", ".vbe", ".js", ".jse", ".wsf", ".wsh",
		".msc", ".cpl", ".hta", ".lnk", ".url", ".scr", ".pif", ".msi", ".msp", ".ps1", ".psm1",
		".reg", ".scf", ".inf", ".jar", ".appref-ms", ".application", ".settingcontent-ms",
		".library-ms", ".gadget", ".msix", ".appx", ".appinstaller"),
	"darwin": set(".app", ".command", ".terminal", ".tool", ".workflow", ".action", ".pkg", ".mpkg",
		".scpt", ".scptd", ".applescript", ".fileloc", ".webloc", ".inetloc", ".jar"),
	// Other Unix systems: desktop launchers, and Windows programs Wine may run.
	"": set(".desktop", ".appimage", ".run", ".jar", ".exe", ".msi", ".com", ".bat", ".lnk"),
}

// Runnable reports whether opening name with the default application of goos
// would run it instead of showing it: by extension (and, on Windows, PATHEXT),
// or on other systems when it has an execute bit (macOS `open` runs such a
// file in Terminal; file managers may run it).
func Runnable(name string, mode fs.FileMode, goos, pathext string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	exts, ok := runnableExt[goos]
	if !ok {
		exts = runnableExt[""]
	}
	if ext != "" && exts[ext] {
		return true
	}
	if goos == "windows" {
		if pathext == "" {
			pathext = defaultPathext
		}
		for _, e := range strings.Split(strings.ToLower(pathext), ";") {
			if e = strings.TrimSpace(e); e != "" && e == ext {
				return true
			}
		}
		return false
	}
	return mode.IsRegular() && mode&0o111 != 0
}

// TempDirs hands out fresh private folders (0700) under one folder per app
// session, created on first use; the zero value is ready to use. Each copy
// gets its own folder, so its name can stay the original file name while no
// other local user can read it, plant a link in its place or swap it before
// it is opened.
type TempDirs struct {
	mu      sync.Mutex
	session string
}

// New returns a new empty folder that only the current user can access.
func (d *TempDirs) New() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session != "" {
		if st, err := os.Lstat(d.session); err != nil || !st.IsDir() {
			d.session = "" // removed by a temp cleaner: make another
		}
	}
	if d.session == "" {
		s, err := os.MkdirTemp("", "consen-scribble-open-")
		if err != nil {
			return "", err
		}
		d.session = s
	}
	return os.MkdirTemp(d.session, "f-")
}

// RemoveAll deletes the session folder with every copy in it (at shutdown).
// Errors are ignored: on Windows a copy still open elsewhere cannot be removed.
func (d *TempDirs) RemoveAll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.session != "" {
		_ = os.RemoveAll(d.session)
		d.session = ""
	}
}
