package git

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// All candidate/path logic takes goos/env/home as parameters so it can be unit
// tested for every OS from any OS. Nothing here needs build tags.

var (
	fallbackOnce sync.Once
	fallbackPath string
)

// FindGitFallback looks for git in well-known install locations when it is not
// on PATH (e.g. macOS apps launched from Finder get a minimal PATH; Windows
// users may not have Git\cmd on PATH). Returns "" if not found. Cached.
func FindGitFallback() string {
	fallbackOnce.Do(func() {
		home, _ := os.UserHomeDir()
		for _, c := range GitCandidates(runtime.GOOS, os.Getenv, home, fileExists) {
			if IsExecutableFile(c) {
				fallbackPath = c
				return
			}
		}
	})
	return fallbackPath
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// IsExecutableFile reports whether p is a regular file that can be executed.
func IsExecutableFile(p string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode().Perm()&0o111 != 0
}

// winJoin joins Windows path parts with backslashes regardless of host OS.
func winJoin(parts ...string) string { return strings.Join(parts, `\`) }

// GitCandidates returns git executables to try, best first. exists is used to
// gate the macOS /usr/bin/git shim (it pops an "install developer tools"
// dialog when the Command Line Tools are missing).
func GitCandidates(goos string, getenv func(string) string, home string, exists func(string) bool) []string {
	var out []string
	add := func(p string) {
		if p != "" {
			out = append(out, p)
		}
	}
	switch goos {
	case "windows":
		for _, v := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
			if d := getenv(v); d != "" {
				add(winJoin(d, "Git", "cmd", "git.exe"))
			}
		}
		if d := getenv("LocalAppData"); d != "" {
			add(winJoin(d, "Programs", "Git", "cmd", "git.exe"))
		}
		if d := getenv("UserProfile"); d != "" {
			add(winJoin(d, "scoop", "apps", "git", "current", "cmd", "git.exe"))
		}
		if d := getenv("ProgramData"); d != "" {
			add(winJoin(d, "chocolatey", "bin", "git.exe"))
		}
	case "darwin":
		add("/opt/homebrew/bin/git")
		add("/usr/local/bin/git")
		add("/opt/local/bin/git") // MacPorts
		const clt = "/Library/Developer/CommandLineTools/usr/bin/git"
		const xcode = "/Applications/Xcode.app/Contents/Developer/usr/bin/git"
		add(clt)
		add(xcode)
		// The /usr/bin/git shim is only safe when developer tools are installed.
		if exists != nil && (exists(clt) || exists(xcode)) {
			add("/usr/bin/git")
		}
	default: // linux, BSDs
		for _, p := range []string{"/usr/bin/git", "/usr/local/bin/git", "/bin/git", "/snap/bin/git", "/run/current-system/sw/bin/git"} {
			add(p)
		}
		if home != "" {
			add(filepath.Join(home, ".nix-profile", "bin", "git"))
		}
	}
	return dedup(out)
}

// wellKnownPathDirs are directories that GUI-launched processes often miss.
func wellKnownPathDirs(goos string, getenv func(string) string, home string) []string {
	switch goos {
	case "darwin":
		return []string{"/opt/homebrew/bin", "/opt/homebrew/sbin", "/usr/local/bin", "/opt/local/bin", "/usr/local/git/bin"}
	case "windows":
		var out []string
		for _, v := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
			if d := getenv(v); d != "" {
				out = append(out, winJoin(d, "Git", "cmd"), winJoin(d, "Git", "usr", "bin"))
			}
		}
		return out
	default:
		out := []string{"/usr/local/bin", "/usr/bin", "/bin", "/snap/bin"}
		if home != "" {
			out = append(out, filepath.Join(home, ".nix-profile", "bin"))
		}
		return out
	}
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// EnrichPath appends dirs from extra that are missing from current.
func EnrichPath(current string, extra []string, sep string, fold bool) string {
	norm := func(s string) string {
		if fold {
			return strings.ToLower(s)
		}
		return s
	}
	var parts []string
	seen := map[string]bool{}
	if current != "" {
		for _, p := range strings.Split(current, sep) {
			parts = append(parts, p)
			seen[norm(p)] = true
		}
	}
	for _, d := range extra {
		if d != "" && !seen[norm(d)] {
			seen[norm(d)] = true
			parts = append(parts, d)
		}
	}
	return strings.Join(parts, sep)
}

// EnrichedPath returns current (a PATH value) with well-known tool directories
// for this OS appended when missing. Use it for the PATH given to git so hooks,
// ssh, gpg and git-lfs are found even when the app was launched from Finder
// (PATH=/usr/bin:/bin:/usr/sbin:/sbin) or a desktop launcher.
func EnrichedPath(current string) string {
	home, _ := os.UserHomeDir()
	return EnrichPath(current, wellKnownPathDirs(runtime.GOOS, os.Getenv, home),
		string(os.PathListSeparator), runtime.GOOS == "windows")
}
