package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// The one foe candidate builder admits through standingFoe exactly once.
func TestFoeCandidateBuilderAdmitsOnce(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "pkg", "sim", "targetchoice.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found, admits := false, 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "foeCandidates" {
			continue
		}
		found = true
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if method, ok := call.Fun.(*ast.SelectorExpr); ok && method.Sel.Name == "standingFoe" {
					admits++
				}
			}
			return true
		})
	}
	if !found || admits != 1 {
		t.Errorf("foeCandidates has %d standingFoe calls, found=%v", admits, found)
	}
}
