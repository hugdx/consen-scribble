package revlinkstests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	. "consen-scribble/internal/revlinks"
	"consen-scribble/internal/settings"
)

const web = "https://github.com/o/r"

func rule(name, pattern, url string) settings.LinkRule {
	return settings.LinkRule{Name: name, Pattern: pattern, URL: url, Enabled: true}
}

func mustCompile(t *testing.T, rules []settings.LinkRule, web string) *Set {
	t.Helper()
	s, err := Compile(rules, web)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func join(segs []Segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	return b.String()
}

func linked(segs []Segment) int {
	n := 0
	for _, s := range segs {
		if s.URL != "" {
			n++
		}
	}
	return n
}

func TestSegmentsIssue(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("Issue", `#(\d+)`, "{RepoWebUrl}/issues/{1}")}, web)
	got := s.Segments("Fix #12 and #7.")
	want := []Segment{
		{Text: "Fix ", URL: ""}, {Text: "#12", URL: web + "/issues/12"}, {Text: " and ", URL: ""}, {Text: "#7", URL: web + "/issues/7"}, {Text: ".", URL: ""},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestConcatInvariant(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("Issue", `#(\d+)`, "{RepoWebUrl}/issues/{1}")}, web)
	for _, in := range []string{"", "ố #1 ố", "#1#2", strings.Repeat("ố #1 x\n", 15000)} {
		got := s.Segments(in)
		if got == nil {
			t.Fatalf("Segments(%.10q) is nil", in)
		}
		if join(got) != in {
			t.Errorf("concatenation differs for %.20q", in)
		}
	}
}

func TestEscaping(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("At", `(\S+)@x`, "https://h/{1}")}, "")
	got := s.Segments("a/b?c&d@x")
	if len(got) != 1 || got[0].URL != "https://h/a%2Fb%3Fc%26d" {
		t.Errorf("got %v", got)
	}
	s = mustCompile(t, []settings.LinkRule{rule("N", `n:(\S+)`, "https://h/{1}")}, "")
	got = s.Segments("n:ố~{2}")
	if len(got) != 1 || got[0].URL != "https://h/%E1%BB%91~%7B2%7D" {
		t.Errorf("group text must not be re-expanded: %v", got)
	}
}

func TestOrderAndOverlap(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{
		rule("A", `AB-\d+`, "https://a/{0}"), rule("B", `\d+`, "https://b/{0}"),
	}, "")
	got := s.Segments("AB-12 34")
	want := []Segment{{Text: "AB-12", URL: "https://a/AB-12"}, {Text: " ", URL: ""}, {Text: "34", URL: "https://b/34"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	// Earliest start wins even when the later rule is listed first.
	s = mustCompile(t, []settings.LinkRule{rule("B", `\d+`, "https://b/{0}"), rule("A", `AB-\d+`, "https://a/{0}")}, "")
	got = s.Segments("AB-12")
	if len(got) != 1 || got[0].URL != "https://a/AB-12" {
		t.Errorf("got %v", got)
	}
}

func TestRepoOverridesGlobal(t *testing.T) {
	g := []settings.LinkRule{rule("Jira", "J", "https://url1"), rule("Issue", "I", "https://i")}
	r := []settings.LinkRule{rule("jira", "J", "https://url2"), rule("Extra", "E", "https://e")}
	got := Effective(g, r)
	names := []string{}
	for _, x := range got {
		names = append(names, x.Name+"="+x.URL)
	}
	if want := "[jira=https://url2 Issue=https://i Extra=https://e]"; fmt.Sprint(names) != want {
		t.Errorf("got %v, want %s", names, want)
	}
	off := settings.LinkRule{Name: "Issue", Enabled: false}
	got = Effective(g, []settings.LinkRule{off})
	for _, x := range got {
		if x.Name == "Issue" {
			t.Errorf("a disabled repository rule must hide the global one: %v", got)
		}
	}
	if len(got) != 1 || got[0].Name != "Jira" {
		t.Errorf("got %v", got)
	}
	if Effective(nil, nil) == nil {
		t.Error("Effective must not be nil")
	}
}

func TestDisabledRuleDoesNotMatch(t *testing.T) {
	r := rule("A", `x`, "https://a")
	r.Enabled = false
	got := mustCompile(t, []settings.LinkRule{r}, "").Segments("x")
	if linked(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestNoRepoWebURL(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("Issue", `#(\d+)`, "{RepoWebUrl}/issues/{1}")}, "")
	got := s.Segments("Fix #12")
	if linked(got) != 0 || join(got) != "Fix #12" {
		t.Errorf("got %v", got)
	}
}

func TestUnsafeURLDropped(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("H", `x(\d*)`, "https://{1}")}, "")
	got := s.Segments("x and x5")
	if join(got) != "x and x5" {
		t.Fatalf("concat: %v", got)
	}
	// "x" gives "https://" (no host) and is dropped; "x5" gives https://5.
	if len(got) != 2 || got[0].URL != "" || got[1].URL != "https://5" {
		t.Errorf("got %v", got)
	}
}

func TestManyMatchesCapped(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("N", `#1`, "https://h/{0}")}, "")
	in := strings.Repeat("#1 ", 10000)
	start := time.Now()
	got := s.Segments(in)
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
	if n := linked(got); n != MaxLinks {
		t.Errorf("%d linked segments, want %d", n, MaxLinks)
	}
	if join(got) != in {
		t.Error("concatenation differs")
	}
}

func TestLinearTimeOnPathologicalPattern(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("P", `(a+)+$`, "https://h/{1}")}, "")
	in := strings.Repeat("a", 50000) + "b"
	start := time.Now()
	got := s.Segments(in)
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
	if join(got) != in {
		t.Error("concatenation differs")
	}
}

func TestOnlyFirstMaxTextScanned(t *testing.T) {
	s := mustCompile(t, []settings.LinkRule{rule("N", `#1`, "https://h/{0}")}, "")
	in := strings.Repeat("ố", MaxText) + " #1" // multi-byte runes straddle the cut
	got := s.Segments(in)
	if join(got) != in || linked(got) != 0 {
		t.Errorf("linked=%d concat ok=%v", linked(got), join(got) == in)
	}
}

func TestCompileReportsValidation(t *testing.T) {
	bad := rule("Bad", `(`, "https://h")
	_, want := settings.ValidateLinkRule(bad)
	if want == nil {
		t.Fatal("setup: rule must be invalid")
	}
	if _, err := Compile([]settings.LinkRule{bad}, ""); err == nil || err.Error() != want.Error() {
		t.Errorf("got %v, want %v", err, want)
	}
	if _, err := Compile([]settings.LinkRule{rule("G", `#(\d)`, "https://h/{2}")}, ""); err == nil {
		t.Error("{2} with one group must fail")
	}
}

func TestMergedListMayExceedFiftyRules(t *testing.T) {
	var list []settings.LinkRule
	for i := 0; i < 100; i++ {
		list = append(list, rule(fmt.Sprintf("r%d", i), fmt.Sprintf("k%d", i), "https://h/{0}"))
	}
	s, err := Compile(list, "")
	if err != nil {
		t.Fatalf("50 global + 50 repository rules must compile: %v", err)
	}
	if got := s.Segments("k99"); linked(got) != 1 {
		t.Errorf("got %v", got)
	}
	if _, err := Compile(append(list, rule("one more", "z", "https://h")), ""); err == nil {
		t.Error("101 rules must be refused")
	}
}
