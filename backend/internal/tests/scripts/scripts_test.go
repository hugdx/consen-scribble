package scriptstests

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"consen-scribble/internal/cmdlog"
	"consen-scribble/internal/git"
	. "consen-scribble/internal/scripts"
	"consen-scribble/internal/settings"
)

// nasty holds values an attacker controls (commit subjects, branch names).
// "{cHash}" must never be expanded a second time (R18).
var nasty = []string{"a'b", "$(touch pwned)", "`id`", "\"q\"", "x;y&z|w", "%PATH%", "!x", "l1\nl2",
	"‘s’ ‚t‛", "-n", "ố -x", "", "{cHash}", "'; touch pwned; '", "x\ntouch pwned\n", "\\", "$HOME ${HOME}",
	"a[$(touch pwned)]", "x[`touch pwned`]"}

func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func skipWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
}

func TestSplitArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`a "b c" 'd "e"' f\g`, []string{"a", "b c", `d "e"`, `f\g`}},
		{`"x\"y\\z"`, []string{`x"y\z`}},
		{`a"b c"d`, []string{"ab cd"}},
		{`''`, []string{""}},
		{``, []string{}},
		{"  a \t b\n", []string{"a", "b"}},
		{`C:\x\y`, []string{`C:\x\y`}},
	}
	for _, c := range cases {
		got, err := SplitArgs(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitArgs(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{`"abc`, `'abc`, `a "b`} {
		if _, err := SplitArgs(bad); err == nil || err.Error() != "unterminated quote in arguments" {
			t.Errorf("SplitArgs(%q) err = %v", bad, err)
		}
	}
}

func TestExpandArgsKeepsValuesWhole(t *testing.T) {
	for _, v := range nasty {
		got, err := ExpandArgs("show {sMessage} --", map[string][]string{"sMessage": {v}})
		if err != nil || !reflect.DeepEqual(got, []string{"show", v, "--"}) {
			t.Errorf("value %q: got %q, %v", v, got, err)
		}
	}
	two := map[string][]string{"sHashes": {"a", "b"}}
	cases := []struct {
		tpl  string
		vars map[string][]string
		want []string
	}{
		{"{sHashes}", two, []string{"a", "b"}},
		{`"{sHashes}"`, two, []string{"a b"}},
		{"x={sHashes}", two, []string{"x=a b"}},
		{"x={sTag}", map[string][]string{"sTag": {}}, []string{"x="}},
		{"{sTag}", map[string][]string{"sTag": {}}, []string{}},
		{"{sTag}", map[string][]string{}, []string{}}, // known but absent: zero values
		{"{nope}", map[string][]string{}, []string{"{nope}"}},
		{"{UserInput}", map[string][]string{"UserInput": {"a b"}}, []string{"a b"}},
		// R18: single pass, a value is never scanned again.
		{"{sMessage} {cHash}", map[string][]string{"sMessage": {"{cHash}"}, "cHash": {"h"}}, []string{"{cHash}", "h"}},
		{"m={sMessage}{cHash}", map[string][]string{"sMessage": {"{cHash}"}, "cHash": {"h"}}, []string{"m={cHash}h"}},
	}
	for _, c := range cases {
		got, err := ExpandArgs(c.tpl, c.vars)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ExpandArgs(%q) = %q, %v; want %q", c.tpl, got, err, c.want)
		}
	}
	if _, err := ExpandArgs(`"abc`, nil); err == nil {
		t.Error("unterminated quote: no error")
	}
}

func TestExpandTextSinglePass(t *testing.T) {
	vars := map[string][]string{"sMessage": {"{cHash}"}, "cHash": {"h"}, "sHashes": {"a", "b"}}
	if got := ExpandText("{sMessage}|{cHash}", vars, nil); got != "{cHash}|h" {
		t.Errorf("plain = %q", got)
	}
	if got := ExpandText("{sHashes}", vars, nil); got != "a b" {
		t.Errorf("joined = %q", got)
	}
	if got := ExpandText("{sHashes}", vars, QuotePOSIX); got != "'a' 'b'" {
		t.Errorf("quoted = %q", got)
	}
	if got := ExpandText("[{sTag}]", vars, QuotePOSIX); got != "['']" {
		t.Errorf("zero values quoted = %q", got)
	}
	if got := ExpandText("[{sTag}] {nope}", vars, nil); got != "[] {nope}" {
		t.Errorf("zero values plain = %q", got)
	}
}

func TestQuoting(t *testing.T) {
	if got := QuotePOSIX("a'b"); got != `'a'\''b'` {
		t.Errorf("QuotePOSIX = %s", got)
	}
	if got := QuotePowerShell("a'b’c"); got != "'a''b’’c'" {
		t.Errorf("QuotePowerShell = %s", got)
	}
}

// shells lists the POSIX shells found on this machine.
func shells(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, n := range []string{"sh", "dash", "bash"} {
		if p, err := exec.LookPath(n); err == nil {
			out[n] = p
		}
	}
	if len(out) == 0 {
		t.Skip("no POSIX shell")
	}
	return out
}

func TestShellQuotingRoundTrip(t *testing.T) {
	skipWindows(t)
	isolate(t)
	for name, path := range shells(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			run := func(script string, vars map[string][]string) string {
				t.Helper()
				c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: script}, vars, dir)
				if err != nil {
					t.Fatalf("%q: %v", script, err)
				}
				c.Name = path // same -c text under dash and bash
				res, err := Run(context.Background(), c, dir, nil)
				if err != nil || res.ExitCode != 0 {
					t.Fatalf("run %q: %+v, %v", script, res, err)
				}
				return res.Output
			}
			// Each template puts the placeholder in another quoting context.
			templates := []struct {
				tpl  string
				want func(v string) string
			}{
				{`printf '%s' "{sMessage}"`, func(v string) string { return v }},
				{`printf '%s' "fix: {sMessage}"`, func(v string) string { return "fix: " + v }},
				{`printf '%s' fix: "{sMessage}"`, func(v string) string { return "fix:" + v }},
				{`printf '%s' {sMessage}`, func(v string) string { return v }},
				{`printf '<%s>' a {sMessage} b`, func(v string) string { return "<a><" + v + "><b>" }},
				{"cat <<EOF\n{sMessage}\nEOF", func(v string) string { return v + "\n" }},
				{"cat <<-EOF\n\t{sMessage}\n\tEOF", func(v string) string { return v + "\n" }}, // <<- strips the tab
				{"printf '%s' \"`printf '%s' {sMessage}`\"", func(v string) string { return strings.TrimRight(v, "\n") }},
				{`printf '%s' "$(printf '%s' "{sMessage}")"`, func(v string) string { return strings.TrimRight(v, "\n") }},
				{`printf '%s' 'it'"'"'s' "{sMessage}"`, func(v string) string { return "it's" + v }},
				{`printf '%s' "it's {sMessage}"`, func(v string) string { return "it's " + v }},
				{`printf '%s' \\{sMessage}`, func(v string) string { return "\\" + v }},
				{"# it's a comment\nprintf '%s' {sMessage}", func(v string) string { return v }},
			}
			for _, tc := range templates {
				for _, v := range nasty {
					if got := run(tc.tpl, map[string][]string{"sMessage": {v}}); got != tc.want(v) {
						t.Errorf("template %q, value %q: got %q, want %q", tc.tpl, v, got, tc.want(v))
					}
				}
			}
			if got := run(`printf '<%s>' {sHashes}`, map[string][]string{"sHashes": {"a", "b"}}); got != "<a><b>" {
				t.Errorf("two values, one word each = %q", got)
			}
			if got := run(`printf '<%s>' x {sHashes} y`, map[string][]string{"sHashes": {"a b", "$(touch pwned)", ""}}); got != "<x><a b><$(touch pwned)><><y>" {
				t.Errorf("three values = %q", got)
			}
			if got := run(`printf '<%s>' x {sHashes} y`, map[string][]string{}); got != "<x><y>" {
				t.Errorf("no values = %q", got)
			}
			if got := run("printf '%s' $((1<<2)); cat <<EOF\n{sMessage}\nEOF", map[string][]string{"sMessage": {"a[$(touch pwned)]"}}); got != "4a[$(touch pwned)]\n" {
				t.Errorf("arithmetic shift, then heredoc = %q", got)
			}
			if got := run(`printf '%s' $(( 1 + 2 )) "{sMessage}"; case x in x) printf '%s' "{sMessage}";; esac; [ -n "{sMessage}" ] && printf '%s' ${HOME:+k}`, map[string][]string{"sMessage": {"a[$(touch pwned)]"}}); got != "3a[$(touch pwned)]a[$(touch pwned)]k" {
				t.Errorf("allowed contexts = %q", got)
			}
			if got := run(`printf '<%s>' "{sHashes}"`, map[string][]string{"sHashes": {"a", "b"}}); got != "<a b>" {
				t.Errorf("two values = %q", got)
			}
			if got := run(`printf '<%s>' "{sTag}"`, map[string][]string{}); got != "<>" {
				t.Errorf("zero values = %q", got)
			}
			// A value that looks like a placeholder stays literal (R18).
			if got := run(`printf '%s|%s' "{sMessage}" "{cBranch}"`, map[string][]string{"sMessage": {"{cBranch}"}, "cBranch": {"main"}}); got != "{cBranch}|main" {
				t.Errorf("placeholder-looking value = %q", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
				t.Fatal("a value was executed: pwned exists")
			}
		})
	}
}

