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
	re := regexp.MustCompile(`call<[^>]*>\('([A-Za-z0-9_]+)'`)
	matches := re.FindAllStringSubmatchIndex(string(src), -1)
	if len(matches) < 250 {
		t.Fatalf("found only %d call<> names in api/index.ts, want >= 250", len(matches))
	}

	// parser.ParseDir ignores build tags, so App methods must not live only in
	// OS-specific files. (If staticcheck SA1019 matters, filter files with go/build instead.)
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, "../../..", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]int{} // name -> parameter count
	notBindable := map[string]bool{"ServiceStartup": true, "ServiceShutdown": true, "ServiceName": true, "ServeHTTP": true}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || !fn.Name.IsExported() || notBindable[fn.Name.Name] {
					continue
				}
				if star, ok := fn.Recv.List[0].Type.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok && id.Name == "App" {
						n := 0
						for _, f := range fn.Type.Params.List {
							n += max(1, len(f.Names))
						}
						methods[fn.Name.Name] = n
					}
				}
			}
		}
	}
	text := string(src)
	for _, m := range matches {
		name := text[m[2]:m[3]]
		want, ok := methods[name]
		if !ok {
			t.Errorf("api/index.ts calls %q but *App has no such bindable exported method", name)
			continue
		}
		if got := countArgs(text[m[1]:]); got != want {
			t.Errorf("api/index.ts passes %d args to %q, but the Go method takes %d", got, name, want)
		}
	}
}

// countArgs counts the top-level comma-separated arguments that follow a
// call<>('Name' prefix, up to the closing parenthesis of the call.
func countArgs(rest string) int {
	depth, n := 0, 0
	for _, r := range rest {
		switch r {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return n
			}
			depth--
		case ',':
			if depth == 0 {
				n++
				continue
			}
		}
	}
	return n
}
