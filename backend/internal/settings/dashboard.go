package settings

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Category is a named group of repositories on the dashboard.
type Category struct {
	Name  string   `json:"name"`
	Repos []string `json:"repos"`
}

// Dashboard holds the categories and pinned repositories.
type Dashboard struct {
	Categories []Category `json:"categories"`
	Pinned     []string   `json:"pinned"`
}

const maxCategoryName = 100

// ValidateDashboard returns the cleaned dashboard: names trimmed, non-empty,
// at most 100 characters and unique ignoring case; empty paths dropped; a path
// kept only in the first category that lists it. Slices are never nil.
func ValidateDashboard(d Dashboard) (Dashboard, error) {
	out := Dashboard{Categories: []Category{}, Pinned: []string{}}
	for _, p := range d.Pinned {
		if p != "" {
			out.Pinned = append(out.Pinned, p)
		}
	}
	seenName := map[string]bool{}
	seenRepo := map[string]bool{}
	for _, c := range d.Categories {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			return Dashboard{}, fmt.Errorf("category name is required")
		}
		if utf8.RuneCountInString(name) > maxCategoryName {
			return Dashboard{}, fmt.Errorf("category name is too long")
		}
		key := strings.ToLower(name)
		if seenName[key] {
			return Dashboard{}, fmt.Errorf("a category named %q exists", name)
		}
		seenName[key] = true
		repos := []string{}
		for _, r := range c.Repos {
			if r == "" || seenRepo[r] {
				continue
			}
			seenRepo[r] = true
			repos = append(repos, r)
		}
		out.Categories = append(out.Categories, Category{Name: name, Repos: repos})
	}
	return out, nil
}
