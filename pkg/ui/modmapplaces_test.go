package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"testing"

	"againrom/pkg/modui"
)

func TestEveryMapPlaceOfAModWindowIsOnTheMapsList(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "../modrt/pages.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var taken []string
	ast.Inspect(file, func(n ast.Node) bool {
		s, ok := n.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		if tag, ok := s.Tag.(*ast.SelectorExpr); !ok || tag.Sel.Name != "Place" {
			return true
		}
		for _, clause := range s.Body.List {
			for _, expr := range clause.(*ast.CaseClause).List {
				switch e := expr.(type) {
				case *ast.BasicLit:
					name, err := strconv.Unquote(e.Value)
					if err != nil {
						t.Fatal(err)
					}
					taken = append(taken, name)
				case *ast.SelectorExpr:
					if e.Sel.Name != "Portrait" {
						t.Fatalf("the loader names a place by %s, which this test cannot read", e.Sel.Name)
					}
					taken = append(taken, modui.Portrait)
				default:
					t.Fatalf("the loader names a place by %T, which this test cannot read", expr)
				}
			}
		}
		return true
	})
	menus := []string{"main", "settings", "game"}
	var listed []string
	for _, p := range mapPlaces {
		listed = append(listed, p.name)
	}
	for _, name := range taken {
		if !slices.Contains(menus, name) && !slices.Contains(listed, name) {
			t.Errorf("the loader takes the place %q, the map's list does not know it", name)
		}
	}
	for _, name := range listed {
		if !slices.Contains(taken, name) {
			t.Errorf("the map lists the place %q, the loader does not take it", name)
		}
	}
}
