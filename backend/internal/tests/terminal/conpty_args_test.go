package terminaltests

import (
	"errors"
	"os/exec"
	"testing"
	"unicode/utf16"

	. "consen-scribble/internal/terminal"
)

func decodeBlock(t *testing.T, b []uint16) []string {
	t.Helper()
	if len(b) < 2 || b[len(b)-1] != 0 || b[len(b)-2] != 0 {
		t.Fatalf("block does not end with a double NUL: %v", b)
	}
	var out []string
	start := 0
	for i := 0; i < len(b)-1; i++ {
		if b[i] == 0 {
			if i > start {
				out = append(out, string(utf16.Decode(b[start:i])))
			}
			start = i + 1
		}
	}
	return out
}

func TestEnvBlockSortsCaseInsensitively(t *testing.T) {
	b, err := EnvBlock([]string{"b=2", "A=1", "=C:=C:\\x", "Zed=3", "alpha=0"})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeBlock(t, b)
	want := []string{"=C:=C:\\x", "A=1", "alpha=0", "b=2", "Zed=3"}
	if len(got) != len(want) {
		t.Fatalf("got %q want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q want %q", got, want)
		}
	}
}

func TestEnvBlockEncodesUTF16(t *testing.T) {
	b, err := EnvBlock([]string{"NAME=héllo 😀"})
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeBlock(t, b); len(got) != 1 || got[0] != "NAME=héllo 😀" {
		t.Fatalf("got %q", got)
	}
}

func TestEnvBlockEmptyIsDoubleNUL(t *testing.T) {
	b, err := EnvBlock([]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 2 || b[0] != 0 || b[1] != 0 {
		t.Fatalf("got %v", b)
	}
}

func TestEnvBlockRejectsNUL(t *testing.T) {
	if _, err := EnvBlock([]string{"A=1\x00B=2"}); err == nil {
		t.Fatal("a NUL inside an entry must be refused")
	}
}

func TestEnvBlockNilInherits(t *testing.T) {
	b, err := EnvBlock(nil)
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Fatalf("nil env must stay nil (inherit), got %v", b)
	}
}

func TestEnvBlockRejectsEntriesWithoutEquals(t *testing.T) {
	_, err := EnvBlock([]string{"NOEQUALS"})
	if err == nil {
		t.Fatal("an entry without = must be refused")
	}
	var e *InvalidEnvError
	if !errors.As(err, &e) {
		t.Fatalf("got %T", err)
	}
}

func TestConsoleCoordClamps(t *testing.T) {
	for _, c := range []struct {
		in         Size
		cols, rows int16
	}{
		{Size{}, 80, 24},
		{Size{Cols: 120, Rows: 30}, 120, 30},
		{Size{Cols: 1, Rows: 0}, 2, 1},
		{Size{Cols: 99999, Rows: 99999}, 1000, 500},
	} {
		x, y := ConsoleCoord(c.in)
		if x != c.cols || y != c.rows {
			t.Errorf("%v: got %d,%d want %d,%d", c.in, x, y, c.cols, c.rows)
		}
	}
}

func TestResolveShellPath(t *testing.T) {
	found := func(string) (string, error) { return `C:\Tools\pwsh.exe`, nil }
	missing := func(string) (string, error) { return "", exec.ErrNotFound }
	for _, c := range []struct {
		name, shell, root string
		look              func(string) (string, error)
		want              string
	}{
		{"directory part kept", `C:\x\sh.exe`, "", missing, `C:\x\sh.exe`},
		{"slash kept", "/x/sh", "", missing, "/x/sh"},
		{"bare found", "pwsh.exe", "", found, `C:\Tools\pwsh.exe`},
		{"bare missing uses SystemRoot", "cmd.exe", `D:\Win\`, missing, `D:\Win\System32\cmd.exe`},
		{"bare missing default root", "cmd.exe", "", missing, `C:\Windows\System32\cmd.exe`},
	} {
		if got := ResolveShellPath(c.shell, c.look, c.root); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
