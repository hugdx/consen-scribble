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

// PSUnsafeValue reports whether Windows PowerShell 5.1 (or pwsh before 7.3)
// would pass value to a native program wrongly: it does not escape an embedded
// double quote, and a trailing backslash escapes the closing quote. psVersion
// is the pwsh version, "" for Windows PowerShell.
func PSUnsafeValue(psVersion, value string) bool {
	if nativeArgsStandard(psVersion) {
		return false
	}
	return strings.Contains(value, `"`) || strings.HasSuffix(value, `\`)
}
