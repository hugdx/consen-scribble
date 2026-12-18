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
	if got := ExpandText("{sMessage}|{cHash}", vars); got != "{cHash}|h" {
		t.Errorf("plain = %q", got)
	}
	if got := ExpandText("{sHashes}", vars); got != "a b" {
		t.Errorf("joined = %q", got)
	}
	if got := ExpandText("[{sTag}] {nope}", vars); got != "[] {nope}" {
		t.Errorf("zero values plain = %q", got)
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

func TestPSCheckValue(t *testing.T) {
	if PSCheckValue("7.4.1", "b&calc") != PSBatchMeta || PSCheckValue("", `a"b`) != PSQuoteOrBackslash ||
		PSCheckValue("", `a"&`) != PSBatchMeta || PSCheckValue("7.3.0", `a"b`) != PSOK {
		t.Error("PSCheckValue classes are wrong")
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
	if c, _ = BuildCommand("linux", settings.Script{Command: `echo "$CONSEN_STAG"`, Shell: true}, map[string][]string{"sTag": {"v 1"}}, "/r"); c.Name != "/bin/sh" ||
		!reflect.DeepEqual(c.Args, []string{"-c", `echo "$CONSEN_STAG"`}) || c.Display != `sh -c echo "$CONSEN_STAG"` {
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
		sh("4", "S2", "beforeCommit", `echo bad "$CONSEN_SMESSAGE"; exit 1`, true),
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
	script := settings.Script{Name: "T", Shell: true, Command: "git log $env:CONSEN_SMESSAGE"}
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

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		m[k] = v
	}
	return m
}

func TestShellEnvContract(t *testing.T) {
	vars := map[string][]string{"sMessage": {"a'b"}, "sHashes": {"h1", "h2 x", ""}, "UserInput": {"in"}, "sTag": nil}
	c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: `echo "$CONSEN_SMESSAGE" "$consen_shashes" "$CONSEN_STAG"`}, vars, "/r")
	if err != nil {
		t.Fatal(err)
	}
	m := envMap(c.Env)
	want := map[string]string{
		"CONSEN_SMESSAGE": "a'b", "CONSEN_SMESSAGE_COUNT": "1", "CONSEN_SMESSAGE_1": "a'b",
		"CONSEN_SHASHES": "h1\nh2 x\n", "CONSEN_SHASHES_COUNT": "3", "CONSEN_SHASHES_1": "h1", "CONSEN_SHASHES_2": "h2 x", "CONSEN_SHASHES_3": "",
		"CONSEN_STAG": "", "CONSEN_STAG_COUNT": "0",
	}
	for k, v := range want {
		if got, ok := m[k]; !ok || got != v {
			t.Errorf("%s = %q (set %v), want %q", k, got, ok, v)
		}
	}
	// Only the variables the script text names are exported; CONSEN_SHASH is
	// a substring of CONSEN_SHASHES, so sHash is exported too (fail safe).
	for _, n := range VarNames {
		e := "CONSEN_" + strings.ToUpper(n)
		named := strings.Contains(strings.ToLower(c.Display), strings.ToLower(e))
		for _, k := range []string{e, e + "_COUNT"} {
			if _, ok := m[k]; ok != named {
				t.Errorf("%s exported = %v, named in script = %v", k, ok, named)
			}
		}
	}
	if _, ok := m["CONSEN_USERINPUT"]; ok {
		t.Error("CONSEN_USERINPUT exported for a script that does not name it")
	}
	if _, ok := m["CONSEN_STAG_1"]; ok {
		t.Error("CONSEN_STAG_1 set for a variable without values")
	}
	// No shell: values travel as argv, nothing is exported.
	c, err = BuildCommand("linux", settings.Script{Name: "T", Command: "echo", Arguments: "{sMessage} $CONSEN_SMESSAGE"}, vars, "/r")
	if err != nil || len(c.Env) != 0 || !reflect.DeepEqual(c.Args, []string{"a'b", "$CONSEN_SMESSAGE"}) {
		t.Errorf("no-shell: %+v, %v", c, err)
	}
}

