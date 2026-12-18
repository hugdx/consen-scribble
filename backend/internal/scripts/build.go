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
// passes the values of the variables the script names there, never inside the
// script text. It is empty without a shell.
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
// program as argv: BuildCommand itself never parses a value, and sets no
// environment variables. A program that parses an argument as code (sh -c,
// cmd /c, powershell -Command, python -c, eval...) still evaluates it; such
// scripts must use "Run through shell". With a shell the command is the
// script text, run as it is (sh -c on Unix; powershell -EncodedCommand on
// Windows), and {placeholders} in it are refused: the values travel in
// CONSEN_* environment variables (see env.go for the contract and its limits).
//
// BuildCommand never starts a process: for Windows shell mode it assumes
// Windows PowerShell 5.1. BuildCommandWith takes the PowerShell host found by
// HostFor.
func BuildCommand(goos string, s settings.Script, vars map[string][]string, root string) (Command, error) {
	return BuildCommandWith(goos, s, vars, root, PSHost{})
}

// BuildCommandWith is BuildCommand for a given PowerShell host (Windows shell mode).
func BuildCommandWith(goos string, s settings.Script, vars map[string][]string, root string, ps PSHost) (Command, error) {
	if s.Shell {
		if err := shellPlaceholderError(s.Name, s.Command); err != nil {
			return Command{}, err
		}
		env, err := scriptEnv(s.Name, vars, s.Command)
		if err != nil {
			return Command{}, err
		}
		text := s.Command
		if goos != "windows" {
			return Command{Name: "/bin/sh", Args: []string{"-c", text}, Display: "sh -c " + text, Env: env}, nil
		}
		host, version := ps.Name, ps.Version
		if host == "" {
			host = "powershell.exe"
		}
		lower := strings.ToLower(text)
		for _, n := range VarNames {
			if !mentions(lower, n) {
				continue // fail safe: a longer name (CONSEN_SHASH_1) also matches
			}
			for _, v := range vars[n] {
				switch PSCheckValue(version, v) {
				case PSBatchMeta:
					return Command{}, fmt.Errorf("script \"%s\": %s contains a character (& | < > ^ %% !) that Windows batch files can execute; it cannot be passed in shell mode", s.Name, envName(n))
				case PSQuoteOrBackslash:
					return Command{}, fmt.Errorf("script \"%s\": %s contains a double quote or a trailing backslash, which Windows PowerShell 5.1 cannot pass safely; install PowerShell 7.3+", s.Name, envName(n))
				}
			}
		}
		run := text
		if nativeArgsStandard(version) {
			run = "$PSNativeCommandArgumentPassing = 'Standard'; " + text
		}
		u := utf16.Encode([]rune(run))
		raw := make([]byte, 0, 2*len(u))
		for _, c := range u {
			raw = append(raw, byte(c), byte(c>>8))
		}
		return Command{
			Name: host,
			Args: []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
				"-EncodedCommand", base64.StdEncoding.EncodeToString(raw)},
			Display: "powershell " + text,
			Env:     env,
		}, nil
	}
	name := ExpandText(s.Command, vars)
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
