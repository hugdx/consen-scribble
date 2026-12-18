// Package cli parses the command line of the app binary. It is pure: it
// never touches the file system except through the isDir callback.
//
// Roadmap departure (accepted): the roadmap's backend/cmd entry point is
// replaced by this package plus main.go, because the GUI process must parse
// its own arguments to forward them to a running instance.
package cli

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Invocation is a parsed command line.
type Invocation struct {
	Command string // "", browse, commit, pull, push, merge, rebase, stash, mergeconflicts, blame, filehistory, clone, init
	Dir     string // absolute, cleaned; the file's folder for blame/filehistory; the cwd for clone
	File    string // absolute, cleaned; blame/filehistory only
	URL     string // clone only, verbatim
	Help    bool
	Version bool
}

// UsageError is returned for every invalid command line.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

// Usage is the grammar printed for --help and usage errors.
//
// Exit codes: on Windows the binary is a GUI-subsystem program, so cmd.exe and
// PowerShell do not wait for it and the code is visible only with
// `start /wait` or `Start-Process -Wait`.
const Usage = `Usage: consen-scribble [command] [args]
  (no arguments)            start normally (restore tabs)
  <folder>                  same as: browse <folder>
  browse [path]             open the repository (History)
  commit [path]             open the Commit tab with the message focused
  pull [path] | push [path] open the Pull / Push dialog
  merge [path]              open the Merge dialog
  rebase [path]             open the Rebase dialog
  stash [path]              open Manage stashes
  mergeconflicts [path]     open Resolve merge conflicts (alias: mergetool)
  blame <file>              open File history on the Blame tab
  filehistory <file>        open File history
  clone [url]               open the Clone dialog (destination folder: the current directory)
  init [path]               open the Create repository dialog for path
  -h | --help | help        print usage, exit 0
  --version                 print "Consen - Scribble <version> (<commit>)", exit 0
Exit codes: 0 for help, version and a normal run; 2 for a usage error. A command forwarded to a running window exits with the window toolkit's code (1 on Linux, 0 on Windows and macOS).
`

const cwdPrefix = "--cwd="

func isPSN(a string) bool { return strings.HasPrefix(a, "-psn_") }

// dropPSN removes -psn_* arguments before "--"; after it they are file names.
func dropPSN(args []string) []string {
	out := make([]string, 0, len(args))
	for i, a := range args {
		if a == "--" {
			return append(out, args[i:]...)
		}
		if !isPSN(a) {
			out = append(out, a)
		}
	}
	return out
}

// ForwardArgs prepares the arguments a second process forwards to the running
// instance: the internal --cwd=<cwd> first, then args without -psn_*. Empty
// args give an empty result (a bare second launch only raises the window).
func ForwardArgs(args []string, cwd string) []string {
	rest := dropPSN(args)
	if len(rest) == 0 {
		return []string{}
	}
	if strings.HasPrefix(rest[0], cwdPrefix) {
		return rest
	}
	return append([]string{cwdPrefix + cwd}, rest...)
}

// NormalizePath rejects or completes the Windows path forms that filepath
// cannot resolve against a cwd: a drive-relative path ("C:foo") is rejected and
// a root-relative path ("\\foo") gets the cwd's volume. goos is an input so the
// logic can be tested on any OS. Other GOOS values return p unchanged.
func NormalizePath(goos, cwd, p string) (string, error) {
	if goos != "windows" {
		return p, nil
	}
	isSep := func(c byte) bool { return c == '\\' || c == '/' }
	if len(p) >= 2 && p[1] == ':' && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') {
		if len(p) == 2 || !isSep(p[2]) {
			return "", usageErr("drive-relative path \"" + p + "\" is not supported")
		}
		return p, nil
	}
	if len(p) >= 1 && isSep(p[0]) && !(len(p) >= 2 && isSep(p[1])) {
		return winVolume(cwd) + p, nil
	}
	return p, nil
}

