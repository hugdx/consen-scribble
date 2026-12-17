package scripts

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Shell mode never puts a value into shell code. Each placeholder in the
// script text becomes a reference to an environment variable (CONSEN_<NAME>)
// that carries the raw value, so the shell expands it as data. A plain
// expansion ("${VAR}") is never parsed again: not as code, not as words, not
// as globs. `[ … -eq … ]` and `test` comparisons are safe too. It is NOT safe
// wherever the shell evaluates the expanded text itself. These are refused:
//   - a placeholder inside single quotes, after a backslash or backtick;
//   - inside $(( )), (( )), $[ ], [[ ]] or a ${…} operand (bash evaluates
//     variables there as arithmetic, so a[$(cmd)] runs cmd);
//   - on an unquoted heredoc line that also has $(, $[, ${ or a backtick;
//   - directly inside an array subscript (a[{X}]=1, x=( [{X}]=1 ));
//   - inside a case statement nested in $(…) (the scanner cannot follow it).
// These bash features take a variable NAME or do arithmetic on the value and
// cannot be detected, so a value must never be passed to them: test -v /
// [ -v ], printf -v, read, declare -n / -i, local -i, eval, let, trap, source,
// and the like. The script author is responsible for that.
//
// A multi-value placeholder (such as {sHashes}) is one word per value only
// when it is a whole word of the script; as part of a larger word (B={sBranch},
// --x={sBranch}) it is one word holding the values joined with a space.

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

func errEval(name string) error {
	return fmt.Errorf("{%s} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode", name)
}

// wholeWord reports whether the placeholder rs[i:i+n] is a whole word of the
// script: delimited before and after by a blank or one of the separators.
func wholeWord(rs []rune, i, n int, before, after string) bool {
	if i > 0 && !strings.ContainsRune(before, rs[i-1]) {
		return false
	}
	return i+n >= len(rs) || strings.ContainsRune(after, rs[i+n])
}

// inSubscript reports whether the placeholder rs[i:i+n] sits in a bash array
// subscript: a[{X}], a[ "{X}" ], x=( [{X}]=1 ), x=( [ {X} ]=1 ). Fail safe.
func inSubscript(rs []rune, i, n int) bool {
	isIdent := func(r rune) bool {
		return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
	}
	j := i - 1
	for j >= 0 && strings.ContainsRune(" \t\"'", rs[j]) {
		j--
	}
	if j >= 0 && rs[j] == '[' && j > 0 && (isIdent(rs[j-1]) || rs[j-1] == ']') {
		return true
	}
	if j >= 0 && rs[j] == '[' && j == i-1 && (j == 0 || strings.ContainsRune(" \t\n(", rs[j-1])) {
		return true
	}
	k := i + n
	for k < len(rs) && strings.ContainsRune(" \t\"'", rs[k]) {
		k++
	}
	if k < len(rs) && rs[k] == ']' {
		return k+1 < len(rs) && (rs[k+1] == '=' || rs[k+1] == '+' && k+2 < len(rs) && rs[k+2] == '=')
	}
	return false
}

func errEscaped(name, esc string) error {
	return fmt.Errorf("{%s} directly after %s is not substituted; write it outside quotes or inside double quotes", name, esc)
}

// usedSet knows the variable values and which environment variables the
// rewritten text refers to: NAME for the joined value, NAME_i for value i.
type usedSet struct {
	vars   map[string][]string
	order  []string
	seen   map[string]bool
	joined map[string]bool
	each   map[string]bool
}