func TestShellEnvStaysSmall(t *testing.T) {
	skipWindows(t)
	isolate(t)
	big := make([]string, 5000)
	for i := range big {
		big[i] = strings.Repeat("0123456789abcdef", 4) // 64-char hashes: ~320 KB joined, ~640 KB with _n copies
	}
	vars := map[string][]string{"sHashes": big, "sHash": big[:1]}
	for _, s := range []settings.Script{
		{Name: "T", Shell: true, Command: `echo ok`},
		{Name: "T", Command: "echo", Arguments: "ok"},
	} {
		c, err := BuildCommand("linux", s, vars, "/r")
		if err != nil {
			t.Fatal(err)
		}
		total := 0
		for _, e := range c.Env {
			total += len(e)
		}
		if len(c.Env) != 0 {
			t.Errorf("%+v: %d env entries (%d bytes) for a script that names none", s, len(c.Env), total)
		}
		res, err := Run(context.Background(), c, t.TempDir(), nil)
		if err != nil || res.ExitCode != 0 || strings.TrimSpace(res.Output) != "ok" {
			t.Errorf("%+v: res = %+v, err = %v", s, res, err)
		}
	}
}

func TestShellEnvRoundTrip(t *testing.T) {
	skipWindows(t)
	isolate(t)
	t.Setenv("CONSEN_SMESSAGE", "inherited") // an inherited value must not win
	for name, path := range shells(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "evil.sh"), []byte("touch pwned\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			run := func(script string, vars map[string][]string) string {
				t.Helper()
				c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: script}, vars, dir)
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
			templates := []struct {
				tpl  string
				want func(v string) string
			}{
				{`printf '%s' "$CONSEN_SMESSAGE"`, func(v string) string { return v }},
				{`printf '%s' "fix: $CONSEN_SMESSAGE"`, func(v string) string { return "fix: " + v }},
				{`printf '<%s>' a "$CONSEN_SMESSAGE" b`, func(v string) string { return "<a><" + v + "><b>" }},
				{"cat <<EOF\n$CONSEN_SMESSAGE\nEOF", func(v string) string { return v + "\n" }},
				{`printf '%s' "$(printf '%s' "$CONSEN_SMESSAGE")"`, func(v string) string { return strings.TrimRight(v, "\n") }},
				{`x="$CONSEN_SMESSAGE"; printf '%s' "$x"`, func(v string) string { return v }},
				{`[ "$CONSEN_SMESSAGE" = zzz ] || printf '%s' "$CONSEN_SMESSAGE_1"`, func(v string) string { return v }},
				{`printf '%s' "$CONSEN_SMESSAGE_COUNT"`, func(string) string { return "1" }},
			}
			for _, tc := range templates {
				for _, v := range nasty {
					if got := run(tc.tpl, map[string][]string{"sMessage": {v}}); got != tc.want(v) {
						t.Errorf("template %q, value %q: got %q, want %q", tc.tpl, v, got, tc.want(v))
					}
				}
			}
			branches := map[string][]string{"sBranch": {"a", "sh", "evil.sh"}}
			for tpl, want := range map[string]string{
				`for b in "$CONSEN_SBRANCH_1" "$CONSEN_SBRANCH_2" "$CONSEN_SBRANCH_3"; do printf '<%s>' "$b"; done`:                        "<a><sh><evil.sh>",
				`printf '%s\n' "$CONSEN_SBRANCH" | while IFS= read -r b; do printf '<%s>' "$b"; done`:                                      "<a><sh><evil.sh>",
				`i=1; while [ "$i" -le "$CONSEN_SBRANCH_COUNT" ]; do eval v=\"\$CONSEN_SBRANCH_$i\"; printf '<%s>' "$v"; i=$((i+1)); done`: "<a><sh><evil.sh>",
				`B="$CONSEN_SBRANCH"; echo "$B"`:                     "a\nsh\nevil.sh\n",
				`printf '%s|%s' "$CONSEN_STAG" "$CONSEN_STAG_COUNT"`: "|0",
			} {
				if got := run(tpl, branches); got != want {
					t.Errorf("%q = %q, want %q", tpl, got, want)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
				t.Fatal("a value was executed: pwned exists")
			}
		})
	}
}

