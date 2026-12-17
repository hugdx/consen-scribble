package git

import (
	"strconv"
	"strings"
)

// ParsePatch parses `git diff`/`git show` unified output (generated with
// --no-color, default prefixes a/ b/) into per-file diffs. CRLF is tolerated:
// a trailing '\r' is stripped from every line.
func ParsePatch(raw string) []FileDiff {
	var files []FileDiff
	var cur *FileDiff
	var hunk *DiffHunk
	var rawStart int
	oldNo, newNo := 0, 0

	lines := strings.SplitAfter(raw, "\n")
	offset := 0
	flush := func(end int) {
		if cur == nil {
			return
		}
		if hunk != nil {
			cur.Hunks = append(cur.Hunks, *hunk)
			hunk = nil
		}
		cur.Raw = raw[rawStart:end]
		files = append(files, *cur)
		cur = nil
	}

	for _, full := range lines {
		if full == "" { // SplitAfter yields a trailing "" when raw ends with "\n"
			continue
		}
		start := offset
		offset += len(full)
		line := strings.TrimRight(full, "\n")
		line = strings.TrimSuffix(line, "\r")

		if strings.HasPrefix(line, "diff --git ") {
			flush(start)
			rawStart = start
			a, b := splitDiffGitPaths(line[len("diff --git "):])
			cur = &FileDiff{Path: b, OldPath: a, State: StateModified, Hunks: []DiffHunk{}}
			continue
		}
		if cur == nil {
			continue
		}
		if hunk == nil || !isHunkBodyLine(line) {
			switch {
			case strings.HasPrefix(line, "@@ "):
				if hunk != nil {
					cur.Hunks = append(cur.Hunks, *hunk)
				}
				hunk = parseHunkHeader(line)
				oldNo, newNo = hunk.OldStart, hunk.NewStart
				continue
			case strings.HasPrefix(line, "new file mode"):
				cur.State = StateAdded
			case strings.HasPrefix(line, "deleted file mode"):
				cur.State = StateDeleted
			case strings.HasPrefix(line, "rename from "):
				cur.State, cur.OldPath = StateRenamed, line[len("rename from "):]
			case strings.HasPrefix(line, "rename to "):
				cur.Path = line[len("rename to "):]
			case strings.HasPrefix(line, "copy from "):
				cur.State, cur.OldPath = StateCopied, line[len("copy from "):]
			case strings.HasPrefix(line, "copy to "):
				cur.Path = line[len("copy to "):]
			case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
				cur.Binary = true
			case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
				p := unquote(line[4:])
				if p != "/dev/null" {
					p = stripPrefix(p)
					if line[0] == '-' {
						cur.OldPath = p
					} else {
						cur.Path = p
					}
				}
			}
			continue
		}
		// hunk body
		if line == "" { // some tools drop the leading space of empty context lines
			line = " "
		}
		switch line[0] {
		case ' ':
			hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineContext, OldLine: oldNo, NewLine: newNo, Text: line[1:]})
			oldNo++
			newNo++
		case '+':
			hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineAdd, NewLine: newNo, Text: line[1:]})
			newNo++
		case '-':
			hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineDelete, OldLine: oldNo, Text: line[1:]})
			oldNo++
		case '\\':
			hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineNoEOL, Text: line})
		}
	}
	flush(len(raw))
	if files == nil {
		files = []FileDiff{}
	}
	return files
}

// isHunkBodyLine reports whether line belongs inside a hunk body.
func isHunkBodyLine(line string) bool {
	if line == "" {
		return true
	}
	switch line[0] {
	case ' ', '+', '-', '\\':
		// "--- a/x" / "+++ b/x" only appear before the first hunk, so inside a
		// hunk they are genuine content lines.
		return true
	}
	return false
}

func parseHunkHeader(line string) *DiffHunk {
	h := &DiffHunk{Header: line, Lines: []DiffLine{}}
	// @@ -a[,b] +c[,d] @@ ...
	parts := strings.SplitN(line, " ", 4)
	if len(parts) >= 3 {
		h.OldStart, h.OldLines = parseRange(strings.TrimPrefix(parts[1], "-"))
		h.NewStart, h.NewLines = parseRange(strings.TrimPrefix(parts[2], "+"))
	}
	return h
}

func parseRange(s string) (int, int) {
	start, count, found := strings.Cut(s, ",")
	a, _ := strconv.Atoi(start)
	if !found {
		return a, 1
	}
	b, _ := strconv.Atoi(count)
	return a, b
}

// splitDiffGitPaths splits "a/x b/y" (possibly quoted) into x, y.
func splitDiffGitPaths(s string) (string, string) {
	if strings.HasPrefix(s, "\"") {
		if end := closingQuote(s); end > 0 {
			a := unquote(s[:end+1])
			return stripPrefix(a), stripPrefix(unquote(strings.TrimSpace(s[end+1:])))
		}
	}
	// Unquoted: paths are identical for non-renames, so split in the middle
	// at " b/". For renames the real names come from "rename from/to".
	if i := strings.Index(s, " b/"); i >= 0 {
		return stripPrefix(s[:i]), stripPrefix(unquote(s[i+1:]))
	}
	return s, s
}

func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			return i
		}
	}
	return -1
}

func stripPrefix(p string) string {
	if len(p) > 2 && (p[:2] == "a/" || p[:2] == "b/") {
		return p[2:]
	}
	return p
}

// unquote handles git's C-style quoted paths ("a\tb", octal escapes).
func unquote(s string) string {
	s = strings.TrimSuffix(s, "\t") // "+++ b/x\t" may carry a trailing tab
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s[1 : len(s)-1]
}
