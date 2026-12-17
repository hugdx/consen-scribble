package scripts

import (
	"encoding/base64"
	"errors"
	"fmt"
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
//
// Env holds extra environment entries ("NAME=value") for the child: shell mode
// passes variable values there, never inside the script text.
type Command struct {
	Name    string
	Args    []string
	Display string
	Env     []string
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
// script text (sh -c on Unix; powershell -EncodedCommand on Windows) in which
// each placeholder is rewritten to an environment variable reference (see
// shell.go), so a value is data in every quoting context.
func BuildCommand(goos string, s settings.Script, vars map[string][]string, root string) (Command, error) {
	if s.Shell {
		text, used, err := RewriteShell(goos, s.Command)
		if err != nil {
			return Command{}, fmt.Errorf("script \"%s\": %w", s.Name, err)
		}
		var env []string
		for _, n := range used {
			v := strings.Join(vars[n], " ")
			if strings.ContainsRune(v, 0) {
				return Command{}, errNUL(s.Name)
			}
			env = append(env, envName(n)+"="+v)
		}
		if goos == "windows" {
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
				Env:     env,
			}, nil
		}
		return Command{Name: "/bin/sh", Args: []string{"-c", text}, Display: "sh -c " + text, Env: env}, nil
	}
	name := ExpandText(s.Command, vars, nil)
	if strings.TrimSpace(name) == "" {
		return Command{}, errors.New("command is required")
	}
	args, err := ExpandArgs(s.Arguments, vars)
	if err != nil {
		return Command{}, err
	}
	for _, w := range append([]string{name}, args...) {
		if strings.ContainsRune(w, 0) {
			return Command{}, errNUL(s.Name)
		}
	}
	// Bare name or path is decided by the template: a value must not turn a
	// program name into a path (deploy-{cBranch} with branch x/evil).
	isPath := strings.ContainsAny(s.Command, `/\`)
	if !isPath && strings.ContainsAny(name, `/\`) {
		return Command{}, fmt.Errorf("script \"%s\": a variable value in the command contains a path separator", s.Name)
	}
	if goos == "windows" && isBatch(name) {
		return Command{}, errBatNeedsShell
	}
	if isPath && !filepath.IsAbs(name) && !strings.HasPrefix(name, "/") && !strings.HasPrefix(name, `\`) {
		name = filepath.Join(root, name)
	}
	return Command{Name: name, Args: args, Display: strings.Join(append([]string{name}, args...), " ")}, nil
}

func errNUL(name string) error {
	return fmt.Errorf("script \"%s\": a variable value contains a NUL byte", name)
}