func TestShellRefusesPlaceholders(t *testing.T) {
	msg := func(v, env string) string {
		return `script "T": shell scripts use environment variables instead of {` + v + `}; write "$CONSEN_` + env + `" (sh) or $env:CONSEN_` + env + ` (PowerShell)`
	}
	cases := []struct{ tpl, want string }{
		{`echo {sMessage}`, msg("sMessage", "SMESSAGE")},
		{`echo "{sMessage}"`, msg("sMessage", "SMESSAGE")},
		{`echo '{sMessage}'`, msg("sMessage", "SMESSAGE")},
		{"cat <<EOF\n{sMessage}\nEOF", msg("sMessage", "SMESSAGE")},
		{"cat <<'EOF'\n{sMessage}\nEOF", msg("sMessage", "SMESSAGE")},
		{`a[{sMessage}]=1`, msg("sMessage", "SMESSAGE")},
		{"echo \\\n{sMessage}", msg("sMessage", "SMESSAGE")},
		{`> {sBranch}`, msg("sBranch", "SBRANCH")},
		{`echo {UserInput}`, msg("UserInput", "USERINPUT")},
		{`echo {WorkingDir}`, msg("WorkingDir", "WORKINGDIR")},
		{`Write-Output '{cHash}'`, msg("cHash", "CHASH")},
	}
	for _, c := range cases {
		for _, goos := range []string{"linux", "windows"} {
			if _, err := BuildCommand(goos, settings.Script{Name: "T", Shell: true, Command: c.tpl}, nil, "/r"); err == nil || err.Error() != c.want {
				t.Errorf("Build %s %q: err = %v", goos, c.tpl, err)
			}
		}
		err := Validate([]settings.Script{{ID: "1", Name: "T", Mode: "progress", Shell: true, Command: c.tpl}})
		if err == nil || err.Error() != c.want {
			t.Errorf("Validate %q: err = %v", c.tpl, err)
		}
	}
	// Not placeholders: unknown names, shell and awk braces, env references.
	for _, tpl := range []string{`echo ${HOME} {nope} "$CONSEN_SMESSAGE"`, `awk '{print $1}' f`, `echo {a,b} {1..3}`, `Write-Output $env:CONSEN_SMESSAGE`} {
		if _, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: tpl}, nil, "/r"); err != nil {
			t.Errorf("%q refused: %v", tpl, err)
		}
	}
	// Event scripts have no user input, in shell mode either.
	err := Validate([]settings.Script{{ID: "1", Name: "A", Mode: "progress", Shell: true, Event: "afterCommit", Command: `echo "$consen_userinput"`}})
	if err == nil || err.Error() != `script "A": scripts run on an event cannot use {UserInput}` {
		t.Errorf("event + CONSEN_USERINPUT: %v", err)
	}
}

