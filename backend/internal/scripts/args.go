package scripts

import (
	"errors"
	"regexp"
	"strings"
)

var errUnterminated = errors.New("unterminated quote in arguments")

// token is one word of an arguments string. quoted is true when any part of it
// was written inside quotes, so "{sHashes}" stays one element.
type token struct {
	text   string
	quoted bool
}

// tokenize splits s by the rules of SplitArgs: whitespace separates; '…' is
// literal; inside "…" only \" and \\ are escapes; a backslash elsewhere is
// literal (C:\x works); adjacent quoted and unquoted parts join.
func tokenize(s string) ([]token, error) {
	var out []token
	var cur strings.Builder
	in, quoted := false, false
	flush := func() {
		if in {
			out = append(out, token{cur.String(), quoted})
		}
		cur.Reset()
		in, quoted = false, false
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		case c == '\'':
			j := i + 1
			for j < len(rs) && rs[j] != '\'' {
				j++
			}
			if j == len(rs) {
				return nil, errUnterminated
			}
			cur.WriteString(string(rs[i+1 : j]))
			in, quoted = true, true
			i = j
		case c == '"':
			j := i + 1
			closed := false
			for j < len(rs) {
				if rs[j] == '\\' && j+1 < len(rs) && (rs[j+1] == '"' || rs[j+1] == '\\') {
					cur.WriteRune(rs[j+1])
					j += 2
					continue
				}
				if rs[j] == '"' {
					closed = true
					break
				}
				cur.WriteRune(rs[j])
				j++
			}
			if !closed {
				return nil, errUnterminated
			}
			in, quoted = true, true
			i = j
		default:
			cur.WriteRune(c)
			in = true
		}
	}
	flush()
	return out, nil
}

// SplitArgs splits an arguments string into words. It never returns nil.
func SplitArgs(s string) ([]string, error) {
	toks, err := tokenize(s)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.text
	}
	return out, nil
}

var placeholder = regexp.MustCompile(`\{([A-Za-z]+)\}`)

var knownVar = func() map[string]bool {
	m := make(map[string]bool, len(VarNames))
	for _, n := range VarNames {
		m[n] = true
	}
	return m
}()

// ExpandArgs splits s into words and fills in the variables. A word that is
// unquoted and exactly {X} (X known) becomes one element per value of X (none
// for zero values). In any other word each placeholder is replaced by its
// values joined with a space, and the word stays one element. Values are never
// parsed or scanned again, so they need no escaping. An unknown {…} stays.
func ExpandArgs(s string, vars map[string][]string) ([]string, error) {
	toks, err := tokenize(s)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, t := range toks {
		if !t.quoted {
			if m := placeholder.FindStringSubmatch(t.text); m != nil && m[0] == t.text && knownVar[m[1]] {
				out = append(out, vars[m[1]]...)
				continue
			}
		}
		out = append(out, ExpandText(t.text, vars, nil))
	}
	return out, nil
}

// ExpandText replaces each {Name} of a known variable in one left-to-right
// pass; replacement text is never scanned again, so a commit subject such as
// "{cHash}" stays as it is. With quote == nil the values are joined with a
// space; otherwise each is passed through quote first (zero values give one
// quoted empty string). An unknown {…} stays literal.
func ExpandText(s string, vars map[string][]string, quote func(string) string) string {
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		if !knownVar[name] {
			return m
		}
		values := vars[name]
		if quote == nil {
			return strings.Join(values, " ")
		}
		if len(values) == 0 {
			return quote("")
		}
		q := make([]string, len(values))
		for i, v := range values {
			q[i] = quote(v)
		}
		return strings.Join(q, " ")
	})
}
