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

// TestFootprintCellsHaveOneIterator states that no function in pkg/sim writes
// a nested loop bounded by footprintSide outside footprintcells.go: every
// wide-unit cell walk goes through eachFootprintCell.
func TestFootprintCellsHaveOneIterator(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "pkg", "sim")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "footprintcells.go" {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			sides := footprintSideNames(fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				outer, ok := n.(*ast.ForStmt)
				if !ok || !footprintBound(outer, sides) {
					return true
				}
				ast.Inspect(outer.Body, func(m ast.Node) bool {
					if inner, ok := m.(*ast.ForStmt); ok && footprintBound(inner, sides) {
						t.Errorf("%s: %s walks footprint cells outside eachFootprintCell", name, fn.Name.Name)
					}
					return true
				})
				return true
			})
		}
	}
}

// footprintSideNames lists the identifiers a function assigns from a call to
// footprintSide.
func footprintSideNames(body *ast.BlockStmt) map[string]bool {
	names := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, rhs := range as.Rhs {
			if id, ok := as.Lhs[i].(*ast.Ident); ok && callsFootprintSide(rhs) {
				names[id.Name] = true
			}
		}
		return true
	})
	return names
}

func callsFootprintSide(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "footprintSide" {
				found = true
			}
		}
		return !found
	})
	return found
}

// footprintBound reports whether the loop's condition is bounded by the side
// of a footprint, directly or through a name assigned from footprintSide.
func footprintBound(loop *ast.ForStmt, sides map[string]bool) bool {
	if loop.Cond == nil {
		return false
	}
	found := callsFootprintSide(loop.Cond)
	ast.Inspect(loop.Cond, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && sides[id.Name] {
			found = true
		}
		return !found
	})
	return found
}
