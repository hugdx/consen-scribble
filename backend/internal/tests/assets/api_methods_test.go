package assets_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"testing"
)

// Guards the "no generated bindings" ruling: every name the frontend adapter
// calls through Call.ByName("main.App.<Name>") must be an exported App method.
func TestAPIAdapterMethodsExist(t *testing.T) {
	src, err := os.ReadFile("../../../../frontend/src/api/index.ts")
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`call<[^>]*>\('([A-Za-z0-9_]+)'`).FindAllStringSubmatch(string(src), -1)
	if len(matches) < 250 {
		t.Fatalf("found only %d call<> names in api/index.ts, want >= 250", len(matches))
	}

	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, "../../..", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]bool{}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || !fn.Name.IsExported() {
					continue
				}
				if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok && id.Name == "App" {
						methods[fn.Name.Name] = true
					}
				}
			}
		}
	}
	for _, m := range matches {
		if !methods[m[1]] {
			t.Errorf("api/index.ts calls %q but *App has no such exported method", m[1])
		}
	}
}
