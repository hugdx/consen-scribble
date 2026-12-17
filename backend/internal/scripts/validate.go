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
			if _, err := SplitArgs(s.Arguments); err != nil {
				return fmt.Errorf("script %q: %w", s.Name, err)
			}
		}
	}
	return nil
}
