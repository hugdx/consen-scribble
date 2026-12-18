package assets_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The Wails runtime is reached only through app_wails.go (plus main.go and
// app_cli.go, which hold the application options).
func TestWailsImportsConfinedToSeam(t *testing.T) {
	allowed := map[string]bool{"main.go": true, "app_wails.go": true, "app_cli.go": true}
	files, err := filepath.Glob("../../../*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files found: %v", err)
	}
	var offenders []string
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			if strings.HasPrefix(strings.Trim(imp.Path.Value, `"`), "github.com/wailsapp/wails/") && !allowed[filepath.Base(f)] {
				offenders = append(offenders, filepath.Base(f))
				break
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("Wails imported outside the seam: %s", strings.Join(offenders, ", "))
	}
}
