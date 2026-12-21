package main

import (
	"errors"
	"fmt"
	"strings"

	"consen-scribble/internal/git"
)

// lineRef names line `line` of hunk `hunk` of a diff.
type lineRef struct{ hunk, line int }

var errNoEOLSplit = errors.New("Cannot use part of a change at the end of a file without a final newline; use the whole hunk instead")

// canSplit reports whether parts of d can be staged.
func canSplit(d *git.FileDiff) bool {
	return !d.Binary && !d.Combined && !d.Submodule && len(d.Hunks) > 0 && d.Raw != ""
}

// swapSide changes the a/ or b/ prefix of a "--- " or "+++ " path.
func swapSide(path, from, to string) string {
	if s, ok := strings.CutPrefix(path, from+"/"); ok {
		return to + "/" + s
	}
	if s, ok := strings.CutPrefix(path, `"`+from+"/"); ok {
		return `"` + to + "/" + s
	}
	return path
}

// linePatch is the patch of the selected lines only; "" when no changed line
// is selected. reverse is for patches applied with -R. It is the Go version of
// buildLinePatch in frontend/src/features/worktree/hunkPatch.ts. Lines come
// from d.Raw, which still has the carriage returns.
func linePatch(d *git.FileDiff, selected map[lineRef]bool, reverse bool) (string, error) {
	raw := strings.Split(d.Raw, "\n")
	var starts []int
	for i, l := range raw {
		if strings.HasPrefix(l, "@@") {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 || len(starts) != len(d.Hunks) {
		return "", errors.New("hunks do not match the patch")
	}
	var adds, dels, selAdds, selDels int
	for hi, h := range d.Hunks {
		for li, l := range h.Lines {
			n := 0
			if selected[lineRef{hi, li}] {
				n = 1
			}
			switch l.Kind {
			case git.LineAdd:
				adds, selAdds = adds+1, selAdds+n
			case git.LineDelete:
				dels, selDels = dels+1, selDels+n
			}
		}
	}
	if selAdds+selDels == 0 {
		return "", nil
	}

	var out []string
	shift := 0
	for hi, h := range d.Hunks {
		body, oc, nc, changed, err := hunkBody(raw[starts[hi]+1:], h, func(li int) bool { return selected[lineRef{hi, li}] }, reverse)
		if err != nil {
			return "", err
		}
		if !changed {
			continue
		}
		start := func(n, count, orig int) int {
			if count == 0 {
				return orig
			}
			return max(n, 1)
		}
		var oldStart, newStart int
		if reverse {
			newStart = h.NewStart
			if nc > 0 {
				newStart = max(newStart, 1)
			}
			oldStart = start(h.NewStart+shift, oc, h.OldStart)
			shift += oc - nc
		} else {
			oldStart = start(h.OldStart, oc, h.OldStart)
			newStart = start(h.OldStart+shift, nc, h.NewStart)
			shift += nc - oc
		}
		out = append(out, fmt.Sprintf("@@ -%d,%d +%d,%d @@", oldStart, oc, newStart, nc))
		out = append(out, body...)
	}
	header := partialHeader(raw[:starts[0]], reverse, selAdds < adds, selDels < dels)
	return strings.Join(append(header, out...), "\n") + "\n", nil
}

// hunkBody filters one hunk; raw starts at its first body line. oldN and newN
// are the line counts of both sides.
func hunkBody(raw []string, h git.DiffHunk, selected func(int) bool, reverse bool) (body []string, oldN, newN int, changed bool, err error) {
	const (
		dropped = iota
		context
		added
		deleted
	)
	prev := context
	oldEnded, newEnded := false, false // a kept "\ No newline" marker ends a side
	emit := func(line string, kind int) {
		if kind != added && oldEnded || kind != deleted && newEnded {
			err = errNoEOLSplit
		}
		body, prev = append(body, line), kind
		if kind != added {
			oldN++
		}
		if kind != deleted {
			newN++
		}
	}
	for li, l := range h.Lines {
		if li >= len(raw) {
			return nil, 0, 0, false, errors.New("hunks do not match the patch")
		}
		line := raw[li]
		switch {
		case l.Kind == git.LineNoEOL:
			if prev == dropped {
				continue
			}
			oldEnded = oldEnded || prev != added
			newEnded = newEnded || prev != deleted
			body = append(body, line)
		case l.Kind == git.LineContext:
			emit(line, context)
		case selected(li):
			changed = true
			if l.Kind == git.LineAdd {
				emit(line, added)
			} else {
				emit(line, deleted)
			}
		case (l.Kind == git.LineAdd) == reverse: // stays in the file as context
			emit(" "+line[1:], context)
		default:
			prev = dropped
		}
	}
	if !changed {
		return nil, 0, 0, false, nil
	}
	return body, oldN, newN, true, err
}

// partialHeader turns the creation or deletion of a file into a change when
// only part of it is selected.
func partialHeader(header []string, reverse, someAdds, someDels bool) []string {
	find := func(prefix string) string {
		for _, l := range header {
			if strings.HasPrefix(l, prefix) {
				return l
			}
		}
		return ""
	}
	var mode, null, with string
	switch {
	case reverse && someAdds && find("new file mode") != "":
		mode, null, with = "new file mode", "--- /dev/null", "--- "+swapSide(strings.TrimPrefix(find("+++ "), "+++ "), "b", "a")
	case !reverse && someDels && find("deleted file mode") != "":
		mode, null, with = "deleted file mode", "+++ /dev/null", "+++ "+swapSide(strings.TrimPrefix(find("--- "), "--- "), "a", "b")
	default:
		return append([]string(nil), header...)
	}
	var out []string
	for _, l := range header {
		if strings.HasPrefix(l, mode) || strings.HasPrefix(l, "index ") {
			continue
		}
		if l == null {
			l = with
		}
		out = append(out, l)
	}
	return out
}