func TestNULValueRefused(t *testing.T) {
	vars := map[string][]string{"sMessage": {"a\x00b"}}
	for _, s := range []settings.Script{
		{Name: "T", Shell: true, Command: `echo "$CONSEN_SMESSAGE"`},
		{Name: "T", Command: "echo", Arguments: "{sMessage}"},
		{Name: "T", Command: "ec{sMessage}ho"},
	} {
		_, err := BuildCommand("linux", s, vars, "/r")
		if err == nil || err.Error() != `script "T": a variable value contains a NUL byte` {
			t.Errorf("%+v: err = %v", s, err)
		}
	}
	// A NUL value the script does not use is not exported and does not matter.
	for _, s := range []settings.Script{
		{Name: "T", Shell: true, Command: `echo "$CONSEN_CHASH"`},
		{Name: "T", Command: "echo"},
		{Name: "T", Command: "echo", Arguments: "{cHash}"},
	} {
		if _, err := BuildCommand("linux", s, vars, "/r"); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
}

// bwin builds a Windows shell command for a given PowerShell host.
func TestWindowsShellText(t *testing.T) {
	host := PSHost{Name: "powershell.exe"}
	c, err := bwin(host, settings.Script{Name: "T", Shell: true, Command: "Write-Output $env:CONSEN_SMESSAGE"},
		map[string][]string{"sMessage": {"a'b"}}, `C:\r`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "powershell.exe" || len(c.Args) != 6 || !reflect.DeepEqual(c.Args[:5], []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand"}) {
		t.Fatalf("command = %+v", c)
	}
	if got := decodeCommand(t, c); got != "Write-Output $env:CONSEN_SMESSAGE" {
		t.Errorf("decoded = %q", got)
	}
	if c.Display != "powershell Write-Output $env:CONSEN_SMESSAGE" || envMap(c.Env)["CONSEN_SMESSAGE"] != "a'b" {
		t.Errorf("Display = %q, Env = %q", c.Display, c.Env)
	}
}

func TestWindowsPowerShellHosts(t *testing.T) {
	const evil = `x" --output=C:\evil "y`
	script := settings.Script{Name: "T", Shell: true, Command: "git log $env:CONSEN_SMESSAGE"}
	vars := map[string][]string{"sMessage": {evil}}
	host := PSHost{Name: "pwsh", Version: "7.4.1"}
	c, err := bwin(host, script, vars, `C:\r`)
	if err != nil || c.Name != "pwsh" {
		t.Fatalf("pwsh 7.4: %+v, %v", c, err)
	}
	if got := decodeCommand(t, c); got != "$PSNativeCommandArgumentPassing = 'Standard'; git log $env:CONSEN_SMESSAGE" {
		t.Errorf("text = %q", got)
	}
	if envMap(c.Env)["CONSEN_SMESSAGE"] != evil {
		t.Errorf("Env = %q", c.Env)
	}
	const msg = `script "T": CONSEN_SMESSAGE contains a double quote or a trailing backslash, which Windows PowerShell 5.1 cannot pass safely; install PowerShell 7.3+`
	for _, h := range []PSHost{{Name: "powershell.exe"}, {Name: "pwsh", Version: "7.2.5"}} {
		for _, v := range []string{evil, `a"b`, `C:\dir\`} {
			if _, err := bwin(h, script, map[string][]string{"sMessage": {v}}, `C:\r`); err == nil || err.Error() != msg {
				t.Errorf("%v %q: err = %v", h, v, err)
			}
		}
		// Any spelling of the name counts, and so does a longer name (fail safe).
		for _, cmd := range []string{"git log $ENV:consen_smessage", `git log ${env:CONSEN_SMESSAGE}`, "git log $env:CONSEN_SMESSAGE_1"} {
			if _, err := bwin(h, settings.Script{Name: "T", Shell: true, Command: cmd}, vars, `C:\r`); err == nil {
				t.Errorf("%v %q: not refused", h, cmd)
			}
		}
		c, err := bwin(h, script, map[string][]string{"sMessage": {`C:\a\b ‘x’`}}, `C:\r`)
		if err != nil || c.Name != h.Name {
			t.Errorf("%v safe value: %+v, %v", h, c, err)
		} else if got := decodeCommand(t, c); got != "git log $env:CONSEN_SMESSAGE" {
			t.Errorf("%v: text = %q", h, got)
		}
		// A variable the script does not reference is not checked.
		if _, err := bwin(h, settings.Script{Name: "T", Shell: true, Command: "git log"}, vars, `C:\r`); err != nil {
			t.Errorf("unreferenced value refused: %v", err)
		}
	}
}

func TestWindowsRefusesBatchMetacharacters(t *testing.T) {
	script := settings.Script{Name: "T", Shell: true, Command: "npm run $env:CONSEN_SMESSAGE"}
	for _, h := range []PSHost{{Name: "powershell.exe"}, {Name: "pwsh", Version: "7.4.1"}} {
		for _, v := range []string{"b&calc", "a|b", "a<b", "a>b", "a^b", "%PATH%", "hi!"} {
			_, err := bwin(h, script, map[string][]string{"sMessage": {v}}, `C:\r`)
			if err == nil || err.Error() != `script "T": CONSEN_SMESSAGE contains a character (& | < > ^ % !) that Windows batch files can execute; it cannot be passed in shell mode` {
				t.Errorf("%v %q: err = %v", h, v, err)
			}
		}
		if _, err := bwin(h, script, map[string][]string{"sMessage": {"fine; (really) {x}"}}, `C:\r`); err != nil {
			t.Errorf("%v: %v", h, err)
		}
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
	script := "[Console]::Out.Write([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($env:CONSEN_SMESSAGE)))"
	for _, v := range nasty {
		host := HostFor("windows")
		c, err := BuildCommandWith("windows", settings.Script{Name: "T", Shell: true, Command: script},
			map[string][]string{"sMessage": {v}}, dir, host)
		if err != nil && PSCheckValue(host.Version, v) != PSOK {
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

func TestRunBeforeTimeoutNamesScript(t *testing.T) {
	skipWindows(t)
	isolate(t)
	root := t.TempDir()
	list := []settings.Script{{ID: "1", Name: "slowpoke", Enabled: true, Command: "sleep 5", Shell: true, Mode: "progress", Event: "beforeCommit"}}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := RunBefore(ctx, list, "beforeCommit", root, nil, nil)
	var te *TimeoutError
	if !errors.As(err, &te) || te.Name != "slowpoke" || te.Event != "beforeCommit" {
		t.Fatalf("want *TimeoutError for slowpoke, got %T %v", err, err)
	}
	if want := `script "slowpoke" timed out`; err.Error() != want {
		t.Fatalf("message %q, want %q", err.Error(), want)
	}
	// A plain cancel stays a cancel.
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel2() }()
	if err := RunBefore(ctx2, list, "beforeCommit", root, nil, nil); !errors.Is(err, git.ErrCancelled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestRunRedactsStreamedLines(t *testing.T) {
	skipWindows(t)
	isolate(t)
	c := Command{Name: "/bin/sh", Args: []string{"-c", "echo https://u:s3cret@h/x"}, Display: "echo"}
	var lines []string
	if _, err := Run(context.Background(), c, t.TempDir(), func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || strings.Contains(lines[0], "s3cret") || !strings.Contains(lines[0], "h/x") {
		t.Fatalf("lines %q", lines)
	}
}

func TestRunLogRedactsCredentials(t *testing.T) {
	skipWindows(t)
	isolate(t)
	cmdlog.Clear()
	c, err := BuildCommand("linux", settings.Script{Name: "T", Shell: true, Command: "echo https://u:s3cret@h/x; exit 1"}, nil, "/r")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), c, t.TempDir(), nil)
	if err != nil || res.ExitCode != 1 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	n := 0
	for _, e := range cmdlog.Since(0).Entries {
		if e.Kind != "script" {
			continue
		}
		n++
		if !strings.Contains(e.Output, "h/x") || strings.Contains(strings.Join(e.Args, " "), "s3cret") || strings.Contains(e.Output, "s3cret") {
			t.Errorf("entry = %+v", e)
		}
	}
	if n != 1 {
		t.Errorf("script entries = %d", n)
	}
}

func TestTail(t *testing.T) {
	if Tail("abc", 5) != "abc" || Tail("abcdef", 3) != "def" || Tail("abc", 0) != "" {
		t.Fatal("ascii")
	}
	got := Tail("aố", 3) // ố is 3 bytes; the cut lands inside it
	if got != "ố" || !utf8.ValidString(got) {
		t.Fatalf("%q", got)
	}
	if got := Tail("ốx", 2); got != "x" {
		t.Fatalf("%q", got)
	}
}

func TestReportable(t *testing.T) {
	ok := Done{}
	bad := Done{ExitCode: 1}
	failed := Done{Err: errors.New("x")}
	if Reportable(ok, false) || !Reportable(ok, true) || !Reportable(bad, false) || !Reportable(failed, false) {
		t.Fatal("reportable")
	}
}

func TestPullEvents(t *testing.T) {
	for mode, want := range map[string][2]string{"": {"beforePull", "afterPull"}, "rebase": {"beforePull", "afterPull"}, "fetch": {"beforeFetch", "afterFetch"}} {
		b, a := PullEvents(mode)
		if b != want[0] || a != want[1] {
			t.Fatalf("%q: %s %s", mode, b, a)
		}
	}
}

func TestInterpreterTemplatesRefused(t *testing.T) {
	msg := func(name, cmd, v string) string {
		return `script "` + name + `": ` + cmd + ` parses its argument as code; use Run through shell and $CONSEN_` + v + ` instead`
	}
	cases := []struct{ command, args, want string }{
		{"sh", `-c "echo {sMessage}"`, msg("T", "sh", "SMESSAGE")},
		{"/bin/bash", `-c 'echo {cBranch}'`, msg("T", "bash", "CBRANCH")},
		{"zsh", `-c {sHash}`, msg("T", "zsh", "SHASH")},
		{"C:\\tools\\Dash.EXE", `-c {sHash}`, msg("T", "dash", "SHASH")},
		{"ksh", `-x -c {sHash}`, msg("T", "ksh", "SHASH")},
		{"powershell", `-NoProfile -Command "Write-Output {sMessage}"`, msg("T", "powershell", "SMESSAGE")},
		{"pwsh.exe", `-command {sMessage}`, msg("T", "pwsh", "SMESSAGE")},
		{"PWSH", `-COMMAND x {UserInput}`, ""}, // only the argument after -Command is code here
		{"cmd", `/c echo {sMessage}`, msg("T", "cmd", "SMESSAGE")},
		{"cmd.exe", `/K dir x {WorkingDir}`, msg("T", "cmd", "WORKINGDIR")},
		{"cmd", `/C echo a {sHash}`, msg("T", "cmd", "SHASH")},
	}
	for _, c := range cases {
		err := Validate([]settings.Script{{ID: "1", Name: "T", Mode: "progress", Command: c.command, Arguments: c.args}})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s %s: %v", c.command, c.args, err)
			}
			continue
		}
		if err == nil || err.Error() != c.want {
			t.Errorf("%s %s: err = %v, want %q", c.command, c.args, err, c.want)
		}
	}
	// Allowed: no placeholder in the code argument, placeholders as separate data, other programs, shell mode.
	for _, c := range []settings.Script{
		{Command: "sh", Arguments: `-c 'echo "$1"' x {sMessage}`},
		{Command: "sh", Arguments: `./deploy.sh {cBranch}`},
		{Command: "bash", Arguments: `-c "echo hi"`},
		{Command: "python", Arguments: `-c {sMessage}`},
		{Command: "cmd", Arguments: `echo {sMessage}`},
		{Command: "powershell", Arguments: `-File x.ps1 {sMessage}`},
		{Command: "git", Arguments: `log -c {sMessage}`},
		{Command: "sh", Arguments: `-c "echo {nope}"`},
	} {
		c.ID, c.Name, c.Mode = "1", "T", "progress"
		if err := Validate([]settings.Script{c}); err != nil {
			t.Errorf("%s %s: %v", c.Command, c.Arguments, err)
		}
	}
	if err := Validate([]settings.Script{{ID: "1", Name: "T", Mode: "progress", Shell: true, Command: "sh", Arguments: `-c "{x}"`}}); err != nil {
		t.Errorf("shell mode: %v", err)
	}
}
