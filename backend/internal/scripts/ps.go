package scripts

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/git"
)

// PowerShellHost reports the PowerShell that Windows shell mode runs: its
// program name and, for pwsh, its version ("" for Windows PowerShell 5.1 or
// when unknown). It prefers pwsh when one is on the enriched PATH, and caches
// the answer. Tests replace it.
var PowerShellHost = detectPowerShell

var (
	psOnce    sync.Once
	psName    string
	psVersion string
)

func detectPowerShell() (string, string) {
	psOnce.Do(func() {
		psName = "powershell.exe"
		path, err := resolve("pwsh")
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, "-NoProfile", "-NonInteractive", "-Command", "$PSVersionTable.PSVersion.ToString()")
		git.PrepareChild(cmd)
		out, err := cmd.Output()
		if err != nil {
			return
		}
		psName, psVersion = "pwsh", strings.TrimSpace(string(out))
	})
	return psName, psVersion
}

// nativeArgsStandard reports whether version (pwsh) is 7.3 or newer, which
// passes native program arguments correctly with
// $PSNativeCommandArgumentPassing = 'Standard'.
func nativeArgsStandard(version string) bool {
	var major, minor int
	if n, _ := fmt.Sscanf(version, "%d.%d", &major, &minor); n != 2 {
		return false
	}
	return major > 7 || major == 7 && minor >= 3
}

// PSProblem says why a value cannot be passed to a native program through PowerShell.
type PSProblem int

const (
	PSOK               PSProblem = iota
	PSQuoteOrBackslash           // a " or a trailing \ with Windows PowerShell 5.1 / pwsh before 7.3
	PSBatchMeta                  // & | < > ^ % ! : cmd.exe runs them when the program is a .bat / .cmd
)

// PSCheckValue classifies value for the PowerShell with the given pwsh
// version ("" for Windows PowerShell 5.1). Windows PowerShell 5.1 does not
// escape an embedded double quote, and a trailing backslash escapes the
// closing quote. On any version, a .bat / .cmd target (npm, gradlew.bat) is
// re-parsed by cmd.exe, which executes & | < > ^ % !.
func PSCheckValue(psVersion, value string) PSProblem {
	if strings.ContainsAny(value, "&|<>^%!") {
		return PSBatchMeta
	}
	if !nativeArgsStandard(psVersion) && (strings.Contains(value, `"`) || strings.HasSuffix(value, `\`)) {
		return PSQuoteOrBackslash
	}
	return PSOK
}

// PSUnsafeValue reports whether PSCheckValue refuses value.
func PSUnsafeValue(psVersion, value string) bool { return PSCheckValue(psVersion, value) != PSOK }

// PSHost is the PowerShell that Windows shell mode runs. The zero value is
// Windows PowerShell 5.1 (powershell.exe), the safe assumption.
type PSHost struct{ Name, Version string }

// HostFor returns the PowerShell to use on goos. It may start pwsh once to
// find its version, so call it outside BuildCommand; on other systems it
// returns the zero value without starting anything.
func HostFor(goos string) PSHost {
	if goos != "windows" {
		return PSHost{}
	}
	n, v := PowerShellHost()
	return PSHost{n, v}
}