func (u *usedSet) note(n string) {
	if u.seen == nil {
		u.seen, u.joined, u.each = map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	if !u.seen[n] {
		u.seen[n] = true
		u.order = append(u.order, n)
	}
}

// joinedVar returns the environment variable holding all values of n joined
// with a space.
func (u *usedSet) joinedVar(n string) string {
	u.note(n)
	u.joined[n] = true
	return envName(n)
}

// eachVar returns the environment variable holding value i (from 1) of n.
func (u *usedSet) eachVar(n string, i int) string {
	u.note(n)
	u.each[n] = true
	return envName(n) + "_" + strconv.Itoa(i)
}

// env returns the NAME=value entries for the variables the text uses.
func (u *usedSet) env() []string {
	var out []string
	for _, n := range u.order {
		vs := u.vars[n]
		if u.joined[n] {
			out = append(out, envName(n)+"="+strings.Join(vs, " "))
		}
		if u.each[n] {
			for i, v := range vs {
				out = append(out, envName(n)+"_"+strconv.Itoa(i+1)+"="+v)
			}
		}
	}
	return out
}

// RewriteShell checks and rewrites a shell-mode script text for goos
// ("windows": PowerShell; otherwise sh). It returns the text with each
// placeholder replaced by environment variable references, the names of the
// variables used, and the environment entries that carry their values. A
// placeholder outside quotes becomes one word per value; inside double quotes
// or a heredoc it becomes the values joined with a space.
func RewriteShell(goos, text string, vars map[string][]string) (string, []string, []string, error) {
	u := &usedSet{vars: vars}
	var out string
	var err error
	if goos == "windows" {
		out, err = rewritePS(text, u)
	} else {
		out, err = rewriteSh(text, u)
	}
	if err != nil {
		return "", nil, nil, err
	}
	return out, u.order, u.env(), nil
}

// CheckShellTemplate returns the refusal RewriteShell would give, if any.
func CheckShellTemplate(goos, text string) error {
	_, _, _, err := RewriteShell(goos, text, nil)
	return err
}

// rewriteLine rewrites one line of a heredoc / here-string body whose
// placeholders are expanded (esc is its escape rune). quoted bodies refuse.
func rewriteLine(line string, esc rune, escName string, repl func(string) string, quoted, refuseSubst bool) (string, error) {
	rs := []rune(line)
	subst := refuseSubst && !quoted && (strings.Contains(line, "$(") || strings.Contains(line, "$[") || strings.Contains(line, "${") || strings.Contains(line, "`"))
	var out strings.Builder
	for i := 0; i < len(rs); {
		if name, n, ok := placeholderAt(rs, i); ok {
			if quoted {
				return "", errSingleQuoted(name)
			}
			if subst {
				return "", errEval(name)
			}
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
	shArith // $(( )) and (( )): bash evaluates variables there
	shDBr   // [[ ]]
	shParam // ${…}
	shBrack // $[ ]
)

type heredoc struct {
	delim         string
	quoted, strip bool
}

func rewriteSh(text string, used *usedSet) (string, error) {
	rs := []rune(text)
	var out strings.Builder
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
	dq := func(n string) string { return "${" + used.joinedVar(n) + "}" }
	plain := func(n string, whole bool) string {
		vs := used.vars[n]
		if !whole {
			return `"` + dq(n) + `"`
		}
		switch len(vs) {
		case 0:
			return ""
		case 1:
			return `"` + dq(n) + `"`
		}
		words := make([]string, len(vs))
		for k := range vs {
			words[k] = `"${` + used.eachVar(n, k+1) + `}"`
		}
		return strings.Join(words, " ")
	}
	// inEval: an enclosing context (up to the nearest $( ) or backtick) is one
	// in which bash evaluates or interprets the expanded text.
	inEval := func() bool {
		for k := len(stack) - 1; k >= 0; k-- {
			switch stack[k] {
			case shArith, shDBr, shParam, shBrack:
				return true
			case shParen, shBT:
				return false
			}
		}
		return false
	}
	var cases []int // stack depth at which each open `case` started
	nested := func() bool {
		for _, d := range cases {
			if d > 1 {
				return true
			}
		}
		return false
	}
	blank := func(i int) bool { return i >= len(rs) || strings.ContainsRune(" \t\r\n", rs[i]) }
	word := func(i int, w string) bool {
		if !wordStart(rs, i) || !strings.HasPrefix(string(rs[i:min(i+len(w), len(rs))]), w) {
			return false
		}
		j := i + len(w)
		return j >= len(rs) || !(rs[j] == '_' || rs[j] >= 'a' && rs[j] <= 'z' || rs[j] >= 'A' && rs[j] <= 'Z' || rs[j] >= '0' && rs[j] <= '9')
	}
	for i := 0; i < len(rs); {
		c := rs[i]
		m := top()
		if name, n, ok := placeholderAt(rs, i); ok {
			switch m {
			case shSQ, shDSQ:
				return "", errSingleQuoted(name)
			}
			if inEval() {
				return "", errEval(name)
			}
			if m != shSQ && m != shDSQ && inSubscript(rs, i, n) {
				return "", errEval(name)
			}
			if nested() {
				return "", errNotFollowed
			}
			if m == shDQ {
				out.WriteString(dq(name))
			} else {
				out.WriteString(plain(name, wholeWord(rs, i, n, " \t\r\n;&|(", " \t\r\n;&|)")))
			}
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
					return "", errEscaped(name, "a backslash")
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
		case c == '$' && at(i+1, '(') && at(i+2, '('):
			push(shArith)
			push(shArith)
			out.WriteString("$((")
			i += 3
		case c == '$' && at(i+1, '{'):
			push(shParam)
			out.WriteString("${")
			i += 2
		case c == '$' && at(i+1, '['):
			push(shBrack)
			out.WriteString("$[")
			i += 2
		case c == '$' && at(i+1, '('):
			push(shParen)
			out.WriteString("$(")
			i += 2
		case m == shParam && c == '}', m == shBrack && c == ']':
			pop()
			out.WriteRune(c)
			i++
		case m == shArith && c == '(':
			push(shArith)
			out.WriteRune(c)
			i++
		case m == shArith && c == ')':
			pop()
			out.WriteRune(c)
			i++
		case m == shDBr && c == ']' && at(i+1, ']'):
			pop()
			out.WriteString("]]")
			i += 2
		case m != shDQ && m != shArith && m != shParam && c == '(' && at(i+1, '(') && wordStart(rs, i):
			push(shArith)
			push(shArith)
			out.WriteString("((")
			i += 2
		case m != shDQ && m != shArith && m != shParam && c == '[' && at(i+1, '[') && wordStart(rs, i) && blank(i+2):
			push(shDBr)
			out.WriteString("[[")
			i += 2
		case m != shDQ && m != shArith && m != shParam && word(i, "case") && blank(i+4):
			cases = append(cases, len(stack))
			out.WriteString("case")
			i += 4
		case m != shDQ && m != shArith && m != shParam && word(i, "esac"):
			if len(cases) > 0 {
				cases = cases[:len(cases)-1]
			}
			out.WriteString("esac")
			i += 4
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
		case m != shDQ && m != shArith && m != shParam && c == '#' && wordStart(rs, i):
			for i < len(rs) && rs[i] != '\n' {
				out.WriteRune(rs[i])
				i++
			}
		case m != shDQ && m != shArith && m != shDBr && m != shParam && c == '<' && at(i+1, '<') && !at(i+2, '<'):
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
					s, err := rewriteLine(line, '\\', "a backslash", dq, h.quoted, true)
					if err != nil {
						return "", err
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
	if len(stack) > 1 {
		return "", errNotFollowed
	}
	return out.String(), nil
}

var errNotFollowed = errors.New("the shell script's quoting could not be followed")

const (
	psPlain = iota
	psDQ
	psSQ
	psParen
)

func isPSSingle(r rune) bool { return strings.ContainsRune("'‘’‚‛", r) }
func isPSDouble(r rune) bool { return strings.ContainsRune("\"“”„", r) }

func rewritePS(text string, used *usedSet) (string, error) {
	rs := []rune(text)
	var out strings.Builder
	stack := []int{psPlain}
	top := func() int { return stack[len(stack)-1] }
	push := func(m int) { stack = append(stack, m) }
	pop := func() {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
	}
	at := func(i int, r rune) bool { return i < len(rs) && rs[i] == r }
	ref := func(n string) string { return "${env:" + used.joinedVar(n) + "}" }
	plain := func(n string, whole bool) string {
		vs := used.vars[n]
		if !whole {
			return ref(n)
		}
		switch len(vs) {
		case 0:
			return "@()"
		case 1:
			return ref(n)
		}
		refs := make([]string, len(vs))
		for k := range vs {
			refs[k] = "${env:" + used.eachVar(n, k+1) + "}"
		}
		return "@(" + strings.Join(refs, ", ") + ")"
	}
	for i := 0; i < len(rs); {
		c := rs[i]
		m := top()
		if name, n, ok := placeholderAt(rs, i); ok {
			if m == psSQ {
				return "", errSingleQuoted(name)
			}
			if m == psDQ {
				out.WriteString(ref(name))
			} else {
				out.WriteString(plain(name, wholeWord(rs, i, n, " \t\r\n;&|(", " \t\r\n;&|)")))
			}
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
					return "", errEscaped(name, "a backtick")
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
				s, err := rewriteLine(line, '`', "a backtick", ref, q == '\'', false)
				if err != nil {
					return "", err
				}
				out.WriteString(s + nl)
			}
		default:
			out.WriteRune(c)
			i++
		}
	}
	return out.String(), nil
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
