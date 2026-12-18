package assets_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The Wails runtime is reached only through app_wails.go (plus main.go and
// app_cli.go, which hold the application options).
func TestWailsImportsConfinedToSeam(t *testing.T) {
	const options = "github.com/wailsapp/wails/v2/pkg/options"
	// app_cli.go may import only options; Task 5 changes this entry when it
	// moves the options out.
	allowedImports := map[string]string{"app_cli.go": options}
	allowed := map[string]bool{"main.go": true, "app_wails.go": true}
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
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			base := filepath.Base(f)
			if strings.HasPrefix(p, "github.com/wailsapp/wails/") && !allowed[base] && allowedImports[base] != p {
				offenders = append(offenders, base)
				break
			}
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("Wails imported outside the seam: %s", strings.Join(offenders, ", "))
	}
}