// A multi-value placeholder that is only part of a word stays one word: with
// B="${X_1}" "${X_2}" the shell would run the second value as a command.
func TestMultiValueWholeWord(t *testing.T) {
	skipWindows(t)
	isolate(t)
	branches := map[string][]string{"sBranch": {"a", "sh", "evil.sh"}}
	for name, path := range shells(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "evil.sh"), []byte("touch pwned\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			run := func(script string) string {
				t.Helper()
				c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: script}, branches, dir)
				if err != nil {
					t.Fatalf("%q: %v", script, err)
				}
				c.Name = path
				res, err := Run(context.Background(), c, dir, nil)
				if err != nil || res.ExitCode != 0 {
					t.Fatalf("run %q: %+v, %v", script, res, err)
				}
				return res.Output
			}
			for tpl, want := range map[string]string{
				`B={sBranch}; echo "$B"`:               "a sh evil.sh\n",
				`printf '<%s>' --x={sBranch}`:          "<--x=a sh evil.sh>",
				`printf '<%s>' x{sBranch}y`:            "<xa sh evil.shy>",
				`printf '<%s>' {sBranch}`:              "<a><sh><evil.sh>",
				`printf '<%s>' x {sBranch};`:           "<x><a><sh><evil.sh>",
				`(printf '<%s>' {sBranch})`:            "<a><sh><evil.sh>",
				"printf '<%s>' a\t{sBranch}\n":         "<a><a><sh><evil.sh>",
				`export B={sBranch}; printf '%s' "$B"`: "a sh evil.sh",
			} {
				if got := run(tpl); got != want {
					t.Errorf("%q = %q, want %q", tpl, got, want)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
				t.Fatal("pwned exists")
			}
		})
	}
}

