package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// A spell row holds values only: neither spellRow nor a struct type it names
// as a field carries a function field, so each amount has one roll body that
// reads the row's columns.
func TestSpellRowsHoldNoClosures(t *testing.T) {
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
	structs := map[string]*ast.StructType{}
	rows := 0
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/sim/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			s, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if st, ok := s.Type.(*ast.StructType); ok {
				structs[s.Name.Name] = st
				if s.Name.Name == "spellRow" {
					rows++
				}
			}
			return true
		})
	}
	if rows != 1 {
		t.Fatalf("spellRow declared %d times as a struct in pkg/sim, want 1; the scan guards nothing", rows)
	}
	for _, field := range structs["spellRow"].Fields.List {
		if _, isFunc := field.Type.(*ast.FuncType); isFunc {
			t.Errorf("spellRow holds a function field, want values only")
			continue
		}
		id, ok := field.Type.(*ast.Ident)
		if !ok || structs[id.Name] == nil {
			continue
		}
		for _, inner := range structs[id.Name].Fields.List {
			if _, isFunc := inner.Type.(*ast.FuncType); isFunc {
				t.Errorf("spellRow field type %s holds a function field, want values only", id.Name)
			}
		}
	}
}
