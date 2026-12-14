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

// TestProfileColumnsAreReadAsTableIndices states that each game profile
// column both rows set as a value is read only as the index of its rule
// table, never compared as a game switch.
func TestProfileColumnsAreReadAsTableIndices(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]map[string]bool{
		"sim": {"fogOwners": true, "healArm": true, "selfMark": true, "pickupIndex": true, "castRecovery": true},
		"ui":  {"ShroudEdge": true},
	}
	for pkg, names := range columns {
		files, err := filepath.Glob(filepath.Join(root, "pkg", pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			indices := map[ast.Expr]bool{}
			ast.Inspect(f, func(n ast.Node) bool {
				if ix, ok := n.(*ast.IndexExpr); ok {
					indices[ix.Index] = true
				}
				return true
			})
			ast.Inspect(f, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && names[sel.Sel.Name] && !indices[sel] {
					t.Errorf("%s/%s: %s is read outside its rule table's index", pkg, filepath.Base(path), sel.Sel.Name)
				}
				return true
			})
		}
	}
}
