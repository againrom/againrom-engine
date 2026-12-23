package game

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"
)

// Every exported call of the editor's host that answers an error words it in
// the editor's language: its body defers s.worded(&said).
func TestEveryExportedEditorCallWordsItsRefusal(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset, held := token.NewFileSet(), 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), "*mapInspectionEdits) ") {
			continue
		}
		file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Recv == nil || !f.Name.IsExported() || f.Type.Results == nil {
				continue
			}
			star, ok := f.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			if on, ok := star.X.(*ast.Ident); !ok || on.Name != "mapInspectionEdits" {
				continue
			}
			results := f.Type.Results.List
			if last, ok := results[len(results)-1].Type.(*ast.Ident); !ok || last.Name != "error" {
				continue
			}
			held++
			if slices.ContainsFunc(f.Body.List, func(stmt ast.Stmt) bool {
				d, ok := stmt.(*ast.DeferStmt)
				if !ok {
					return false
				}
				call, ok := d.Call.Fun.(*ast.SelectorExpr)
				return ok && call.Sel.Name == "worded"
			}) {
				continue
			}
			t.Errorf("%s: %s answers a refusal that is not worded", fset.Position(f.Pos()), f.Name.Name)
		}
	}
	if held == 0 {
		t.Fatal("no exported call was read")
	}
}
