package scripts

import (
	"fmt"
	"strings"
)

// Shell mode never puts a value into shell code. Each placeholder in the
// script text becomes a reference to an environment variable (CONSEN_<NAME>)
// that carries the raw value, so sh and PowerShell expand it as data and never
// parse it, in whatever quoting context the placeholder was written. A
// placeholder where that is impossible (inside single quotes, after a
// backslash or backtick) is refused instead.

// envName is the environment variable that carries variable name.
func envName(name string) string {
	var b strings.Builder
	b.WriteString("CONSEN_")
	for _, r := range strings.ToUpper(name) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// placeholderAt reports a known {Name} placeholder starting at rs[i] and its length.
func placeholderAt(rs []rune, i int) (string, int, bool) {
	if i >= len(rs) || rs[i] != '{' {
		return "", 0, false
	}
	j := i + 1
	for j < len(rs) && (rs[j] >= 'a' && rs[j] <= 'z' || rs[j] >= 'A' && rs[j] <= 'Z') {
		j++
	}
	if j == i+1 || j >= len(rs) || rs[j] != '}' {
		return "", 0, false
	}
	name := string(rs[i+1 : j])
	if !knownVar[name] {
		return "", 0, false
	}
	return name, j + 1 - i, true
}

func errSingleQuoted(name string) error {
	return fmt.Errorf("{%s} inside single quotes is not substituted; write it outside quotes or inside double quotes", name)
}

func errEscaped(name, esc string) error {
	return fmt.Errorf("{%s} directly after %s is not substituted; write it outside quotes or inside double quotes", name, esc)
}

// usedSet remembers the variables a template uses, in first-use order.
type usedSet struct {
	names []string
	seen  map[string]bool
}

func (u *usedSet) add(n string) {
	if u.seen == nil {
		u.seen = map[string]bool{}
	}
	if !u.seen[n] {
		u.seen[n] = true
		u.names = append(u.names, n)
	}
}

// RewriteShell checks and rewrites a shell-mode script text for goos
// ("windows": PowerShell; otherwise sh). It returns the text with each
// placeholder replaced by an environment variable reference, and the names of
// the variables used.
func RewriteShell(goos, text string) (string, []string, error) {
	if goos == "windows" {
		return rewritePS(text)
	}
	return rewriteSh(text)
}

// CheckShellTemplate returns the refusal RewriteShell would give, if any.
func CheckShellTemplate(goos, text string) error {
	_, _, err := RewriteShell(goos, text)
	return err
}

// rewriteLine rewrites one line of a heredoc / here-string body whose
// placeholders are expanded (esc is its escape rune). quoted bodies refuse.
func rewriteLine(line string, esc rune, escName string, repl func(string) string, quoted bool, u *usedSet) (string, error) {
	rs := []rune(line)
	var out strings.Builder
	for i := 0; i < len(rs); {
		if name, n, ok := placeholderAt(rs, i); ok {
			if quoted {
				return "", errSingleQuoted(name)
			}
			u.add(name)
			out.WriteString(repl(name))
			i += n
			continue
		}
		if !quoted && rs[i] == esc && i+1 < len(rs) {
			if name, _, ok := placeholderAt(rs, i+1); ok {
				return "", errEscaped(name, escName)
			}
			out.WriteRune(rs[i])
			out.WriteRune(rs[i+1])
			i += 2
			continue
		}
		out.WriteRune(rs[i])
		i++
	}
	return out.String(), nil
}

func wordStart(rs []rune, i int) bool {
	return i == 0 || strings.ContainsRune(" \t\r\n;&|(", rs[i-1])
}

const (
	shPlain = iota
	shDQ
	shSQ
	shDSQ
	shBT
	shParen
)

type heredoc struct {
	delim         string
	quoted, strip bool
}

func rewriteSh(text string) (string, []string, error) {
	rs := []rune(text)
	var out strings.Builder
	var used usedSet
	stack := []int{shPlain}
	var pending []heredoc
	top := func() int { return stack[len(stack)-1] }
	push := func(m int) { stack = append(stack, m) }
	pop := func() {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
	}
	at := func(i int, r rune) bool { return i < len(rs) && rs[i] == r }
	dq := func(n string) string { return "${" + envName(n) + "}" }
	for i := 0; i < len(rs); {
		c := rs[i]
		m := top()
		if name, n, ok := placeholderAt(rs, i); ok {
			switch m {
			case shSQ, shDSQ:
				return "", nil, errSingleQuoted(name)
			case shDQ:
				out.WriteString(dq(name))
			default:
				out.WriteString(`"` + dq(name) + `"`)
			}
			used.add(name)
			i += n
			continue
		}
		switch {
		case m == shSQ:
			if c == '\'' {
				pop()
			}
			out.WriteRune(c)
			i++
		case m == shDSQ:
			if c == '\\' && i+1 < len(rs) {
				if _, _, ok := placeholderAt(rs, i+1); !ok {
					out.WriteRune(c)
					out.WriteRune(rs[i+1])
					i += 2
					continue
				}
			} else if c == '\'' {
				pop()
			}
			out.WriteRune(c)
			i++
		case c == '\\':
			if i+1 < len(rs) {
				if name, _, ok := placeholderAt(rs, i+1); ok {
					return "", nil, errEscaped(name, "a backslash")
				}
				out.WriteRune(c)
				out.WriteRune(rs[i+1])
				i += 2
			} else {
				out.WriteRune(c)
				i++
			}
		case c == '"':
			if m == shDQ {
				pop()
			} else {
				push(shDQ)
			}
			out.WriteRune(c)
			i++
		case c == '$' && at(i+1, '('):
			push(shParen)
			out.WriteString("$(")
			i += 2
		case c == '`':
			if m == shBT {
				pop()
			} else {
				push(shBT)
			}
			out.WriteRune(c)
			i++
		case m != shDQ && c == '\'':
			push(shSQ)
			out.WriteRune(c)
			i++
		case m != shDQ && c == '$' && at(i+1, '\''):
			push(shDSQ)
			out.WriteString("$'")
			i += 2
		case m == shParen && c == '(':
			push(shParen)
			out.WriteRune(c)
			i++
		case m == shParen && c == ')':
			pop()
			out.WriteRune(c)
			i++
		case m != shDQ && c == '#' && wordStart(rs, i):
			for i < len(rs) && rs[i] != '\n' {
				out.WriteRune(rs[i])
				i++
			}
		case m != shDQ && c == '<' && at(i+1, '<') && !at(i+2, '<'):
			j := i + 2
			h := heredoc{}
			if at(j, '-') {
				h.strip = true
				j++
			}
			for at(j, ' ') || at(j, '\t') {
				j++
			}
			var d strings.Builder
			for j < len(rs) && !strings.ContainsRune(" \t\r\n;&|<>()", rs[j]) {
				switch q := rs[j]; q {
				case '\'', '"':
					h.quoted = true
					j++
					for j < len(rs) && rs[j] != q {
						d.WriteRune(rs[j])
						j++
					}
					j++
				case '\\':
					h.quoted = true
					j++
				default:
					d.WriteRune(q)
					j++
				}
			}
			if j > len(rs) {
				j = len(rs)
			}
			h.delim = d.String()
			pending = append(pending, h)
			out.WriteString(string(rs[i:j]))
			i = j
		case c == '\n' && m != shDQ && len(pending) > 0:
			out.WriteRune(c)
			i++
			for _, h := range pending {
				for i < len(rs) {
					j := i
					for j < len(rs) && rs[j] != '\n' {
						j++
					}
					line := string(rs[i:j])
					nl := ""
					if j < len(rs) {
						nl = "\n"
					}
					i = j + len(nl)
					cmp := strings.TrimSuffix(line, "\r")
					if h.strip {
						cmp = strings.TrimLeft(cmp, "\t")
					}
					if cmp == h.delim {
						out.WriteString(line + nl)
						break
					}
					s, err := rewriteLine(line, '\\', "a backslash", dq, h.quoted, &used)
					if err != nil {
						return "", nil, err
					}
					out.WriteString(s + nl)
				}
			}
			pending = nil
		default:
			out.WriteRune(c)
			i++
		}
	}
	return out.String(), used.names, nil
}

const (
	psPlain = iota
	psDQ
	psSQ
	psParen
)

func isPSSingle(r rune) bool { return strings.ContainsRune("'‘’‚‛", r) }
func isPSDouble(r rune) bool { return strings.ContainsRune("\"“”„", r) }

func rewritePS(text string) (string, []string, error) {
	rs := []rune(text)
	var out strings.Builder
	var used usedSet
	stack := []int{psPlain}
	top := func() int { return stack[len(stack)-1] }
	push := func(m int) { stack = append(stack, m) }
	pop := func() {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
	}
	at := func(i int, r rune) bool { return i < len(rs) && rs[i] == r }
	ref := func(n string) string { return "${env:" + envName(n) + "}" }
	for i := 0; i < len(rs); {
		c := rs[i]
		m := top()
		if name, n, ok := placeholderAt(rs, i); ok {
			if m == psSQ {
				return "", nil, errSingleQuoted(name)
			}
			used.add(name)
			out.WriteString(ref(name))
			i += n
			continue
		}
		switch {
		case m == psSQ:
			if isPSSingle(c) {
				pop()
			}
			out.WriteRune(c)
			i++
		case c == '`':
			if i+1 < len(rs) {
				if name, _, ok := placeholderAt(rs, i+1); ok {
					return "", nil, errEscaped(name, "a backtick")
				}
				out.WriteRune(c)
				out.WriteRune(rs[i+1])
				i += 2
			} else {
				out.WriteRune(c)
				i++
			}
		case m == psDQ && isPSDouble(c):
			pop()
			out.WriteRune(c)
			i++
		case m == psDQ && c == '$' && at(i+1, '('):
			push(psParen)
			out.WriteString("$(")
			i += 2
		case m != psDQ && isPSDouble(c):
			push(psDQ)
			out.WriteRune(c)
			i++
		case m != psDQ && isPSSingle(c):
			push(psSQ)
			out.WriteRune(c)
			i++
		case m == psParen && c == '(':
			push(psParen)
			out.WriteRune(c)
			i++
		case m == psParen && c == ')':
			pop()
			out.WriteRune(c)
			i++
		case m != psDQ && c == '<' && at(i+1, '#'):
			j := i + 2
			for j < len(rs) && !(rs[j] == '#' && at(j+1, '>')) {
				j++
			}
			j = min(j+2, len(rs))
			out.WriteString(string(rs[i:j]))
			i = j
		case m != psDQ && c == '#' && wordStart(rs, i):
			for i < len(rs) && rs[i] != '\n' {
				out.WriteRune(rs[i])
				i++
			}
		case m != psDQ && c == '@' && (at(i+1, '"') || at(i+1, '\'')) && hereStringStart(rs, i+2):
			q := rs[i+1]
			j := i + 2
			for j < len(rs) && rs[j] != '\n' {
				j++
			}
			j = min(j+1, len(rs))
			out.WriteString(string(rs[i:j]))
			i = j
			for i < len(rs) {
				e := i
				for e < len(rs) && rs[e] != '\n' {
					e++
				}
				line := string(rs[i:e])
				nl := ""
				if e < len(rs) {
					nl = "\n"
				}
				i = e + len(nl)
				if strings.HasPrefix(line, string(q)+"@") {
					out.WriteString(line + nl)
					break
				}
				s, err := rewriteLine(line, '`', "a backtick", ref, q == '\'', &used)
				if err != nil {
					return "", nil, err
				}
				out.WriteString(s + nl)
			}
		default:
			out.WriteRune(c)
			i++
		}
	}
	return out.String(), used.names, nil
}

// hereStringStart reports whether only blanks follow up to a newline.
func hereStringStart(rs []rune, i int) bool {
	for ; i < len(rs); i++ {
		switch rs[i] {
		case ' ', '\t', '\r':
		case '\n':
			return true
		default:
			return false
		}
	}
	return false
}
