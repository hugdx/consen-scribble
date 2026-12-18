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
	nParents := 1 // 1 for plain diffs, n for combined diffs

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
		if rest, ok := cutCombinedHeader(line); ok {
			flush(start)
			rawStart = start
			cur = &FileDiff{Path: unquote(rest), OldPath: unquote(rest), State: StateModified, Hunks: []DiffHunk{}, Combined: true}
			nParents = 1
			continue
		}
		if strings.HasPrefix(line, "Submodule ") {
			// --submodule=log block: only recognised outside a hunk body (a body
			// line always starts with ' ', '+', '-' or '\\').
			if path, state, ok := parseSubmoduleLine(line[len("Submodule "):]); ok {
				if cur == nil || !cur.Submodule || cur.Path != path {
					flush(start)
					rawStart = start
					cur = &FileDiff{Path: path, OldPath: path, State: state, Submodule: true, Hunks: []DiffHunk{}}
				} else if state != StateModified {
					cur.State = state // "contains modified content" comes first, "(new submodule)" later
				}
				cur.Hunks = append(cur.Hunks, DiffHunk{Header: line, Lines: []DiffLine{}})
				continue
			}
		}
		if cur != nil && cur.Submodule && strings.HasPrefix(line, "  ") && len(cur.Hunks) > 0 {
			h := &cur.Hunks[len(cur.Hunks)-1]
			h.Lines = append(h.Lines, DiffLine{Kind: LineContext, Text: line[2:]})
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
				nParents = 1
				continue
			case cur.Combined && strings.HasPrefix(line, "@@@"):
				if hunk != nil {
					cur.Hunks = append(cur.Hunks, *hunk)
				}
				hunk, nParents = parseCombinedHunkHeader(line)
				newNo = hunk.NewStart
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
		if cur.Combined && line[0] != '\\' {
			if len(line) < nParents {
				line += strings.Repeat(" ", nParents-len(line))
			}
			prefix, text := line[:nParents], line[nParents:]
			switch {
			case strings.Contains(prefix, "+"):
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineAdd, NewLine: newNo, Text: text, Prefix: prefix})
				newNo++
			case strings.Contains(prefix, "-"):
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineDelete, Text: text, Prefix: prefix})
			default:
				hunk.Lines = append(hunk.Lines, DiffLine{Kind: LineContext, NewLine: newNo, Text: text, Prefix: prefix})
				newNo++
			}
			continue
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

// parseSubmoduleLine parses what follows "Submodule " in --submodule=log output:
// "<path> <a>..<b>:", "<path> <a>...<b> (<note>)[:]", or
// "<path> contains modified|untracked content". The path is the text before the
// last range token or the "contains" suffix.
func parseSubmoduleLine(rest string) (path string, state FileState, ok bool) {
	state = StateModified
	for _, suf := range []string{" contains modified content", " contains untracked content"} {
		if strings.HasSuffix(rest, suf) {
			if p := strings.TrimSuffix(rest, suf); p != "" {
				return p, state, true
			}
			return "", state, false
		}
	}
	rest = strings.TrimSuffix(rest, ":")
	if strings.HasSuffix(rest, ")") {
		if i := strings.LastIndex(rest, " ("); i >= 0 {
			switch rest[i+2 : len(rest)-1] {
			case "new submodule":
				state = StateAdded
			case "submodule deleted":
				state = StateDeleted
			}
			rest = rest[:i]
		}
	}
	i := strings.LastIndex(rest, " ")
	if i <= 0 || !isRangeToken(rest[i+1:]) {
		return "", state, false
	}
	return rest[:i], state, true
}

// isRangeToken reports whether s is "<hex>..<hex>" or "<hex>...<hex>".
func isRangeToken(s string) bool {
	a, b, ok := strings.Cut(s, "..")
	if !ok {
		return false
	}
	b = strings.TrimPrefix(b, ".")
	isHex := func(x string) bool {
		if x == "" {
			return false
		}
		for _, c := range x {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
		return true
	}
	return isHex(a) && isHex(b)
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

// cutCombinedHeader recognizes "diff --cc <path>" / "diff --combined <path>".
func cutCombinedHeader(line string) (string, bool) {
	for _, p := range []string{"diff --cc ", "diff --combined "} {
		if strings.HasPrefix(line, p) {
			return line[len(p):], true
		}
	}
	return "", false
}

// parseCombinedHunkHeader parses "@@@ -a,b -a,b +c,d @@@ ctx" (n parents have
// n+1 leading '@'). Old range comes from the first parent.
func parseCombinedHunkHeader(line string) (*DiffHunk, int) {
	h := &DiffHunk{Header: line, Lines: []DiffLine{}}
	n := 0
	for n < len(line) && line[n] == '@' {
		n++
	}
	n-- // n parents
	if n < 1 {
		n = 1
	}
	for _, f := range strings.Fields(line) {
		switch {
		case strings.HasPrefix(f, "-") && h.OldStart == 0 && h.OldLines == 0:
			h.OldStart, h.OldLines = parseRange(f[1:])
		case strings.HasPrefix(f, "+"):
			h.NewStart, h.NewLines = parseRange(f[1:])
		}
		if strings.HasPrefix(f, "+") {
			break
		}
	}
	return h, n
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
