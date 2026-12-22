package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every text in a call of tr or trf has a Vietnamese translation.
func TestAllTextsAreTranslated(t *testing.T) {
	call := regexp.MustCompile(`\btrf?\(("(?:[^"\\]|\\.)*")`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range call.FindAllStringSubmatch(string(src), -1) {
			s, err := strconv.Unquote(m[1])
			if err != nil {
				t.Fatal(err)
			}
			words := regexp.MustCompile(`%[sd]|dlg\.choice|lines\.|merge\.`).ReplaceAllString(s, "")
			if _, ok := vi[s]; !ok && regexp.MustCompile(`\pL`).MatchString(words) {
				t.Errorf("%s: %q has no translation", f, s)
			}
		}
	}
}
