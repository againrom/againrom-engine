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

// TestNewUnitRecordHasOneBuilder states that only (*Editor).NewUnit in
// pkg/mapedit reads the row's new-record data and builds a unit record.
func TestNewUnitRecordHasOneBuilder(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "mapedit", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	builders := 0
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
			if !ok || fn.Body == nil {
				continue
			}
			name := fn.Name.Name
			if name == "NewUnit" {
				builders++
				continue
			}
			if strings.HasPrefix(strings.ToLower(name), "new") && strings.Contains(name, "Unit") && strings.HasSuffix(name, "Record") {
				t.Errorf("%s: %s builds a unit record; the one builder is NewUnit", base, name)
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "fresh" {
					t.Errorf("%s: %s reads the new-unit row; the one builder is NewUnit", base, name)
				}
				return true
			})
		}
	}
	if builders != 1 {
		t.Errorf("pkg/mapedit has %d functions named NewUnit; want 1", builders)
	}
}