// winVolume returns the drive ("C:") or UNC share prefix of a Windows path.
func winVolume(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		return p[:2]
	}
	if len(p) >= 5 && (p[0] == '\\' || p[0] == '/') && (p[1] == '\\' || p[1] == '/') {
		n := 0
		for i := 2; i < len(p); i++ {
			if p[i] == '\\' || p[i] == '/' {
				n++
				if n == 2 {
					return p[:i]
				}
			}
		}
		return p
	}
	return ""
}

func resolve(cwd, p string) (string, error) {
	p, err := NormalizePath(runtime.GOOS, cwd, p)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	return filepath.Join(cwd, p), nil
}

var pathCommands = map[string]string{
	"browse": "browse", "commit": "commit", "pull": "pull", "push": "push",
	"merge": "merge", "rebase": "rebase", "stash": "stash",
	"mergeconflicts": "mergeconflicts", "mergetool": "mergeconflicts",
	"init": "init",
}

func usageErr(msg string) error { return &UsageError{Msg: msg} }

// Parse turns the arguments (without the program name) into an Invocation.
// cwd is the working directory for relative paths; isDir reports whether a
// path is an existing folder. Every error is a *UsageError.
func Parse(args []string, cwd string, isDir func(string) bool) (Invocation, error) {
	args = dropPSN(args)
	if len(args) > 0 && strings.HasPrefix(args[0], cwdPrefix) {
		c := args[0][len(cwdPrefix):]
		if c == "" || !filepath.IsAbs(c) {
			return Invocation{}, usageErr("invalid --cwd")
		}
		cwd = filepath.Clean(c)
		args = args[1:]
	}
	if len(args) == 0 {
		return Invocation{}, nil
	}

	// Split into positionals; options end at "--".
	var pos []string
	help, version := false, false
	for i, a := range args {
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			switch a {
			case "-h", "--help":
				help = true
			case "--version":
				version = true
			default:
				return Invocation{}, usageErr("unknown option \"" + a + "\"")
			}
			continue
		}
		pos = append(pos, a)
	}
	if help {
		return Invocation{Help: true}, nil
	}
	if version {
		return Invocation{Version: true}, nil
	}
	if len(pos) == 0 {
		// Only "--" (or options handled above): nothing to open.
		return Invocation{}, nil
	}

	word, rest := pos[0], pos[1:]
	switch word {
	case "help":
		return Invocation{Help: true}, nil
	case "blame", "filehistory":
		if len(rest) == 0 {
			return Invocation{}, usageErr(word + " needs a file")
		}
		if len(rest) > 1 {
			return Invocation{}, usageErr("too many arguments")
		}
		f, err := resolve(cwd, rest[0])
		if err != nil {
			return Invocation{}, err
		}
		return Invocation{Command: word, File: f, Dir: filepath.Dir(f)}, nil
	case "clone":
		if len(rest) > 1 {
			return Invocation{}, usageErr("too many arguments")
		}
		inv := Invocation{Command: "clone", Dir: filepath.Clean(cwd)}
		if len(rest) == 1 {
			inv.URL = rest[0]
		}
		return inv, nil
	}
	if cmd, ok := pathCommands[word]; ok {
		if len(rest) > 1 {
			return Invocation{}, usageErr("too many arguments")
		}
		dir := filepath.Clean(cwd)
		if len(rest) == 1 {
			d, err := resolve(cwd, rest[0])
			if err != nil {
				return Invocation{}, err
			}
			dir = d
		}
		return Invocation{Command: cmd, Dir: dir}, nil
	}
	// Not a command: a bare existing folder means browse.
	if d, err := resolve(cwd, word); err == nil && isDir != nil && isDir(d) {
		if len(rest) > 0 {
			return Invocation{}, usageErr("too many arguments")
		}
		return Invocation{Command: "browse", Dir: d}, nil
	}
	return Invocation{}, usageErr("unknown command \"" + word + "\"")
}
