package editortests

import (
	. "consen-scribble/internal/editor"

	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if IsHelperInvocation(os.Args[1:]) {
		os.Exit(RunHelper(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// runHelper runs the helper as a child process and returns its exit code.
func runHelper(t *testing.T, env []string, file string) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], HelperFlag, file)
	cmd.Env = append(os.Environ(), env...)
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	t.Fatalf("run helper: %v", err)
	return -1
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIsHelperInvocation(t *testing.T) {
	if !IsHelperInvocation([]string{HelperFlag, "/x/COMMIT_EDITMSG"}) {
		t.Error("flag + file should be a helper invocation")
	}
	for _, args := range [][]string{{HelperFlag}, {"Enter passphrase for key '/k':"}, {}} {
		if IsHelperInvocation(args) {
			t.Errorf("%q should not be a helper invocation", args)
		}
	}
}

func TestShellQuote(t *testing.T) {
	cases := map[string]string{
		`/a b/c`:                 `'/a b/c'`,
		`it's`:                   `'it'\''s'`,
		`C:\Program Files\x.exe`: `'C:\Program Files\x.exe'`,
	}
	for in, want := range cases {
		if got := ShellQuote(in); got != want {
			t.Errorf("ShellQuote(%q) = %q, want %q", in, got, want)
		}
	}
	if got := EditorCommand("/a b"); got != `'/a b' --consen-git-editor` {
		t.Errorf("EditorCommand = %q", got)
	}
}

func TestSplitComments(t *testing.T) {
	msg, comments := SplitComments("# This is a combination of 2 commits.\n# This is the 1st commit message:\n\nfirst\n\n# This is the commit message #2:\n\n# squash! first\n\nextra\n\n# Please enter the commit message\n")
	if msg != "first\n\nextra" {
		t.Errorf("message = %q", msg)
	}
	if !strings.Contains(comments, "combination of 2 commits") {
		t.Errorf("comments = %q", comments)
	}
	msg, comments = SplitComments("subj\n# ------------------------ >8 ------------------------\n+diff\n")
	if msg != "subj" {
		t.Errorf("scissors message = %q", msg)
	}
	if !strings.Contains(comments, "+diff") {
		t.Errorf("scissors comments = %q", comments)
	}
	if msg, _ := SplitComments("a\r\nb\r\n"); msg != "a\nb" {
		t.Errorf("crlf message = %q", msg)
	}
	if msg, _ := SplitComments("  #kept\nx"); msg != "  #kept\nx" {
		t.Errorf("indented hash message = %q", msg)
	}
}

func TestLastDone(t *testing.T) {
	gitDir := t.TempDir()
	done := filepath.Join(gitDir, "rebase-merge", "done")
	cases := []struct{ content, action, hash, arg string }{
		{"pick aaa\nreword bbb subj\n", "reword", "bbb", ""},
		{"fixup -C ccc # x\n", "fixup", "ccc", "-C"},
		{"exec make test\n", "exec", "", "make test"},
	}
	for _, c := range cases {
		write(t, done, c.content)
		a, h, arg := LastDone(gitDir)
		if a != c.action || h != c.hash || arg != c.arg {
			t.Errorf("LastDone(%q) = (%q,%q,%q), want (%q,%q,%q)", c.content, a, h, arg, c.action, c.hash, c.arg)
		}
	}
	if a, h, arg := LastDone(t.TempDir()); a != "" || h != "" || arg != "" {
		t.Errorf("missing done = (%q,%q,%q)", a, h, arg)
	}
}

func TestHelperSequenceModes(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "rebase-merge", "git-rebase-todo")
	prepared := filepath.Join(d, "prepared")
	write(t, prepared, "reword b\n")

	write(t, file, "pick a\n")
	if code := runHelper(t, []string{EnvSeqTodo + "=" + prepared}, file); code != 0 {
		t.Fatalf("seq todo exit = %d", code)
	}
	if got := read(t, file); got != "reword b\n" {
		t.Errorf("todo = %q", got)
	}

	write(t, file, "pick a\n")
	capture := filepath.Join(d, "capture")
	if code := runHelper(t, []string{EnvSeqCapture + "=" + capture}, file); code != 1 {
		t.Fatalf("capture exit = %d", code)
	}
	if got := read(t, capture); got != "pick a\n" {
		t.Errorf("capture = %q", got)
	}

	if code := runHelper(t, []string{EnvSeqTodo + "=", EnvSeqCapture + "="}, file); code != 1 {
		t.Errorf("no env exit = %d", code)
	}
}

func TestHelperMessageModes(t *testing.T) {
	d := t.TempDir()
	hash := strings.Repeat("a", 40)
	file := filepath.Join(d, "COMMIT_EDITMSG")
	done := filepath.Join(d, "rebase-merge", "done")
	preset := filepath.Join(d, "preset")
	write(t, filepath.Join(preset, hash), "#12 new ✓\n\n-body\n")
	env := []string{EnvMsgPreset + "=" + preset, EnvSock + "="}

	write(t, done, "reword "+hash+"\n")
	write(t, file, "old\n\n# c\n")
	if code := runHelper(t, env, file); code != 0 {
		t.Fatalf("preset exit = %d", code)
	}
	if got := read(t, file); got != "#12 new ✓\n\n-body\n" {
		t.Errorf("preset message = %q", got)
	}

	write(t, file, "old\n\n# c\n")
	if code := runHelper(t, []string{EnvMsgPreset + "=" + t.TempDir(), EnvSock + "="}, file); code != 1 {
		t.Fatalf("no preset and no socket exit = %d, want 1", code)
	}
	if got := read(t, file); got != "old\n\n# c\n" {
		t.Errorf("file changed: %q", got)
	}

	write(t, done, "pick "+hash+"\n")
	write(t, file, "old\n\n# c\n")
	if code := runHelper(t, env, file); code != 0 {
		t.Fatalf("pick exit = %d", code)
	}
	if got := read(t, file); got != "old\n" {
		t.Errorf("pick message = %q", got)
	}
}

func TestHelperUnreachableServerFails(t *testing.T) {
	d := t.TempDir()
	hash := strings.Repeat("a", 40)
	file := filepath.Join(d, "COMMIT_EDITMSG")
	write(t, file, "old\n")
	write(t, filepath.Join(d, "rebase-merge", "done"), "reword "+hash+"\n")
	env := []string{EnvSock + "=" + filepath.Join(d, "nope.sock"), EnvToken + "=x", EnvMsgPreset + "="}
	if code := runHelper(t, env, file); code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	if got := read(t, file); got != "old\n" {
		t.Errorf("file changed: %q", got)
	}
}
