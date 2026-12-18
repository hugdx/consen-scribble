// Package revlinks turns text such as a commit message into segments, some of
// them http(s) links, using user-defined RE2 rules. Matching runs here only:
// RE2 is linear time, so a hostile pattern cannot stall the app.
package revlinks

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"
)

const (
	// MaxText is how much of the text is scanned; the rest stays plain.
	MaxText = 64 << 10
	// MaxLinks is the most links one text (and one rule) yields.
	MaxLinks = 200
	// maxRules bounds the merged global + repository list.
	maxRules = 100
)

// Segment is a piece of the text; URL is empty for plain text.
type Segment struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// Effective merges the global and repository rules: a repository rule with the
// same name (ignoring case) replaces the global one in place, the other
// repository rules follow, and disabled rules are dropped after the merge.
func Effective(global, repo []settings.LinkRule) []settings.LinkRule {
	merged := make([]settings.LinkRule, 0, len(global)+len(repo))
	at := map[string]int{}
	for _, r := range global {
		at[strings.ToLower(strings.TrimSpace(r.Name))] = len(merged)
		merged = append(merged, r)
	}
	for _, r := range repo {
		key := strings.ToLower(strings.TrimSpace(r.Name))
		if i, ok := at[key]; ok {
			merged[i] = r
			continue
		}
		at[key] = len(merged)
		merged = append(merged, r)
	}
	out := make([]settings.LinkRule, 0, len(merged))
	for _, r := range merged {
		if r.Enabled {
			out = append(out, r)
		}
	}
	return out
}

type compiled struct {
	re  *regexp.Regexp
	url string
}

// Set is a compiled rule list.
type Set struct {
	rules   []compiled
	repoWeb string
}

// Compile validates every rule (one by one, so a merged list may exceed the
// 50 rules one settings list may hold) and compiles the enabled ones.
// repoWebURL is what {RepoWebUrl} stands for; "" means none.
func Compile(rules []settings.LinkRule, repoWebURL string) (*Set, error) {
	if len(rules) > maxRules {
		return nil, fmt.Errorf("at most %d revision links can be used at once", maxRules)
	}
	s := &Set{repoWeb: strings.TrimRight(repoWebURL, "/")}
	for _, r := range rules {
		c, err := settings.ValidateLinkRule(r)
		if err != nil {
			return nil, err
		}
		if !r.Enabled {
			continue
		}
		re, err := regexp.Compile(c.Pattern)
		if err != nil {
			return nil, fmt.Errorf("link %q: %v", c.Name, err)
		}
		s.rules = append(s.rules, compiled{re: re, url: c.URL})
	}
	return s, nil
}

type candidate struct {
	start, end, rule int
	url              string
}

var placeholder = regexp.MustCompile(`\{(RepoWebUrl|[0-9])\}`)

const upperhex = "0123456789ABCDEF"

// escape keeps only RFC 3986 unreserved bytes; everything else becomes %XX.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(upperhex[c>>4])
			b.WriteByte(upperhex[c&15])
		}
	}
	return b.String()
}

// expand fills the template for one match (loc from FindStringSubmatchIndex).
// It reports false when the result is not a safe link.
func (s *Set) expand(tmpl, text string, loc []int) (string, bool) {
	ok := true
	out := placeholder.ReplaceAllStringFunc(tmpl, func(p string) string {
		name := p[1 : len(p)-1]
		if name == "RepoWebUrl" {
			if s.repoWeb == "" {
				ok = false
			}
			return s.repoWeb
		}
		k := int(name[0] - '0')
		if 2*k+1 >= len(loc) || loc[2*k] < 0 {
			return ""
		}
		return escape(text[loc[2*k]:loc[2*k+1]])
	})
	if !ok || hosting.CheckBrowserURL(out) != nil {
		return "", false
	}
	return out, true
}

// Segments splits text into plain and linked pieces whose Text values
// concatenate to text. It never returns nil.
func (s *Set) Segments(text string) []Segment {
	head := text
	if len(head) > MaxText {
		n := MaxText
		for n > 0 && !utf8.RuneStart(head[n]) {
			n--
		}
		head = head[:n]
	}
	var cands []candidate
	for i, r := range s.rules {
		for _, loc := range r.re.FindAllStringSubmatchIndex(head, MaxLinks) {
			if loc[1] <= loc[0] {
				continue
			}
			if u, ok := s.expand(r.url, head, loc); ok {
				cands = append(cands, candidate{start: loc[0], end: loc[1], rule: i, url: u})
			}
		}
	}
	sort.Slice(cands, func(a, b int) bool {
		if cands[a].start != cands[b].start {
			return cands[a].start < cands[b].start
		}
		return cands[a].rule < cands[b].rule
	})
	segs := []Segment{}
	pos, links := 0, 0
	for _, c := range cands {
		if c.start < pos {
			continue // overlaps the previous link
		}
		if links == MaxLinks {
			break
		}
		if c.start > pos {
			segs = append(segs, Segment{Text: text[pos:c.start]})
		}
		segs = append(segs, Segment{Text: text[c.start:c.end], URL: c.url})
		pos = c.end
		links++
	}
	if pos < len(text) {
		segs = append(segs, Segment{Text: text[pos:]})
	}
	return segs
}
