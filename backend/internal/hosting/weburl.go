package hosting

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// WebTarget says which page of a repository to link to.
//
//	Kind: repo | commit | branch | tag | file | pulls | newPullRequest
//	Ref:  the hash, branch or tag; for file the commit; for newPullRequest the head branch
//	Path/Line: file links (Line 0 = no line anchor)
//	Base: newPullRequest target branch (optional)
type WebTarget struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
	Path string `json:"path"`
	Line int    `json:"line"`
	Base string `json:"base"`
}

// escPath escapes a branch / tag / file path per segment and keeps "/".
func escPath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

var qe = url.QueryEscape

// WebURL builds the web page address for a target. The result is the natural
// form; use OpenerSafe before handing it to the system browser.
func WebURL(r Repo, t WebTarget) (string, error) {
	switch t.Kind {
	case "repo", "commit", "branch", "tag", "file", "pulls", "newPullRequest":
	default:
		return "", fmt.Errorf("unknown link kind %q", t.Kind)
	}
	if r.WebURL == "" {
		return "", errors.New("the repository has no web address")
	}
	need := func(field, v string) error {
		if v == "" {
			return fmt.Errorf("missing %s for a %s link", field, t.Kind)
		}
		return nil
	}
	switch t.Kind {
	case "commit", "branch", "tag", "newPullRequest":
		if err := need("ref", t.Ref); err != nil {
			return "", err
		}
	case "file":
		if err := need("ref", t.Ref); err != nil {
			return "", err
		}
		if err := need("path", strings.TrimLeft(t.Path, "/")); err != nil {
			return "", err
		}
	}
	base := r.WebURL
	ref, path := escPath(t.Ref), escPath(strings.TrimLeft(t.Path, "/"))
	line := ""
	if t.Line > 0 {
		line = strconv.Itoa(t.Line)
	}
	switch t.Kind {
	case "repo":
		return base, nil
	case "commit":
		switch r.Kind {
		case GitLab:
			return base + "/-/commit/" + ref, nil
		case Bitbucket:
			return base + "/commits/" + ref, nil
		}
		return base + "/commit/" + ref, nil
	case "branch":
		switch r.Kind {
		case GitLab:
			return base + "/-/tree/" + ref, nil
		case Bitbucket:
			return base + "/branch/" + ref, nil
		case Gitea:
			return base + "/src/branch/" + ref, nil
		case Azure:
			return base + "?version=GB" + qe(t.Ref), nil
		}
		return base + "/tree/" + ref, nil
	case "tag":
		switch r.Kind {
		case GitLab:
			return base + "/-/tags/" + ref, nil
		case Bitbucket:
			return base + "/src/" + ref, nil
		case Gitea:
			return base + "/src/tag/" + ref, nil
		case Azure:
			return base + "?version=GT" + qe(t.Ref), nil
		}
		return base + "/releases/tag/" + ref, nil
	case "file":
		anchor := func(prefix string) string {
			if line == "" {
				return ""
			}
			return prefix + line
		}
		switch r.Kind {
		case GitLab:
			return base + "/-/blob/" + ref + "/" + path + anchor("#L"), nil
		case Bitbucket:
			return base + "/src/" + ref + "/" + path + anchor("#lines-"), nil
		case Gitea:
			return base + "/src/commit/" + ref + "/" + path + anchor("#L"), nil
		case Azure:
			u := base + "?path=" + qe("/"+strings.TrimLeft(t.Path, "/")) + "&version=GC" + qe(t.Ref)
			if line != "" {
				u += "&line=" + line + "&lineEnd=" + line + "&lineStartColumn=1&lineEndColumn=1"
			}
			return u, nil
		}
		return base + "/blob/" + ref + "/" + path + anchor("#L"), nil
	case "pulls":
		switch r.Kind {
		case GitLab:
			return base + "/-/merge_requests", nil
		case Bitbucket:
			return base + "/pull-requests", nil
		case Azure:
			return base + "/pullrequests", nil
		}
		return base + "/pulls", nil
	}
	// newPullRequest: Ref is the head.
	baseRef := escPath(t.Base)
	switch r.Kind {
	case GitLab:
		u := base + "/-/merge_requests/new?merge_request%5Bsource_branch%5D=" + qe(t.Ref)
		if t.Base != "" {
			u += "&merge_request%5Btarget_branch%5D=" + qe(t.Base)
		}
		return u, nil
	case Bitbucket:
		u := base + "/pull-requests/new?source=" + qe(t.Ref)
		if t.Base != "" {
			u += "&dest=" + qe(t.Base)
		}
		return u, nil
	case Azure:
		u := base + "/pullrequestcreate?sourceRef=" + qe(t.Ref)
		if t.Base != "" {
			u += "&targetRef=" + qe(t.Base)
		}
		return u, nil
	case Gitea:
		if t.Base != "" {
			return base + "/compare/" + baseRef + "..." + ref, nil
		}
		return base + "/compare/" + ref, nil
	}
	if t.Base != "" {
		return base + "/compare/" + baseRef + "..." + ref + "?expand=1", nil
	}
	return base + "/compare/" + ref + "?expand=1", nil
}
