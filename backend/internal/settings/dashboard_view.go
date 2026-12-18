package settings

// DashboardView is the dashboard part of the start page before branches are looked up.
type DashboardView struct {
	Dashboard Dashboard
	Recent    []string // never nil
	Paths     []string // recent, pinned and categorised paths, each once, never nil
	Warning   string
	ReadOnly  bool
}

// BuildDashboardView combines a peeked settings file with the recent list.
// peekErr (a damaged file) gives the empty dashboard, a redacted warning and
// ReadOnly: saving would move the file aside. A newer-version file keeps its
// content and is ReadOnly too. Slices are never nil.
func BuildDashboardView(f File, peekErr error, recent []string, redact func(string) string) DashboardView {
	v := DashboardView{
		Dashboard: Dashboard{Categories: []Category{}, Pinned: []string{}},
		Recent:    []string{},
		Paths:     []string{},
	}
	v.Recent = append(v.Recent, recent...)
	switch {
	case peekErr != nil:
		v.ReadOnly = true
		v.Warning = redact(peekErr.Error())
	case f.Version > Version:
		v.ReadOnly = true
		v.Warning = ErrNewerVersion.Error()
		v.Dashboard = f.Dashboard
	default:
		v.Dashboard = f.Dashboard
	}
	if v.Dashboard.Categories == nil {
		v.Dashboard.Categories = []Category{}
	}
	if v.Dashboard.Pinned == nil {
		v.Dashboard.Pinned = []string{}
	}
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			v.Paths = append(v.Paths, p)
		}
	}
	for _, p := range v.Recent {
		add(p)
	}
	for _, p := range v.Dashboard.Pinned {
		add(p)
	}
	for _, c := range v.Dashboard.Categories {
		for _, p := range c.Repos {
			add(p)
		}
	}
	return v
}