func TestShellRefusesHeredocAndSubscripts(t *testing.T) {
	const eval = `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`
	for _, tpl := range []string{
		"cat <<EOF\n$(( {sTag} ))\nEOF",
		"cat <<EOF\n$[ {sTag} ]\nEOF",
		"cat <<EOF\nx $(echo {sTag}) y\nEOF",
		"cat <<EOF\n${a:{sTag}}\nEOF",
		"cat <<EOF\n`echo {sTag}`\nEOF",
		"cat <<-EOF\n\t$(( {sTag} ))\n\tEOF",
		"cat <<EOF\n{sTag} $(date)\nEOF",
		"a[{sTag}]=1",
		`a["{sTag}"]=1`,
		`a[ {sTag} ]=1`,
		`x=( [{sTag}]=1 )`,
		`x=( [ {sTag} ]=1 )`,
		`x=( [{sTag}]+=1 )`,
		`echo ${a[{sTag}]}`,
	} {
		_, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: tpl}, nil, "/r")
		if err == nil || err.Error() != eval {
			t.Errorf("%q: err = %v", tpl, err)
		}
	}
	// A heredoc body without substitutions, and test-style brackets, are fine.
	for _, tpl := range []string{"cat <<EOF\nplain {sTag} $HOME\nEOF", `[ "{sTag}" = x ]`, `[ {sTag} -eq 1 ] && echo ok`, `test "{sTag}" = x`, `echo "$(date)" {sTag}`} {
		if _, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: tpl}, nil, "/r"); err != nil {
			t.Errorf("%q refused: %v", tpl, err)
		}
	}
}

func TestShellRefusesUnsafeContexts(t *testing.T) {
	const tail = " is not substituted; write it outside quotes or inside double quotes"
	cases := []struct{ goos, tpl, want string }{
		{"linux", `echo '{sMessage}'`, `script "T": {sMessage} inside single quotes` + tail},
		{"linux", `echo "a" 'x {sTag}'`, `script "T": {sTag} inside single quotes` + tail},
		{"linux", `echo $'{sMessage}'`, `script "T": {sMessage} inside single quotes` + tail},
		{"linux", "cat <<'EOF'\n{sMessage}\nEOF", `script "T": {sMessage} inside single quotes` + tail},
		{"linux", "cat <<\"EOF\"\n{sMessage}\nEOF", `script "T": {sMessage} inside single quotes` + tail},
		{"linux", "cat <<\\EOF\n{sMessage}\nEOF", `script "T": {sMessage} inside single quotes` + tail},
		{"linux", `echo \{sMessage}`, `script "T": {sMessage} directly after a backslash` + tail},
		{"linux", `echo "\{sMessage}"`, `script "T": {sMessage} directly after a backslash` + tail},
		{"linux", "cat <<EOF\n\\{sMessage}\nEOF", `script "T": {sMessage} directly after a backslash` + tail},
		{"linux", `echo $(( {sTag} ))`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo $(( "{sTag}" ))`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo "$(( {sTag} + 1 ))"`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo $((1+(2*{sTag})))`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `(( {sTag} ))`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `for ((i=0; i<{sTag}; i++)); do :; done`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `[[ {sTag} -eq 1 ]]`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `[[ "{sTag}" == x ]]`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo ${a:{sTag}}`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo "${a:-{sTag}}"`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo $[ {sTag} ]`, `script "T": {sTag} inside arithmetic, [[ ]] or ${…} is not allowed in shell mode`},
		{"linux", `echo "$(case x in x) echo {sTag};; esac)"`, `script "T": the shell script's quoting could not be followed`},
		{"linux", `echo "abc {sTag}`, `script "T": the shell script's quoting could not be followed`},
		{"linux", `echo $(echo {sTag}`, `script "T": the shell script's quoting could not be followed`},
		{"windows", `Write-Output '{sMessage}'`, `script "T": {sMessage} inside single quotes` + tail},
		{"windows", `Write-Output ‘{sMessage}’`, `script "T": {sMessage} inside single quotes` + tail},
		{"windows", `Write-Output ‚{sMessage}‛`, `script "T": {sMessage} inside single quotes` + tail},
		{"windows", "Write-Output @'\n{sMessage}\n'@", `script "T": {sMessage} inside single quotes` + tail},
		{"windows", "Write-Output `{sMessage}", `script "T": {sMessage} directly after a backtick` + tail},
		{"windows", "Write-Output \"a`{sMessage}\"", `script "T": {sMessage} directly after a backtick` + tail},
	}
	for _, c := range cases {
		_, err := BuildCommand(c.goos, settings.Script{Name: "T", Shell: true, Command: c.tpl}, nil, "/r")
		if err == nil || err.Error() != c.want {
			t.Errorf("%s %q: err = %v, want %q", c.goos, c.tpl, err, c.want)
		}
	}
	// Validate reports the same refusal (for the OS it runs on).
	if runtime.GOOS != "windows" {
		err := Validate([]settings.Script{{ID: "1", Name: "T", Mode: "progress", Shell: true, Command: `echo '{sMessage}'`}})
		if err == nil || err.Error() != cases[0].want {
			t.Errorf("Validate: %v", err)
		}
	}
	// These are fine: an unknown {…}, an apostrophe inside double quotes, a
	// double-quoted placeholder next to a single-quoted word, an escaped backslash.
	for _, tpl := range []string{`echo $((1<<2)) "{sTag}"`, `echo $(( 1 + 2 )) "{sTag}"`, `case x in x) echo "{sTag}";; esac`, `[[ -n "x" ]] && echo "{sTag}"`, `echo ${HOME} {sTag}`, `echo ${#HOME} "{sTag}"`, `echo $(case x in x) echo hi;; esac) "{sTag}"`, `echo '{nope}'`, `echo "it's" {sMessage}`, `echo 'a'"{sMessage}"`, `echo \\{sMessage}`, `echo '{' "{sMessage}"`, "echo $(echo '{nope}' \"{sMessage}\")"} {
		if _, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: tpl}, nil, "/r"); err != nil {
			t.Errorf("%q refused: %v", tpl, err)
		}
	}
	for _, tpl := range []string{`Write-Output "it's {sMessage}"`, `Write-Output “{sMessage}”`, "Write-Output @\"\n{sMessage}\n\"@", `Write-Output "$(Get-Date) {sMessage}"`, "# '{sMessage}\nWrite-Output {sMessage}", `Write-Output '{nope}'`} {
		if _, err := BuildCommand("windows", settings.Script{Name: "T", Shell: true, Command: tpl}, nil, "/r"); err != nil {
			t.Errorf("%q refused: %v", tpl, err)
		}
	}
}

