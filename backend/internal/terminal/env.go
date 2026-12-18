package terminal

import "strings"

// Environ builds a session environment from base: CONSEN_* variables are
// removed, the terminal identity variables are replaced, PATH is enriched, and
// a UTF-8 locale is added on Unix when none is set.
func Environ(base []string, goos, version string, enrichPath func(string) string) []string {
	windows := goos == "windows"
	norm := func(k string) string {
		if windows {
			return strings.ToUpper(k)
		}
		return k
	}
	var order []string
	vals := map[string]string{}  // normalised name -> entry
	names := map[string]string{} // normalised name -> name as first written
	set := func(name, value string) {
		k := norm(name)
		if _, ok := vals[k]; !ok {
			order = append(order, k)
			names[k] = name
		}
		vals[k] = name + "=" + value
	}
	value := func(name string) string {
		return strings.TrimPrefix(vals[norm(name)], names[norm(name)]+"=")
	}
	drop := func(name string) {
		k := norm(name)
		if _, ok := vals[k]; ok {
			delete(vals, k)
			delete(names, k)
			for i, o := range order {
				if o == k {
					order = append(order[:i], order[i+1:]...)
					break
				}
			}
		}
	}

	for _, e := range base {
		i := strings.IndexByte(e[min(1, len(e)):], '=') // a leading '=' belongs to the name (Windows drive entries)
		if i < 0 {
			continue
		}
		i += min(1, len(e))
		name := e[:i]
		if strings.HasPrefix(norm(name), "CONSEN_") {
			continue
		}
		set(name, e[i+1:])
	}

	for _, n := range []string{"TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION"} {
		drop(n)
	}
	set("TERM", "xterm-256color")
	set("COLORTERM", "truecolor")
	set("TERM_PROGRAM", "consen-scribble")
	set("TERM_PROGRAM_VERSION", version)

	pathName := "PATH"
	if _, ok := vals[norm("PATH")]; ok {
		pathName = names[norm("PATH")]
	}
	set(pathName, enrichPath(value(pathName)))

	if !windows && value("LANG") == "" && value("LC_ALL") == "" && value("LC_CTYPE") == "" {
		lang := "C.UTF-8"
		if goos == "darwin" {
			lang = "en_US.UTF-8"
		}
		set("LANG", lang)
	}

	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, vals[k])
	}
	return out
}
