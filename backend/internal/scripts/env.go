package scripts

import (
	"fmt"
	"strconv"
	"strings"
)

// Shell mode and the environment.
//
// A script run through a shell is the script text exactly as the user wrote
// it: {placeholders} are NOT expanded in it (they are refused), because no
// quoting scheme makes a value safe in every place a shell can put it. Values
// reach the script as environment variables instead, and the shell expands
// them as data. For a script variable NAME (see VarNames) the child gets:
//
//	CONSEN_<NAME>          the values joined with a newline (one value: the value)
//	CONSEN_<NAME>_COUNT    how many values there are (0 when none)
//	CONSEN_<NAME>_1 … _n   one variable per value
//
// where <NAME> is the variable name in capitals: sMessage is CONSEN_SMESSAGE,
// UserInput is CONSEN_USERINPUT. Only the variables whose CONSEN_<NAME> the
// script text mentions (case-insensitive substring, so CONSEN_SHASH is also
// set for a script that names CONSEN_SHASHES) are set: a selection of
// thousands of commits would otherwise overflow the process environment. The
// NUL check and the Windows checks below apply to those values only. Without a
// shell nothing is set: values travel as argv. The variables come after the
// inherited environment, so an inherited value never wins.
//
// Write "$CONSEN_SMESSAGE" (sh) or $env:CONSEN_SMESSAGE (PowerShell), and
// always in double quotes in sh. A plain, quoted expansion is never parsed
// again. But some shell features evaluate their operands, and a hostile value
// (a commit subject or branch name) then becomes code. Never pass a value to:
//   - arithmetic, $(( $CONSEN_X )), (( )), [[ $CONSEN_X -eq 1 ]]: bash
//     evaluates a variable's content as an expression, so a[$(cmd)] runs cmd;
//   - array subscripts, a[$CONSEN_X]=1;
//   - features that take a variable NAME: test -v, [ -v ], printf -v, read,
//     declare -n / -i, local -i, unset;
//   - eval, let, trap, source, sh -c, and anything else that re-parses text.
// `[ "$CONSEN_X" = y ]` and `test` comparisons are safe. On Windows a value
// that would be mangled or executed on the way to a program (a double quote or
// trailing backslash with Windows PowerShell 5.1; & | < > ^ % ! for .bat and
// .cmd targets) is refused when the script mentions its variable.

// envName is the environment variable prefix that carries variable name.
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

func errNUL(name string) error {
	return fmt.Errorf("script \"%s\": a variable value contains a NUL byte", name)
}

// mentions reports whether the lower-cased script text names the variable.
// The environment export and the Windows value checks both use it, so the set
// of checked values is the set of exported values.
func mentions(lowerText, name string) bool {
	return strings.Contains(lowerText, strings.ToLower(envName(name)))
}

// scriptEnv returns the NAME=value entries for the variables the script text
// mentions, in VarNames order. A NUL byte cannot be passed to a process and is
// refused.
func scriptEnv(scriptName string, vars map[string][]string, text string) ([]string, error) {
	lower := strings.ToLower(text)
	var env []string
	for _, n := range VarNames {
		if !mentions(lower, n) {
			continue
		}
		vs := vars[n]
		for _, v := range vs {
			if strings.ContainsRune(v, 0) {
				return nil, errNUL(scriptName)
			}
		}
		e := envName(n)
		env = append(env, e+"="+strings.Join(vs, "\n"), e+"_COUNT="+strconv.Itoa(len(vs)))
		for i, v := range vs {
			env = append(env, e+"_"+strconv.Itoa(i+1)+"="+v)
		}
	}
	return env, nil
}

// shellPlaceholderError refuses a {Var} placeholder in a shell-mode script.
func shellPlaceholderError(scriptName, text string) error {
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		if knownVar[m[1]] {
			e := envName(m[1])
			return fmt.Errorf("script \"%s\": shell scripts use environment variables instead of {%s}; write \"$%s\" (sh) or $env:%s (PowerShell)", scriptName, m[1], e, e)
		}
	}
	return nil
}
