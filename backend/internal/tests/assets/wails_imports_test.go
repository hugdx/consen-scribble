package assets_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The Wails runtime is reached only through app_wails.go (plus main.go and
// app_cli.go, which hold the application options).
func TestWailsImportsConfinedToSeam(t *testing.T) {
	const appPkg = "github.com/wailsapp/wails/v3/pkg/application"
	// app_cli.go may import only the application package: it needs
	// application.SecondInstanceData for the single-instance listener.
	allowedImports := map[string]string{"app_cli.go": appPkg}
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

// go.mod pins Wails v3.1.0 exactly and no longer mentions v2.
func TestWailsPinnedToV3(t *testing.T) {
	b, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	mod := string(b)
	if !regexp.MustCompile(`(?m)^\s*github\.com/wailsapp/wails/v3 v3\.1\.0\s*$`).MatchString(mod) {
		t.Error("go.mod does not require github.com/wailsapp/wails/v3 v3.1.0")
	}
	if strings.Contains(mod, "wailsapp/wails/"+"v2") {
		t.Error("go.mod still mentions the old major version")
	}
}
