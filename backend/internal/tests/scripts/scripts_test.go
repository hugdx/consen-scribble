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
	"‘s’ ‚t‛", "-n", "ố -x", "", "{cHash}", "'; touch pwned; '", "x\ntouch pwned\n", "\\", "$HOME ${HOME}"}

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
				c, err := BuildCommand("linux", settings.Script{Shell: true, Command: script}, vars, dir)
				if err != nil {
					t.Fatal(err)
				}
				c.Name = path // same -c text under dash and bash
				res, err := Run(context.Background(), c, dir, nil)
				if err != nil || res.ExitCode != 0 {
					t.Fatalf("run %q: %+v, %v", script, res, err)
				}
				return res.Output
			}
			for _, v := range nasty {
				if got := run("printf '%s' {sMessage}", map[string][]string{"sMessage": {v}}); got != v {
					t.Errorf("value %q arrived as %q", v, got)
				}
				// Also as one argument among others, and inside a larger word.
				if got := run("printf '<%s>' a {sMessage} b", map[string][]string{"sMessage": {v}}); got != "<a><"+v+"><b>" {
					t.Errorf("value %q among args arrived as %q", v, got)
				}
			}
			if got := run("printf '<%s>' {sHashes}", map[string][]string{"sHashes": {"a", "b"}}); got != "<a><b>" {
				t.Errorf("two values = %q", got)
			}
			if got := run("printf '<%s>' {sTag}", map[string][]string{}); got != "<>" {
				t.Errorf("zero values = %q", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
				t.Fatal("a value was executed: pwned exists")
			}
		})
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

func TestBuildCommandWindowsEncoded(t *testing.T) {
	c, err := BuildCommand("windows", settings.Script{Shell: true, Command: "Write-Output {sMessage}"},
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
	if got := decodeUTF16LE(t, raw); got != "Write-Output 'a''b'" {
		t.Errorf("decoded = %q", got)
	}
	if c.Display != "powershell Write-Output 'a''b'" {
		t.Errorf("Display = %q", c.Display)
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
		c, err := BuildCommand("windows", settings.Script{Shell: true, Command: script},
			map[string][]string{"sMessage": {v}}, dir)
		if err != nil {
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
		!reflect.DeepEqual(c.Args, []string{"-c", "echo 'v 1'"}) || c.Display != "sh -c echo 'v 1'" {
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
