package templatestests

import (
	"sort"
	"strings"
	"testing"

	"consen-scribble/internal/templates"
)

func TestGitignoreTemplates(t *testing.T) {
	names := templates.GitignoreNames()
	if len(names) != 22 {
		t.Fatalf("len = %d: %v", len(names), names)
	}
	if !sort.StringsAreSorted(names) {
		t.Errorf("not sorted: %v", names)
	}
	for _, n := range names {
		s, err := templates.Gitignore(n)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if !strings.HasPrefix(s, "# "+n+"\n") {
			t.Errorf("%s starts with %q", n, s[:min(len(s), 30)])
		}
	}
	has := func(name, line string) {
		s, _ := templates.Gitignore(name)
		for _, l := range strings.Split(s, "\n") {
			if l == line {
				return
			}
		}
		t.Errorf("%s lacks line %q", name, line)
	}
	has("Go", "*.test")
	has("Node", "node_modules/")
	has("Python", "__pycache__/")
	if _, err := templates.Gitignore("Cobol"); err == nil || err.Error() != `unknown template "Cobol"` {
		t.Errorf("Cobol err = %v", err)
	}
}
