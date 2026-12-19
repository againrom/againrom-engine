package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEditedMapSavesThroughOneRoute states that a map the editor writes to a
// host file goes through writeEdited: only it calls writeEditedMap and
// writeEditedMapPages, apart from the two writers themselves.
func TestEditedMapSavesThroughOneRoute(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "game", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"writeEdited": true, "writeEditedMap": true, "writeEditedMapPages": true}
	for _, path := range files {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || allowed[fn.Name.Name] {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "writeEditedMap" || id.Name == "writeEditedMapPages") {
						t.Errorf("%s: %s calls %s; an edited map is written through writeEdited", base, fn.Name.Name, id.Name)
					}
				}
				return true
			})
		}
	}
}
