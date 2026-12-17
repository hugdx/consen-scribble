// Package templates holds the .gitignore templates embedded in the app.
package templates

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed gitignore/*.gitignore
var gitignoreFS embed.FS

// GitignoreNames returns the template names, sorted.
func GitignoreNames() []string {
	ents, err := gitignoreFS.ReadDir("gitignore")
	if err != nil {
		return []string{}
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		names = append(names, strings.TrimSuffix(e.Name(), ".gitignore"))
	}
	sort.Strings(names)
	return names
}

// Gitignore returns the template with the given name.
func Gitignore(name string) (string, error) {
	i := sort.SearchStrings(GitignoreNames(), name)
	if names := GitignoreNames(); i >= len(names) || names[i] != name {
		return "", fmt.Errorf("unknown template %q", name)
	}
	b, err := gitignoreFS.ReadFile("gitignore/" + name + ".gitignore")
	if err != nil {
		return "", fmt.Errorf("unknown template %q", name)
	}
	return string(b), nil
}