func TestShellEnvCarriesValues(t *testing.T) {
	hostile := "$(touch pwned)'\"`\n{cHash}"
	vars := map[string][]string{"sMessage": {hostile}, "sHashes": {"a", "b"}, "WorkingDir": {"/w"}}
	c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: `echo "{sMessage}" {sHashes} {WorkingDir} {sMessage}`}, vars, "/r")
	if err != nil {
		t.Fatal(err)
	}
	if c.Args[1] != `echo "${CONSEN_SMESSAGE}" "${CONSEN_SHASHES_1}" "${CONSEN_SHASHES_2}" "${CONSEN_WORKINGDIR}" "${CONSEN_SMESSAGE}"` {
		t.Errorf("text = %q", c.Args[1])
	}
	if strings.Contains(c.Display, "touch") {
		t.Errorf("Display contains the value: %q", c.Display)
	}
	want := []string{"CONSEN_SMESSAGE=" + hostile, "CONSEN_SHASHES_1=a", "CONSEN_SHASHES_2=b", "CONSEN_WORKINGDIR=/w"}
	if !reflect.DeepEqual(c.Env, want) {
		t.Errorf("Env = %q", c.Env)
	}
}

func TestNULValueRefused(t *testing.T) {
	vars := map[string][]string{"sMessage": {"a\x00b"}}
	for _, s := range []settings.Script{
		{Name: "T", Shell: true, Command: `echo "{sMessage}"`},
		{Name: "T", Command: "echo", Arguments: "{sMessage}"},
		{Name: "T", Command: "ec{sMessage}ho"},
	} {
		_, err := BuildCommand("linux", s, vars, "/r")
		if err == nil || err.Error() != `script "T": a variable value contains a NUL byte` {
			t.Errorf("%+v: err = %v", s, err)
		}
	}
	// A variable that is not used does not matter.
	if _, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: `echo hi`}, vars, "/r"); err != nil {
		t.Error(err)
	}
}

func TestValueCannotTurnNameIntoPath(t *testing.T) {
	vars := map[string][]string{"cBranch": {"x/evil"}}
	_, err := BuildCommand("linux", settings.Script{Name: "T", Command: "deploy-{cBranch}"}, vars, "/r")
	if err == nil || err.Error() != `script "T": a variable value in the command contains a path separator` {
		t.Errorf("err = %v", err)
	}
	if c, err := BuildCommand("linux", settings.Script{Name: "T", Command: "deploy-{cBranch}"}, map[string][]string{"cBranch": {"x"}}, "/r"); err != nil || c.Name != "deploy-x" {
		t.Errorf("plain value: %+v, %v", c, err)
	}
	if c, err := BuildCommand("linux", settings.Script{Name: "T", Command: "tools/{cBranch}"}, vars, "/r"); err != nil || c.Name != filepath.Join("/r", "tools/x/evil") {
		t.Errorf("path template: %+v, %v", c, err)
	}
}

