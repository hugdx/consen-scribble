package scripts

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"consen-scribble/internal/settings"
)

// VarNames lists every placeholder, in display order. The frontend keeps the
// same list (scriptText.ts). UserInput is supplied by the caller; the others
// come from git.Runner.ScriptVars.
var VarNames = []string{"WorkingDir", "RepoName", "cHash", "cBranch", "cMessage", "cAuthor", "cAuthorEmail", "cTag", "cDefaultRemote", "cDefaultRemoteUrl", "sHash", "sHashes", "sMessage", "sAuthor", "sAuthorEmail", "sAuthorDate", "sBranch", "sRemoteBranch", "sTag", "UserInput"}

// Command is a program to start: Name and Args go to exec as they are. Display
// is the text shown in the command log.
type Command struct {
	Name    string
	Args    []string
	Display string
}

var errBatNeedsShell = errors.New(`run .bat and .cmd files with "Run through shell" enabled`)

// isBatch reports whether name ends in .bat or .cmd, ignoring case and the
// trailing dots and spaces that Windows drops.
func isBatch(name string) bool {
	name = strings.TrimRight(name, " .")
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".bat" || ext == ".cmd"
}

// BuildCommand turns a script and its variables into a process to start. It is
// pure, so Windows is tested on any OS.
//
// Without a shell, command and arguments are expanded and passed to the
// program as argv; values are never parsed. With a shell the command is the
// script text and each value is quoted (sh -c on Unix; powershell
// -EncodedCommand on Windows, so no command line parsing touches the text).
func BuildCommand(goos string, s settings.Script, vars map[string][]string, root string) (Command, error) {
	if s.Shell {
		if goos == "windows" {
			text := ExpandText(s.Command, vars, QuotePowerShell)
			u := utf16.Encode([]rune(text))
			raw := make([]byte, 0, 2*len(u))
			for _, c := range u {
				raw = append(raw, byte(c), byte(c>>8))
			}
			return Command{
				Name: "powershell.exe",
				Args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
					"-EncodedCommand", base64.StdEncoding.EncodeToString(raw)},
				Display: "powershell " + text,
			}, nil
		}
		text := ExpandText(s.Command, vars, QuotePOSIX)
		return Command{Name: "/bin/sh", Args: []string{"-c", text}, Display: "sh -c " + text}, nil
	}
	name := ExpandText(s.Command, vars, nil)
	if strings.TrimSpace(name) == "" {
		return Command{}, errors.New("command is required")
	}
	args, err := ExpandArgs(s.Arguments, vars)
	if err != nil {
		return Command{}, err
	}
	if goos == "windows" && isBatch(name) {
		return Command{}, errBatNeedsShell
	}
	if strings.ContainsAny(name, `/\`) && !filepath.IsAbs(name) && !strings.HasPrefix(name, "/") && !strings.HasPrefix(name, `\`) {
		name = filepath.Join(root, name)
	}
	return Command{Name: name, Args: args, Display: strings.Join(append([]string{name}, args...), " ")}, nil
}
