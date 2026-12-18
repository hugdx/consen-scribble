// Package updates checks the GitHub releases API for a newer version. It
// never downloads or installs anything.
package updates

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"consen-scribble/internal/settings"
)

// Version is a semantic version (2.0.0). Dev marks a development build; it
// never takes part in Compare.
type Version struct {
	Major, Minor, Patch int
	Pre                 string
	Dev                 bool
}

var (
	// `git describe` suffix: -<n>-g<hex>, optionally -dirty.
	// and -dirty alone (exactly on a tag).
	describeRe = regexp.MustCompile(`(?:-\d+-g[0-9a-f]+)?-dirty$|-\d+-g[0-9a-f]+$`)
	versionRe  = regexp.MustCompile(`^(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:-([0-9A-Za-z.-]+))?$`)
)

// ParseVersion reads "1.2.3", "v1.2.3", "1.2.3-beta.1", a `git describe`
// result, "<core>-dev" or "dev". Build metadata (+...) is ignored.
func ParseVersion(s string) (Version, error) {
	bad := fmt.Errorf("invalid version %q", s)
	t := strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexByte(t, '+'); i >= 0 {
		t = t[:i]
	}
	if t == "dev" {
		return Version{Dev: true}, nil
	}
	dev := false
	if loc := describeRe.FindStringIndex(t); loc != nil {
		t, dev = t[:loc[0]], true
	} else if rest, ok := strings.CutSuffix(t, "-dev"); ok {
		t, dev = rest, true
	}
	m := versionRe.FindStringSubmatch(t)
	if m == nil {
		return Version{}, bad
	}
	v := Version{Pre: m[4], Dev: dev}
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	v.Patch, _ = strconv.Atoi(m[3])
	for _, id := range strings.Split(v.Pre, ".") {
		if v.Pre != "" && id == "" {
			return Version{}, bad
		}
	}
	return v, nil
}

// String is "1.2.3" or "1.2.3-beta.1".
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Compare orders by SemVer 2.0 precedence: -1, 0 or 1. Dev is ignored.
func Compare(a, b Version) int {
	if c := cmpInt(a.Major, b.Major); c != 0 {
		return c
	}
	if c := cmpInt(a.Minor, b.Minor); c != 0 {
		return c
	}
	if c := cmpInt(a.Patch, b.Patch); c != 0 {
		return c
	}
	switch {
	case a.Pre == b.Pre:
		return 0
	case a.Pre == "":
		return 1
	case b.Pre == "":
		return -1
	}
	ai, bi := strings.Split(a.Pre, "."), strings.Split(b.Pre, ".")
	for i := 0; i < len(ai) && i < len(bi); i++ {
		if c := cmpIdent(ai[i], bi[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(ai), len(bi)) // a longer set of fields is higher
}

func cmpIdent(a, b string) int {
	an, aerr := strconv.ParseUint(a, 10, 64)
	bn, berr := strconv.ParseUint(b, 10, 64)
	switch {
	case aerr == nil && berr == nil:
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	case aerr == nil: // numeric identifiers are lower than alphanumeric ones
		return -1
	case berr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// autoInterval is the least time between two automatic checks.
const autoInterval = 24 * time.Hour

// ShouldAutoCheck is true only for mode "on", a release build whose version
// parses, and a last check older than 24 h (or in the future, or never).
func ShouldAutoCheck(p settings.UpdatePrefs, now time.Time, current string) bool {
	if p.Mode != "on" {
		return false
	}
	v, err := ParseVersion(current)
	if err != nil || v.Dev {
		return false
	}
	if p.LastCheck <= 0 {
		return true
	}
	last := time.Unix(p.LastCheck, 0)
	return last.After(now) || now.Sub(last) >= autoInterval
}

// Gate decides whether a check may send a request and keeps checks
// single-flight: while any check runs, an automatic one is refused.
type Gate struct {
	mu   sync.Mutex
	busy int
}

// Enter returns ok=true when the caller may send a request; it must then call
// done when the check ends (calling it twice is harmless). With ok=false no
// request may be sent and res is the answer: NotChecked. A manual check
// always proceeds, because the user asked.
func (g *Gate) Enter(p settings.UpdatePrefs, now time.Time, current string, manual bool) (done func(), res Result, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !manual && (g.busy > 0 || !ShouldAutoCheck(p, now, current)) {
		return func() {}, Result{Current: current, NotChecked: true}, false
	}
	g.busy++
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.busy--
			g.mu.Unlock()
		})
	}, Result{}, true
}
