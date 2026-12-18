package git

import "fmt"

// DiffOptions are the user-selectable diff display options.
type DiffOptions struct {
	IgnoreWhitespace string `json:"ignoreWhitespace"` // "" | "all" (-w) | "change" (-b) | "eol" (--ignore-space-at-eol)
	Context          int    `json:"context"`          // 0 = git default; 1..9999 -> --unified=<n>
	FullFile         bool   `json:"fullFile"`         // --unified=99999999 (wins over Context)
	TreatAsText      bool   `json:"treatAsText"`      // --text
	Algorithm        string `json:"algorithm"`        // "" | myers | minimal | patience | histogram
	SubmoduleLog     bool   `json:"submoduleLog"`     // --submodule=log instead of --submodule=short
	Parent           int    `json:"parent"`           // commit diffs: 0/1 first parent, n >= 2 n-th parent, -1 combined (--cc)
}

// DiffArgs turns the options into git diff arguments, in the order:
// whitespace, unified, --text, --diff-algorithm, --submodule=short|log. The
// submodule format is always passed so a user's diff.submodule config cannot
// change the output shape ParsePatch expects. Parent is not included.
func DiffArgs(o DiffOptions) ([]string, error) {
	args := []string{}
	switch o.IgnoreWhitespace {
	case "":
	case "all":
		args = append(args, "-w")
	case "change":
		args = append(args, "-b")
	case "eol":
		args = append(args, "--ignore-space-at-eol")
	default:
		return nil, fmt.Errorf("invalid whitespace mode %q", o.IgnoreWhitespace)
	}
	if o.Context < 0 || o.Context > 9999 {
		return nil, fmt.Errorf("invalid context line count %d", o.Context)
	}
	if o.FullFile {
		args = append(args, "--unified=99999999")
	} else if o.Context > 0 {
		args = append(args, fmt.Sprintf("--unified=%d", o.Context))
	}
	if o.TreatAsText {
		args = append(args, "--text")
	}
	switch o.Algorithm {
	case "":
	case "myers", "minimal", "patience", "histogram":
		args = append(args, "--diff-algorithm="+o.Algorithm)
	default:
		return nil, fmt.Errorf("invalid diff algorithm %q", o.Algorithm)
	}
	if o.SubmoduleLog {
		args = append(args, "--submodule=log")
	} else {
		args = append(args, "--submodule=short")
	}
	return args, nil
}
