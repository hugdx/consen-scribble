package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Lookup abstracts the environment so DefaultShell can be tested for any OS.
type Lookup struct {
	Getenv   func(string) string
	Exists   func(path string) bool // a regular file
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
		LookPath: exec.LookPath,
	}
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