// Without a shell the value is one argv element, never code.
func TestNoShellValuesArriveWhole(t *testing.T) {
	skipWindows(t)
	isolate(t)
	dir := t.TempDir()
	for _, v := range nasty {
		c, err := BuildCommand("linux", settings.Script{Command: "printf", Arguments: "%s {sMessage}"},
			map[string][]string{"sMessage": {v}}, dir)
		if err != nil {
			t.Fatal(err)
		}
		res, err := Run(context.Background(), c, dir, nil)
		if err != nil || res.Output != v {
			t.Errorf("value %q arrived as %q (%v)", v, res.Output, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Fatal("pwned exists")
	}
}

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func decodeUTF16LE(t *testing.T, b []byte) string {
	t.Helper()
	if len(b)%2 != 0 {
		t.Fatalf("odd UTF-16 length %d", len(b))
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return string(utf16.Decode(u))
}

// bwin builds a Windows shell command for a given PowerShell host.
func bwin(h PSHost, s settings.Script, vars map[string][]string, root string) (Command, error) {
	return BuildCommandWith("windows", s, vars, root, h)
}

func decodeCommand(t *testing.T, c Command) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(c.Args[len(c.Args)-1])
	if err != nil {
		t.Fatal(err)
	}
	return decodeUTF16LE(t, raw)
}

func TestPSUnsafeValue(t *testing.T) {
	cases := []struct {
		version, value string
		want           bool
	}{
		{"", `a"b`, true}, {"", `a\`, true}, {"", `a\b`, false}, {"", "plain", false}, {"", "", false},
		{"5.1.19041.1", `x" --output=C:\evil "y`, true},
		{"7.2.9", `a"b`, true}, {"7.2.9", `a\`, true}, {"7.3.0", `a"b`, false}, {"7.3.0-preview.2", `a\`, false},
		{"7.4.1", `a\`, false}, {"8.0.0", `a"b`, false}, {"garbage", `a"b`, true}, {"7", `a"b`, true},
		// cmd.exe metacharacters are refused on every version.
		{"", "b&calc", true}, {"7.4.1", "b&calc", true}, {"7.4.1", "a|b", true}, {"7.4.1", "a<b", true}, {"7.4.1", "a>b", true},
		{"7.4.1", "a^b", true}, {"7.4.1", "%PATH%", true}, {"7.4.1", "hi!", true}, {"8.0", "x;y", false}, {"7.4.1", "‘s’ ‚t‛ ố -x", false},
	}
	for _, c := range cases {
		if got := PSUnsafeValue(c.version, c.value); got != c.want {
			t.Errorf("PSUnsafeValue(%q, %q) = %v, want %v", c.version, c.value, got, c.want)
		}
	}
}

func TestPSCheckValue(t *testing.T) {
	if PSCheckValue("7.4.1", "b&calc") != PSBatchMeta || PSCheckValue("", `a"b`) != PSQuoteOrBackslash ||
		PSCheckValue("", `a"&`) != PSBatchMeta || PSCheckValue("7.3.0", `a"b`) != PSOK {
		t.Error("PSCheckValue classes are wrong")
	}
}

func TestWindowsRefusesBatchMetacharacters(t *testing.T) {
	script := settings.Script{Name: "T", Shell: true, Command: "npm run {sMessage}"}
	for _, h := range []PSHost{{Name: "powershell.exe"}, {Name: "pwsh", Version: "7.4.1"}} {
		for _, v := range []string{"b&calc", "a|b", "a<b", "a>b", "a^b", "%PATH%", "hi!"} {
			_, err := bwin(h, script, map[string][]string{"sMessage": {v}}, `C:\r`)
			if err == nil || err.Error() != `script "T": {sMessage} contains a character (& | < > ^ % !) that Windows batch files can execute; it cannot be passed in shell mode` {
				t.Errorf("%v %q: err = %v", h, v, err)
			}
		}
		if _, err := bwin(h, script, map[string][]string{"sMessage": {"fine; (really) {x}"}}, `C:\r`); err != nil {
			t.Errorf("%v: %v", h, err)
		}
	}
}

func TestWindowsPowerShellHosts(t *testing.T) {
	const evil = `x" --output=C:\evil "y`
	script := settings.Script{Name: "T", Shell: true, Command: "git log {sMessage}"}
	vars := map[string][]string{"sMessage": {evil}}
	// PowerShell 7.3+: Standard native argument passing, any value.
	host := PSHost{Name: "pwsh", Version: "7.4.1"}
	c, err := bwin(host, script, vars, `C:\r`)
	if err != nil || c.Name != "pwsh" {
		t.Fatalf("pwsh 7.4: %+v, %v", c, err)
	}
	if got := decodeCommand(t, c); got != "$PSNativeCommandArgumentPassing = 'Standard'; git log ${env:CONSEN_SMESSAGE}" {
		t.Errorf("text = %q", got)
	}
	if !reflect.DeepEqual(c.Env, []string{"CONSEN_SMESSAGE=" + evil}) {
		t.Errorf("Env = %q", c.Env)
	}
	// Windows PowerShell 5.1 and pwsh before 7.3: refuse what it would mangle.
	const msg = `script "T": {sMessage} contains a double quote or a trailing backslash, which Windows PowerShell 5.1 cannot pass safely; install PowerShell 7.3+`
	for _, h := range []PSHost{{Name: "powershell.exe", Version: ""}, {Name: "pwsh", Version: "7.2.5"}} {
		host := h
		for _, v := range []string{evil, `a"b`, `C:\dir\`} {
			if _, err := bwin(host, script, map[string][]string{"sMessage": {v}}, `C:\r`); err == nil || err.Error() != msg {
				t.Errorf("%v %q: err = %v", h, v, err)
			}
		}
		c, err := bwin(host, script, map[string][]string{"sMessage": {`C:\a\b ‘x’`}}, `C:\r`)
		if err != nil || c.Name != host.Name {
			t.Errorf("%v safe value: %+v, %v", h, c, err)
		} else if got := decodeCommand(t, c); got != "git log ${env:CONSEN_SMESSAGE}" {
			t.Errorf("%v: text = %q", h, got)
		}
		// A variable the script does not use is not checked.
		if _, err := bwin(host, settings.Script{Name: "T", Shell: true, Command: "git log"}, vars, `C:\r`); err != nil {
			t.Errorf("unused value refused: %v", err)
		}
	}
}

func TestPowerShellMultiValue(t *testing.T) {
	host := PSHost{Name: "powershell.exe", Version: ""}
	text := func(cmd string, vars map[string][]string) (string, []string) {
		c, err := bwin(host, settings.Script{Name: "T", Shell: true, Command: cmd}, vars, `C:\r`)
		if err != nil {
			t.Fatal(err)
		}
		return decodeCommand(t, c), c.Env
	}
	two := map[string][]string{"sHashes": {"a", "b"}}
	if got, env := text("git show {sHashes}", two); got != "git show @(${env:CONSEN_SHASHES_1}, ${env:CONSEN_SHASHES_2})" || !reflect.DeepEqual(env, []string{"CONSEN_SHASHES_1=a", "CONSEN_SHASHES_2=b"}) {
		t.Errorf("two values: %q %q", got, env)
	}
	if got, _ := text("git show {sTag}", map[string][]string{}); got != "git show @()" {
		t.Errorf("no values: %q", got)
	}
	if got, env := text(`Write-Output "{sHashes}"`, two); got != `Write-Output "${env:CONSEN_SHASHES}"` || !reflect.DeepEqual(env, []string{"CONSEN_SHASHES=a b"}) {
		t.Errorf("quoted: %q %q", got, env)
	}
}

func TestBuildCommandWindowsEncoded(t *testing.T) {
	c, err := bwin(PSHost{Name: "powershell.exe", Version: ""}, settings.Script{Name: "T", Shell: true, Command: "Write-Output {sMessage}"},
		map[string][]string{"sMessage": {"a'b"}}, `C:\r`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "powershell.exe" {
		t.Errorf("Name = %q", c.Name)
	}
	if len(c.Args) != 6 || !reflect.DeepEqual(c.Args[:5], []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand"}) {
		t.Fatalf("Args = %q", c.Args)
	}
	raw, err := base64.StdEncoding.DecodeString(c.Args[5])
	if err != nil {
		t.Fatal(err)
	}
	// The value is not in the text: it travels in the environment.
	if got := decodeUTF16LE(t, raw); got != "Write-Output ${env:CONSEN_SMESSAGE}" {
		t.Errorf("decoded = %q", got)
	}
	if c.Display != "powershell Write-Output ${env:CONSEN_SMESSAGE}" {
		t.Errorf("Display = %q", c.Display)
	}
	if !reflect.DeepEqual(c.Env, []string{"CONSEN_SMESSAGE=a'b"}) {
		t.Errorf("Env = %q", c.Env)
	}
}

func TestPowerShellRoundTrip(t *testing.T) {
	var ps string
	for _, n := range []string{"pwsh", "powershell"} {
		if p, err := exec.LookPath(n); err == nil {
			ps = p
			break
		}
	}
	if ps == "" {
		t.Skip("no PowerShell")
	}
	isolate(t)
	dir := t.TempDir()
	// Windows PowerShell 5.1 writes redirected output in the OEM code page, so
	// the program prints base64 of the UTF-8 bytes it received (R19).
	script := "[Console]::Out.Write([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes({sMessage})))"
	for _, v := range nasty {
		host := HostFor("windows")
		c, err := BuildCommandWith("windows", settings.Script{Name: "T", Shell: true, Command: script},
			map[string][]string{"sMessage": {v}}, dir, host)
		if err != nil && PSUnsafeValue(host.Version, v) {
			continue // refused on purpose: this PowerShell cannot pass it safely
		} else if err != nil {
			t.Fatal(err)
		}
		c.Name = ps
		res, err := Run(context.Background(), c, dir, nil)
		if err != nil || res.ExitCode != 0 {
			t.Fatalf("value %q: %+v, %v", v, res, err)
		}
		got, err := base64.StdEncoding.DecodeString(strings.TrimSpace(res.Output))
		if err != nil || string(got) != v {
			t.Errorf("value %q arrived as %q (%v)", v, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Fatal("pwned exists")
	}
}

func TestBatRefusedWithoutShell(t *testing.T) {
	const msg = `run .bat and .cmd files with "Run through shell" enabled`
	for _, cmd := range []string{"build.BAT", "tools/x.cmd", `tools\x.Cmd`, "build.bat ", "build.bat."} {
		_, err := BuildCommand("windows", settings.Script{Command: cmd}, nil, `C:\r`)
		if err == nil || err.Error() != msg {
			t.Errorf("%q: err = %v", cmd, err)
		}
	}
	if _, err := BuildCommand("windows", settings.Script{Command: "build.bat", Shell: true}, nil, `C:\r`); err != nil {
		t.Errorf("with shell: %v", err)
	}
	if _, err := BuildCommand("linux", settings.Script{Command: "build.bat"}, nil, "/r"); err != nil {
		t.Errorf("linux: %v", err)
	}
	if _, err := BuildCommand("windows", settings.Script{Command: "build.exe"}, nil, `C:\r`); err != nil {
		t.Errorf("exe: %v", err)
	}
}

func TestBuildCommandPaths(t *testing.T) {
	c, err := BuildCommand("linux", settings.Script{Command: "tools/run.sh", Arguments: "a 'b c'"}, nil, "/r")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/r", "tools/run.sh"); c.Name != want {
		t.Errorf("Name = %q, want %q", c.Name, want)
	}
	if !reflect.DeepEqual(c.Args, []string{"a", "b c"}) {
		t.Errorf("Args = %q", c.Args)
	}
	if c, _ = BuildCommand("linux", settings.Script{Command: "git"}, nil, "/r"); c.Name != "git" {
		t.Errorf("bare Name = %q", c.Name)
	}
	if c, _ = BuildCommand("linux", settings.Script{Command: "/usr/bin/env"}, nil, "/r"); c.Name != "/usr/bin/env" {
		t.Errorf("absolute Name = %q", c.Name)
	}
	if c, _ = BuildCommand("linux", settings.Script{Command: "x", Arguments: "-a {sTag}"}, map[string][]string{"sTag": {"v1"}}, "/r"); c.Display != "x -a v1" {
		t.Errorf("Display = %q", c.Display)
	}
	if c, _ = BuildCommand("linux", settings.Script{Command: "echo {sTag}", Shell: true}, map[string][]string{"sTag": {"v 1"}}, "/r"); c.Name != "/bin/sh" ||
		!reflect.DeepEqual(c.Args, []string{"-c", `echo "${CONSEN_STAG}"`}) || c.Display != `sh -c echo "${CONSEN_STAG}"` {
		t.Errorf("shell command = %+v", c)
	}
	if _, err := BuildCommand("linux", settings.Script{Command: "x", Arguments: `"a`}, nil, "/r"); err == nil {
		t.Error("unterminated quote: no error")
	}
}

func TestRunCancelAndExit(t *testing.T) {
	skipWindows(t)
	isolate(t)
	cmdlog.Clear()
	dir := t.TempDir()
	var mu sync.Mutex
	var lines []string
	res, err := Run(context.Background(), Command{Name: "sh", Args: []string{"-c", "echo hi; printf 'a\\rb\\n\\n'; exit 3"}, Display: "sh -c x"}, dir,
		func(l string) { mu.Lock(); lines = append(lines, l); mu.Unlock() })
	if err != nil || res.ExitCode != 3 || !strings.Contains(res.Output, "hi") {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	mu.Lock()
	if !reflect.DeepEqual(lines, []string{"hi", "a", "b"}) {
		t.Errorf("lines = %q", lines)
	}
	mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Command{Name: "sleep", Args: []string{"30"}, Display: "sleep 30"}, dir, nil)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, git.ErrCancelled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the script")
	}

	var kinds, cancelledN int
	var first cmdlog.Entry
	for _, e := range cmdlog.Since(0).Entries {
		if e.Kind == "script" {
			if kinds == 0 {
				first = e
			}
			kinds++
			if e.Cancelled && e.ExitCode == -1 {
				cancelledN++
			}
		}
	}
	if kinds != 2 || cancelledN != 1 {
		t.Errorf("script log entries = %d, cancelled = %d", kinds, cancelledN)
	}
	if first.Dir != dir || !reflect.DeepEqual(first.Args, []string{"sh -c x"}) || first.ExitCode != 3 || !strings.Contains(first.Output, "hi") {
		t.Errorf("first entry = %+v", first)
	}
}

func TestRunErrors(t *testing.T) {
	skipWindows(t)
	isolate(t)
	if _, err := Run(context.Background(), Command{Name: "no-such-program-xyz"}, t.TempDir(), nil); err == nil ||
		!strings.Contains(err.Error(), "no-such-program-xyz: executable file not found in PATH") {
		t.Errorf("missing program: %v", err)
	}
	if _, err := Run(context.Background(), Command{Name: filepath.Join(t.TempDir(), "nope")}, t.TempDir(), nil); err == nil {
		t.Error("missing path: no error")
	}
}

// A grandchild that keeps the output pipe open must not block Run for good (WaitDelay).
func TestRunDoesNotWaitForBackgroundChild(t *testing.T) {
	skipWindows(t)
	isolate(t)
	start := time.Now()
	res, err := Run(context.Background(), Command{Name: "sh", Args: []string{"-c", "sleep 6 & echo done"}}, t.TempDir(), nil)
	if err != nil || res.ExitCode != 0 || !strings.Contains(res.Output, "done") {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if time.Since(start) > 5500*time.Millisecond {
		t.Errorf("Run took %v", time.Since(start))
	}
}

func TestRunKeepsLast64KiB(t *testing.T) {
	skipWindows(t)
	isolate(t)
	res, err := Run(context.Background(), Command{Name: "sh", Args: []string{"-c", "i=0; while [ $i -lt 3000 ]; do printf 'ố%.0s0123456789012345678901234567890123456789\\n' 1; i=$((i+1)); done; printf END"}}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Output) > 64<<10 || len(res.Output) < 60<<10 || !strings.HasSuffix(res.Output, "END") {
		t.Errorf("len = %d", len(res.Output))
	}
	if !utf8.ValidString(res.Output) {
		t.Error("output was cut inside a rune")
	}
}

func TestValidate(t *testing.T) {
	ok := func() settings.Script {
		return settings.Script{ID: "1", Name: "A", Command: "x", Mode: "progress"}
	}
	with := func(f func(s *settings.Script)) []settings.Script {
		s := ok()
		f(&s)
		return []settings.Script{s}
	}
	dup := ok()
	dup.ID = "2"
	dup.Name = "a" // ignoring case
	sameID := ok()
	sameID.Name = "B"
	cases := []struct {
		name string
		list []settings.Script
		want string
	}{
		{"id", with(func(s *settings.Script) { s.ID = "" }), "script id is required"},
		{"dup id", []settings.Script{ok(), sameID}, `two scripts have the id "1"`},
		{"name", with(func(s *settings.Script) { s.Name = " " }), "script name is required"},
		{"dup name", []settings.Script{ok(), dup}, `two scripts are named "a"`},
		{"command", with(func(s *settings.Script) { s.Command = "  " }), `script "A": command is required`},
		{"mode", with(func(s *settings.Script) { s.Mode = "x" }), `script "A": unknown run mode "x"`},
		{"event", with(func(s *settings.Script) { s.Event = "onNothing" }), `script "A": unknown event "onNothing"`},
		{"input in command", with(func(s *settings.Script) { s.Event = "afterCommit"; s.Command = "x {UserInput}" }), `script "A": scripts run on an event cannot use {UserInput}`},
		{"input in args", with(func(s *settings.Script) { s.Event = "beforePush"; s.Arguments = "{UserInput}" }), `script "A": scripts run on an event cannot use {UserInput}`},
		{"quote", with(func(s *settings.Script) { s.Arguments = `"a` }), `script "A": unterminated quote in arguments`},
	}
	for _, c := range cases {
		if err := Validate(c.list); err == nil || err.Error() != c.want {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	good := []settings.Script{ok(), {ID: "2", Name: "B", Command: "y", Mode: "background", Event: "afterSubmoduleUpdate", Arguments: "'a b' {sHash}"},
		{ID: "3", Name: "C", Command: "z", Mode: "progress", Shell: true, Arguments: `"ignored`}}
	if err := Validate(good); err != nil {
		t.Errorf("valid list: %v", err)
	}
	if err := Validate(nil); err != nil {
		t.Errorf("nil list: %v", err)
	}
}

func TestEventsAndVarNames(t *testing.T) {
	if len(Events) != 11 || Events[0] != "beforeCommit" || Events[10] != "afterSubmoduleUpdate" {
		t.Errorf("Events = %q", Events)
	}
	if len(VarNames) != 20 || VarNames[0] != "WorkingDir" || VarNames[19] != "UserInput" {
		t.Errorf("VarNames = %q", VarNames)
	}
	seen := map[string]bool{}
	for _, n := range VarNames {
		if seen[n] {
			t.Errorf("duplicate var %s", n)
		}
		seen[n] = true
	}
}

func TestForEvent(t *testing.T) {
	list := []settings.Script{
		{ID: "1", Name: "A", Enabled: true, Event: "afterCommit"},
		{ID: "2", Name: "B", Enabled: false, Event: "afterCommit"},
		{ID: "3", Name: "C", Enabled: true, Event: "beforeCommit"},
		{ID: "4", Name: "D", Enabled: true, Event: "afterCommit"},
		{ID: "5", Name: "E", Enabled: true},
	}
	got := ForEvent(list, "afterCommit")
	if len(got) != 2 || got[0].Name != "A" || got[1].Name != "D" {
		t.Errorf("ForEvent = %+v", got)
	}
	if got := ForEvent(list, "beforePush"); got == nil || len(got) != 0 {
		t.Errorf("none = %#v", got)
	}
}

func TestRunBeforeAndAfter(t *testing.T) {
	skipWindows(t)
	isolate(t)
	cmdlog.Clear()
	root := t.TempDir()
	sh := func(id, name, event, cmd string, enabled bool) settings.Script {
		return settings.Script{ID: id, Name: name, Event: event, Command: cmd, Shell: true, Mode: "progress", Enabled: enabled}
	}
	list := []settings.Script{
		sh("1", "S1", "beforeCommit", "touch ran1", true),
		sh("2", "Off", "beforeCommit", "touch ran-off", false),
		sh("3", "Other", "afterCommit", "touch ran-other", true),
		sh("4", "S2", "beforeCommit", "echo bad {sMessage}; exit 1", true),
		sh("5", "S3", "beforeCommit", "touch ran3", true),
	}
	var lines []string
	err := RunBefore(context.Background(), list, "beforeCommit", root, map[string][]string{"sMessage": {"x y"}}, func(l string) { lines = append(lines, l) })
	if err == nil || !strings.Contains(err.Error(), `script "S2" (beforeCommit) failed with exit code 1`) || !strings.Contains(err.Error(), "bad x y") {
		t.Fatalf("err = %v", err)
	}
	exists := func(n string) bool { _, err := os.Stat(filepath.Join(root, n)); return err == nil }
	if !exists("ran1") {
		t.Error("first script did not run")
	}
	for _, n := range []string{"ran-off", "ran-other", "ran3"} {
		if exists(n) {
			t.Errorf("%s ran", n)
		}
	}
	if !reflect.DeepEqual(lines, []string{"bad x y"}) {
		t.Errorf("progress lines = %q", lines)
	}
	if err := RunBefore(context.Background(), list[:1], "beforeCommit", root, nil, nil); err != nil {
		t.Errorf("passing script: %v", err)
	}
	if err := RunBefore(context.Background(), list, "beforeFetch", root, nil, nil); err != nil {
		t.Errorf("no scripts for event: %v", err)
	}

	// Cancelling stops the chain with ErrCancelled.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	slow := []settings.Script{sh("9", "Slow", "beforePush", "sleep 30", true)}
	if err := RunBefore(ctx, slow, "beforePush", root, nil, nil); !errors.Is(err, git.ErrCancelled) {
		t.Errorf("cancelled: %v", err)
	}

	done := make(chan Done, 4)
	StartAfter(context.Background(), list, "afterCommit", root, nil, func(d Done) { done <- d })
	select {
	case d := <-done:
		if d.Name != "Other" || d.Event != "afterCommit" || d.ExitCode != 0 || d.Err != nil {
			t.Errorf("done = %+v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("onDone not called")
	}
	select {
	case d := <-done:
		t.Errorf("onDone called twice: %+v", d)
	case <-time.After(200 * time.Millisecond):
	}
	if !exists("ran-other") {
		t.Error("after script did not run")
	}
	// A broken script reports Err.
	broken := []settings.Script{{ID: "7", Name: "Broken", Event: "afterPull", Command: "no-such-program-xyz", Enabled: true}}
	StartAfter(context.Background(), broken, "afterPull", root, nil, func(d Done) { done <- d })
	select {
	case d := <-done:
		if d.Err == nil || d.Name != "Broken" {
			t.Errorf("broken = %+v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("onDone not called for broken script")
	}
}

func TestStartAfterRunsInOrder(t *testing.T) {
	skipWindows(t)
	isolate(t)
	root := t.TempDir()
	mk := func(id, cmd string) settings.Script {
		return settings.Script{ID: id, Name: "S" + id, Event: "afterCommit", Command: cmd, Shell: true, Mode: "background", Enabled: true}
	}
	list := []settings.Script{mk("1", "sleep 0.3; echo 1 >> out"), mk("2", "echo 2 >> out")}
	done := make(chan Done, 2)
	StartAfter(context.Background(), list, "afterCommit", root, nil, func(d Done) { done <- d })
	for _, want := range []string{"S1", "S2"} {
		select {
		case d := <-done:
			if d.Name != want || d.Err != nil {
				t.Fatalf("done = %+v, want %s", d, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("onDone not called")
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "out")); string(b) != "1\n2\n" {
		t.Errorf("out = %q", b)
	}
}

// BuildCommand never starts a process: on Windows it assumes Windows PowerShell 5.1.
func TestBuildCommandAssumesPowerShell51(t *testing.T) {
	script := settings.Script{Name: "T", Shell: true, Command: "git log {sMessage}"}
	if _, err := BuildCommand("windows", script, map[string][]string{"sMessage": {`a"b`}}, `C:\r`); err == nil {
		t.Error("quote accepted without a PowerShell 7.3 host")
	}
	if c, err := BuildCommand("windows", script, map[string][]string{"sMessage": {"ok"}}, `C:\r`); err != nil || c.Name != "powershell.exe" {
		t.Errorf("%+v, %v", c, err)
	}
	if h := HostFor("linux"); h != (PSHost{}) {
		t.Errorf("HostFor(linux) = %+v", h)
	}
}

func TestPowerShellWholeWord(t *testing.T) {
	host := PSHost{Name: "powershell.exe", Version: ""}
	three := map[string][]string{"sBranch": {"a", "sh", "evil.sh"}}
	text := func(cmd string) (string, []string) {
		c, err := bwin(host, settings.Script{Name: "T", Shell: true, Command: cmd}, three, `C:\r`)
		if err != nil {
			t.Fatal(err)
		}
		return decodeCommand(t, c), c.Env
	}
	if got, _ := text("git show {sBranch}"); got != "git show @(${env:CONSEN_SBRANCH_1}, ${env:CONSEN_SBRANCH_2}, ${env:CONSEN_SBRANCH_3})" {
		t.Errorf("whole word: %q", got)
	}
	got, env := text("git show --x={sBranch}; $b={sBranch}")
	if got != "git show --x=${env:CONSEN_SBRANCH}; $b=${env:CONSEN_SBRANCH}" || !reflect.DeepEqual(env, []string{"CONSEN_SBRANCH=a sh evil.sh"}) {
		t.Errorf("part of a word: %q %q", got, env)
	}
}
