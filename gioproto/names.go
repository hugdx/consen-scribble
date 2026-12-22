package main

import (
	"context"
	"strings"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/revlinks"
)

// normaliseBranch replaces what git does not allow in the name of a branch.
func normaliseBranch(name string) string {
	with := "_"
	switch prefs.NormaliseWith {
	case "-":
		with = "-"
	case "none":
		with = ""
	}
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if r <= ' ' || r == 0x7f || strings.ContainsRune(`~^:?*[\`, r) {
			b.WriteString(with)
		} else {
			b.WriteRune(r)
		}
	}
	s := strings.ReplaceAll(b.String(), "@{", with)
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", ".")
	}
	var parts []string
	for _, p := range strings.Split(s, "/") {
		p = strings.TrimSuffix(strings.Trim(p, "."), ".lock")
		if p != "" {
			parts = append(parts, p)
		}
	}
	s = strings.TrimLeft(strings.Join(parts, "/"), "-")
	if s == "@" {
		return with
	}
	return s
}

// secondLine puts an empty line after the subject.
func secondLine(msg string) string {
	first, rest, more := strings.Cut(msg, "\n")
	if next, _, _ := strings.Cut(rest, "\n"); more && strings.TrimSpace(next) != "" {
		return first + "\n\n" + rest
	}
	return msg
}

// relatedLinks are the links that the rules in the settings find in the
// message. They are looked for once for each commit.
func (u *ui) relatedLinks(hash, msg string) []linkText {
	m := u.m
	if m.linkHash == hash && m.linkGen == linkGen {
		return m.links
	}
	m.linkHash, m.linkGen, m.links = hash, linkGen, nil
	gen := linkGen
	m.async(func(ctx context.Context) func() {
		f, err := store().Peek()
		if err != nil || len(f.Integrations.RevisionLinks) == 0 {
			return nil
		}
		web := ""
		if h, _, err := m.hosted(ctx); err == nil {
			web, _ = hosting.WebURL(h.Repo, hosting.WebTarget{Kind: "repo"})
		}
		set, err := revlinks.Compile(f.Integrations.RevisionLinks, web)
		if err != nil {
			return nil // the settings do not accept such a rule
		}
		var out []linkText
		seen := map[string]bool{}
		for _, s := range set.Segments(msg) {
			if s.URL != "" && !seen[s.URL] {
				seen[s.URL] = true
				out = append(out, linkText{"rel." + s.URL, s.Text, func() {
					if err := browseURL(s.URL); err != nil {
						u.showError(s.URL, err)
					}
				}})
			}
		}
		return func() {
			if m.linkHash == hash && m.linkGen == gen {
				m.links = out
			}
		}
	})
	return nil
}
