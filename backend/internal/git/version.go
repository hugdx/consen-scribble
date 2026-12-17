package git

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

var versionRe = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.(\d+))?`)

// ParseGitVersion parses the output of `git --version`. A missing patch is 0.
func ParseGitVersion(s string) (major, minor, patch int, ok bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "git version "))
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, 0, false
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	if m[3] != "" {
		patch, _ = strconv.Atoi(m[3])
	}
	return major, minor, patch, true
}

// VersionAtLeast reports whether git is at least major.minor; false when
// `git --version` fails or cannot be parsed.
func (r *Runner) VersionAtLeast(ctx context.Context, major, minor int) bool {
	out, err := r.Version(ctx)
	return err == nil && versionAtLeast(out, major, minor)
}

func versionAtLeast(out string, major, minor int) bool {
	ma, mi, _, ok := ParseGitVersion(out)
	return ok && (ma > major || (ma == major && mi >= minor))
}

// Features lists git capabilities that depend on the installed version.
type Features struct {
	UpdateRefs bool `json:"updateRefs"` // git >= 2.38 (rebase --update-refs)
	FixupAmend bool `json:"fixupAmend"` // git >= 2.32 (--fixup=amend: / reword:, fixup -C)
	Ort        bool `json:"ort"`        // git >= 2.33 (merge --strategy=ort)
}

// Features detects the capabilities of the installed git.
func (r *Runner) Features(ctx context.Context) Features {
	out, err := r.Version(ctx)
	if err != nil {
		return Features{}
	}
	return Features{
		UpdateRefs: versionAtLeast(out, 2, 38),
		FixupAmend: versionAtLeast(out, 2, 32),
		Ort:        versionAtLeast(out, 2, 33),
	}
}

// SupportsAbbrevNo reports whether the given `git --version` output is new
// enough (2.31) to accept core.abbrev=no.
func SupportsAbbrevNo(versionOut string) bool { return versionAtLeast(versionOut, 2, 31) }
