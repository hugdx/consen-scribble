package scripts

import (
	"fmt"
	"slices"
	"strings"

	"consen-scribble/internal/settings"
)

// Validate returns the first problem of the list. The frontend mirrors these
// messages (scriptText.ts).
func Validate(list []settings.Script) error {
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, s := range list {
		if s.ID == "" {
			return fmt.Errorf("script id is required")
		}
		if ids[s.ID] {
			return fmt.Errorf("two scripts have the id %q", s.ID)
		}
		ids[s.ID] = true
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return fmt.Errorf("script name is required")
		}
		key := strings.ToLower(name)
		if names[key] {
			return fmt.Errorf("two scripts are named %q", s.Name)
		}
		names[key] = true
		if strings.TrimSpace(s.Command) == "" {
			return fmt.Errorf("script %q: command is required", s.Name)
		}
		if s.Mode != "progress" && s.Mode != "background" {
			return fmt.Errorf("script %q: unknown run mode %q", s.Name, s.Mode)
		}
		if s.Event != "" && !slices.Contains(Events, s.Event) {
			return fmt.Errorf("script %q: unknown event %q", s.Name, s.Event)
		}
		if s.Event != "" && (strings.Contains(s.Command, "{UserInput}") || strings.Contains(s.Arguments, "{UserInput}") ||
			s.Shell && strings.Contains(strings.ToLower(s.Command), "consen_userinput")) {
			return fmt.Errorf("script %q: scripts run on an event cannot use {UserInput}", s.Name)
		}
		if s.Shell {
			if err := shellPlaceholderError(s.Name, s.Command); err != nil {
				return err
			}
		} else {
			args, err := SplitArgs(s.Arguments)
			if err != nil {
				return fmt.Errorf("script %q: %w", s.Name, err)
			}
			if err := interpreterError(s.Name, s.Command, args); err != nil {
				return err
			}
		}
	}
	return nil
}

// interpreterError refuses a {placeholder} in the argument that a shell parses
// as code (sh -c, powershell -Command, cmd /c), because without "Run through
// shell" the value would be evaluated there. It is a partial guard: it sees
// only the program named in the template, not wrappers (env sh -c) or other
// interpreters (python -c); the help text covers those. args are the split
// arguments template. The frontend mirrors this (scriptText.ts).
func interpreterError(scriptName, command string, args []string) error {
	cmd := strings.ToLower(command)
	if i := strings.LastIndexAny(cmd, `/\`); i >= 0 {
		cmd = cmd[i+1:]
	}
	cmd = strings.TrimSuffix(cmd, ".exe")
	var from int // first index of the arguments that are code
	var one bool // only that one argument, not all after it
	for i, a := range args {
		a = strings.ToLower(a)
		switch cmd {
		case "sh", "bash", "dash", "zsh", "ksh":
			if a != "-c" {
				continue
			}
			one = true
		case "powershell", "pwsh":
			if a != "-c" && a != "-command" {
				continue
			}
			one = true
		case "cmd":
			if a != "/c" && a != "/k" {
				continue
			}
		default:
			return nil
		}
		from = i + 1
		for j := from; j < len(args); j++ {
			if m := placeholder.FindAllStringSubmatch(args[j], -1); m != nil {
				for _, x := range m {
					if knownVar[x[1]] {
						return fmt.Errorf("script \"%s\": %s parses its argument as code; use Run through shell and $%s instead", scriptName, cmd, envName(x[1]))
					}
				}
			}
			if one {
				break
			}
		}
		return nil
	}
	return nil
}
