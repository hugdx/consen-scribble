package terminaltests

import (
	"reflect"
	"testing"

	. "consen-scribble/internal/terminal"
)

type fakeEnv struct {
	env      map[string]string
	exists   map[string]bool
	lookPath map[string]string
}

func (f fakeEnv) lookup() Lookup {
	return Lookup{
		Getenv: func(k string) string { return f.env[k] },
		Exists: func(p string) bool { return f.exists[p] },
		LookPath: func(n string) (string, error) {
			if p, ok := f.lookPath[n]; ok {
				return p, nil
			}
			return "", errNotFound
		},
	}
}

type notFound struct{}

func (notFound) Error() string { return "not found" }

var errNotFound = notFound{}

func TestDefaultShellTable(t *testing.T) {
	const ps = `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
	cases := []struct {
		name  string
		goos  string
		f     fakeEnv
		shell string
		args  []string
	}{
		{"linux SHELL", "linux", fakeEnv{env: map[string]string{"SHELL": "/usr/bin/fish"}, exists: map[string]bool{"/usr/bin/fish": true}}, "/usr/bin/fish", []string{}},
		{"linux relative SHELL falls back to bash", "linux", fakeEnv{env: map[string]string{"SHELL": "fish"}, exists: map[string]bool{"/bin/bash": true, "/bin/sh": true}}, "/bin/bash", []string{}},
		{"linux SHELL missing file falls back to sh", "linux", fakeEnv{env: map[string]string{"SHELL": "/usr/bin/fish"}, exists: map[string]bool{"/bin/sh": true}}, "/bin/sh", []string{}},
		{"darwin empty SHELL", "darwin", fakeEnv{}, "/bin/zsh", []string{"-l"}},
		{"darwin bash", "darwin", fakeEnv{env: map[string]string{"SHELL": "/bin/bash"}, exists: map[string]bool{"/bin/bash": true}}, "/bin/bash", []string{"-l"}},
		{"windows pwsh", "windows", fakeEnv{lookPath: map[string]string{"pwsh.exe": `C:\pwsh\pwsh.exe`}}, `C:\pwsh\pwsh.exe`, []string{"-NoLogo"}},
		{"windows powershell", "windows", fakeEnv{env: map[string]string{"SystemRoot": `C:\Windows`}, exists: map[string]bool{ps: true}}, ps, []string{"-NoLogo"}},
		{"windows ComSpec", "windows", fakeEnv{env: map[string]string{"SystemRoot": `C:\Windows`, "ComSpec": `C:\Windows\System32\cmd.exe`}}, `C:\Windows\System32\cmd.exe`, []string{}},
		{"windows nothing", "windows", fakeEnv{}, "cmd.exe", []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			shell, args := DefaultShell(c.goos, c.f.lookup())
			if shell != c.shell || !reflect.DeepEqual(args, c.args) {
				t.Fatalf("got %q %#v, want %q %#v", shell, args, c.shell, c.args)
			}
		})
	}
}

func TestClampSize(t *testing.T) {
	cases := []struct{ in, want Size }{
		{Size{Cols: 0, Rows: 0}, Size{Cols: 80, Rows: 24}},
		{Size{Cols: 1, Rows: 0}, Size{Cols: 2, Rows: 1}},
		{Size{Cols: 5000, Rows: 9000}, Size{Cols: 1000, Rows: 500}},
		{Size{Cols: 100, Rows: 40}, Size{Cols: 100, Rows: 40}},
	}
	for _, c := range cases {
		if got := ClampSize(c.in); got != c.want {
			t.Errorf("ClampSize(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
