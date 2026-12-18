package editor

import (
	"os"
	"path/filepath"
	"strings"
)

const scissors = "# ------------------------ >8 ------------------------"

// LastDone returns the last command of <gitDir>/rebase-merge/done ("" when
// absent): "reword <h> ..." -> ("reword", h, ""); "fixup -C <h> # x" ->
// ("fixup", h, "-C"); "exec make" -> ("exec", "", "make").
func LastDone(gitDir string) (action, hash, arg string) {
	b, err := os.ReadFile(filepath.Join(gitDir, "rebase-merge", "done"))
	if err != nil {
		return "", "", ""
	}
	last := ""
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			last = strings.TrimSpace(l)
		}
	}
	fields := strings.Fields(last)
	if len(fields) == 0 {
		return "", "", ""
	}
	action = fields[0]
	if action == "exec" || action == "x" {
		return action, "", strings.TrimSpace(strings.TrimPrefix(last, fields[0]))
	}
	rest := fields[1:]
	if len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
		arg, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		hash = rest[0]
	}
	return action, hash, arg
}

// SplitComments separates git's comment lines (starting with '#') and
// everything from the scissors line on from the message. The message has
// CRLF normalised to LF, runs of blank lines collapsed (as git's cleanup
// does) and leading and trailing blank lines trimmed.
func SplitComments(text string) (message, comments string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var msg, com []string
	inScissors := false
	for _, l := range strings.Split(text, "\n") {
		switch {
		case inScissors || l == scissors:
			inScissors = true
			com = append(com, l)
		case strings.HasPrefix(l, "#"):
			com = append(com, l)
		default:
			msg = append(msg, l)
		}
	}
	var out []string
	for _, l := range msg {
		blank := strings.TrimSpace(l) == ""
		if blank && (len(out) == 0 || strings.TrimSpace(out[len(out)-1]) == "") {
			continue
		}
		out = append(out, l)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	for len(com) > 0 && com[len(com)-1] == "" {
		com = com[:len(com)-1]
	}
	return strings.Join(out, "\n"), strings.Join(com, "\n")
}
