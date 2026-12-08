package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The cast approach is one body over a data row: no function field, no
// package-level castApproach* table.
func TestTheCastApproachIsOneBodyOverARow(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/sim/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range g.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if s.Name.Name != "castApproachRow" {
						continue
					}
					rows++
					st, ok := s.Type.(*ast.StructType)
					if !ok {
						t.Fatalf("%s: castApproachRow is not a struct", name)
					}
					for _, field := range st.Fields.List {
						if _, isFunc := field.Type.(*ast.FuncType); isFunc {
							t.Errorf("%s: castApproachRow holds a function field, want data only", name)
						}
					}
				case *ast.ValueSpec:
					if g.Tok != token.VAR {
						continue
					}
					for _, id := range s.Names {
						if strings.HasPrefix(id.Name, "castApproach") {
							t.Errorf("%s: package-level %s; the cast approach takes no table of bodies", name, id.Name)
						}
					}
				}
			}
		}
	}
	if rows != 1 {
		t.Fatalf("castApproachRow declared %d times in pkg/sim, want 1; the scan guards nothing", rows)
	}
}
