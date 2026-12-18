// Package cli parses the command line of the app binary. It is pure: it
// never touches the file system except through the isDir callback.
//
// Roadmap departure (accepted): the roadmap's backend/cmd entry point is
// replaced by this package plus main.go, because the GUI process must parse
// its own arguments to forward them to a running instance.
package cli

import (
	"path/filepath"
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
  --version                 print the version, exit 0
Exit codes: 0 for help, version and a normal run; 2 for a usage error. A command forwarded to a running window exits with the window toolkit's code (1 on Linux, 0 on Windows and macOS).
`

const cwdPrefix = "--cwd="

func isPSN(a string) bool { return strings.HasPrefix(a, "-psn_") }

func dropPSN(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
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
	return append([]string{cwdPrefix + cwd}, rest...)
}

func resolve(cwd, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(cwd, p)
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
		f := resolve(cwd, rest[0])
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
			dir = resolve(cwd, rest[0])
		}
		return Invocation{Command: cmd, Dir: dir}, nil
	}
	// Not a command: a bare existing folder means browse.
	if isDir != nil && isDir(resolve(cwd, word)) {
		if len(rest) > 0 {
			return Invocation{}, usageErr("too many arguments")
		}
		return Invocation{Command: "browse", Dir: resolve(cwd, word)}, nil
	}
	return Invocation{}, usageErr("unknown command \"" + word + "\"")
}
