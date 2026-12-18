package terminal

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
)

// The helpers in this file feed CreateProcess and the pseudo console. They are
// pure and have no build tag, so they are tested on every OS.

// InvalidEnvError reports an environment entry that CreateProcess cannot take.
type InvalidEnvError struct{ Entry string }

func (e *InvalidEnvError) Error() string {
	return fmt.Sprintf("invalid environment entry %q", e.Entry)
}

// EnvBlock builds the UTF-16 environment block for CreateProcess: entries
// sorted case-insensitively by name, each NUL-terminated, and a final extra
// NUL. A nil env returns nil, which means "inherit the parent's environment".
// An entry needs a name and an '=' (a leading '=' belongs to the name, as in
// the per-drive "=C:=C:\dir" entries) and may not contain a NUL.
func EnvBlock(env []string) ([]uint16, error) {
	if env == nil {
		return nil, nil
	}
	type entry struct{ key, text string }
	entries := make([]entry, 0, len(env))
	for _, e := range env {
		if strings.IndexByte(e, 0) >= 0 {
			return nil, &InvalidEnvError{e}
		}
		skip := min(1, len(e))
		i := strings.IndexByte(e[skip:], '=')
		if i < 0 {
			return nil, &InvalidEnvError{e}
		}
		entries = append(entries, entry{strings.ToUpper(e[:skip+i]), e})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	block := make([]uint16, 0, 64)
	for _, e := range entries {
		block = append(block, utf16.Encode([]rune(e.text))...)
		block = append(block, 0)
	}
	if len(entries) == 0 {
		block = append(block, 0)
	}
	return append(block, 0), nil
}

// ConsoleCoord returns the clamped size as the int16 pair a COORD holds.
func ConsoleCoord(s Size) (cols, rows int16) {
	s = ClampSize(s)
	return int16(s.Cols), int16(s.Rows)
}

// ResolveShellPath makes a shell usable as CreateProcess's application name.
// A path with a directory part is returned as is. A bare name (for example
// "cmd.exe") is looked up with lookPath, falling back to
// %SystemRoot%\System32\cmd.exe (C:\Windows when systemRoot is empty).
func ResolveShellPath(shell string, lookPath func(string) (string, error), systemRoot string) string {
	if strings.ContainsAny(shell, `\/`) {
		return shell
	}
	if p, err := lookPath(shell); err == nil && p != "" {
		return p
	}
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	return strings.TrimRight(systemRoot, `\/`) + `\System32\cmd.exe`
}
