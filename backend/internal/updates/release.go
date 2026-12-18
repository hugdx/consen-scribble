package updates

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
)

// Repo is the GitHub repository whose releases are checked.
const Repo = "hugdx/consen-scribble"

// LatestURL is the latest non-draft, non-pre-release release.
const LatestURL = "https://api.github.com/repos/" + Repo + "/releases/latest"

// ReleasesPage is where users download; it is also the fallback link.
const ReleasesPage = "https://github.com/" + Repo + "/releases"

const (
	requestTimeout = 15 * time.Second
	maxResponse    = 1 << 20
	maxNotes       = 10000
	maxName        = 200
	maxPublished   = 40
)

// Release is the part of a GitHub release the UI shows.
type Release struct{ Tag, Name, URL, Notes, Published string }

type releaseJSON struct {
	Tag       string `json:"tag_name"`
	Name      string `json:"name"`
	HTMLURL   string `json:"html_url"`
	Body      string `json:"body"`
	Published string `json:"published_at"`
}

// plain keeps newlines and tabs, drops other control characters and cuts to max runes.
func plain(s string, max int) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '�' || (unicode.IsControl(r) && r != '\n' && r != '\t') {
			continue
		}
		out = append(out, r)
		if len(out) >= max {
			break
		}
	}
	return string(out)
}

// Latest asks url (normally LatestURL) for the latest release. A 404 means
// no release exists yet: found is false and the error nil.
func Latest(ctx context.Context, c *netclient.Client, url string) (Release, bool, error) {
	var rj releaseJSON
	_, err := c.JSON(ctx, netclient.Request{
		URL:      url,
		Accept:   "application/vnd.github+json",
		Header:   map[string]string{"X-GitHub-Api-Version": "2022-11-28"},
		Timeout:  requestTimeout,
		MaxBytes: maxResponse,
	}, &rj)
	if err != nil {
		var he *netclient.HTTPError
		if errors.As(err, &he) && he.Status == http.StatusNotFound {
			return Release{}, false, nil
		}
		return Release{}, false, err
	}
	link := rj.HTMLURL
	if hosting.CheckBrowserURL(link) != nil || !strings.HasPrefix(link, ReleasesPage+"/") {
		link = ReleasesPage
	}
	return Release{
		Tag:       plain(rj.Tag, maxName),
		Name:      plain(rj.Name, maxName),
		URL:       link,
		Notes:     plain(rj.Body, maxNotes),
		Published: plain(rj.Published, maxPublished),
	}, true, nil
}

// Result is what CheckForUpdates returns to the UI.
//
// NotChecked: no request was sent (an automatic check that was not due).
// Skipped: the latest version equals the one the user chose to skip.
type Result struct {
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Available  bool   `json:"available"`
	Dev        bool   `json:"dev"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Notes      string `json:"notes"`
	Published  string `json:"published"`
	NoReleases bool   `json:"noReleases"`
	Skipped    bool   `json:"skipped"`
	NotChecked bool   `json:"notChecked"`
}

// Evaluate compares the running version with the latest release. A skipped
// version is not Available for an automatic check (manual false).
func Evaluate(current string, rel Release, found bool, skipped string, manual bool) (Result, error) {
	// A version that does not parse is a development build.
	cur, err := ParseVersion(current)
	if err != nil {
		cur = Version{Dev: true}
	}
	res := Result{Current: current, Dev: cur.Dev}
	if !found {
		res.NoReleases = true
		return res, nil
	}
	latest, err := ParseVersion(rel.Tag)
	if err != nil || latest.Dev {
		return Result{}, fmt.Errorf("the latest release has an unexpected version %q", rel.Tag)
	}
	res.Latest = latest.String()
	res.Name, res.URL, res.Notes, res.Published = rel.Name, rel.URL, rel.Notes, rel.Published
	if s, err := ParseVersion(skipped); err == nil && !s.Dev && s == latest {
		res.Skipped = true
	}
	res.Available = !cur.Dev && Compare(latest, cur) > 0 && (manual || !res.Skipped)
	return res, nil
}
