package terminal

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// Lookup abstracts the environment so DefaultShell can be tested for any OS.
type Lookup struct {
	Getenv   func(string) string
	Exists   func(path string) bool // a regular file
	Stat     func(path string) (fs.FileInfo, error)
	LookPath func(name string) (string, error)
}

// OSLookup reads the real environment and file system.
func OSLookup() Lookup {
	return Lookup{
		Getenv: os.Getenv,
		Exists: func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && fi.Mode().IsRegular()
		},
		Stat:     os.Stat,
		LookPath: exec.LookPath,
	}
}

// ResolveShell turns the stored shell choice into what to run. An empty shell
// means DefaultShell (no checks). Otherwise the file must be a regular file
// and, away from Windows, executable.
func ResolveShell(shell string, args []string, goos string, l Lookup) (string, []string, error) {
	if shell == "" {
		s, a := DefaultShell(goos, l)
		return s, a, nil
	}
	stat := l.Stat
	if stat == nil {
		stat = os.Stat
	}
	fi, err := stat(shell)
	if err != nil || !fi.Mode().IsRegular() {
		return "", nil, fmt.Errorf("terminal shell %s was not found", shell)
	}
	if goos != "windows" && fi.Mode()&0o111 == 0 {
		return "", nil, fmt.Errorf("terminal shell %s is not executable", shell)
	}
	if args == nil {
		args = []string{}
	}
	return shell, args, nil
}

// DefaultShell picks the shell and its arguments for goos.
func DefaultShell(goos string, l Lookup) (shell string, args []string) {
	switch goos {
	case "windows":
		if p, err := l.LookPath("pwsh.exe"); err == nil && p != "" {
			return p, []string{"-NoLogo"}
		}
		if root := l.Getenv("SystemRoot"); root != "" {
			ps := root + `\System32\WindowsPowerShell\v1.0\powershell.exe`
			if l.Exists(ps) {
				return ps, []string{"-NoLogo"}
			}
		}
		if cs := l.Getenv("ComSpec"); cs != "" {
			return cs, []string{}
		}
		return "cmd.exe", []string{}
	case "darwin":
		if s := l.Getenv("SHELL"); filepath.IsAbs(s) && l.Exists(s) {
			return s, []string{"-l"}
		}
		return "/bin/zsh", []string{"-l"}
	default:
		if s := l.Getenv("SHELL"); filepath.IsAbs(s) && l.Exists(s) {
			return s, []string{}
		}
		if l.Exists("/bin/bash") {
			return "/bin/bash", []string{}
		}
		return "/bin/sh", []string{}
	}
}
