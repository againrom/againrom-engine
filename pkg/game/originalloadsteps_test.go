package game

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// TestOriginalLoadStepsRunInTableOrder pins the original LOAD's order to one
// place: the step table names each applyOriginal* step once, the after hook
// calls none of the table's steps itself, and the carrier stages sit in the
// table at their record's point.
func TestOriginalLoadStepsRunInTableOrder(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "originalrestore.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := func(name string) []string {
		var out []string
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != name {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch f := call.Fun.(type) {
				case *ast.Ident:
					out = append(out, f.Name)
				case *ast.SelectorExpr:
					out = append(out, f.Sel.Name)
				}
				return true
			})
		}
		return out
	}
	steps := calls("originalLoadSteps")
	named := map[string]int{}
	for _, name := range steps {
		if strings.HasPrefix(name, "applyOriginal") {
			named[name]++
		}
	}
	if len(named) == 0 {
		t.Fatal("the step table names no applyOriginal* step")
	}
	for name, n := range named {
		if n != 1 {
			t.Errorf("the step table names %s %d times, want once", name, n)
		}
	}
	hook := calls("prepareMission")
	for _, name := range steps {
		if name == "Clone" || name == "DeleteFunc" || name == "ModTerrain" {
			continue
		}
		if slices.Contains(hook, name) {
			t.Errorf("the after hook calls the step %s itself", name)
		}
	}
	if slices.Contains(hook, "decodeWorldCarriersFrom") {
		t.Error("the after hook decodes a carrier stage itself")
	}
	if !slices.Contains(hook, "originalLoadSteps") {
		t.Error("the after hook does not run the step table")
	}
	var stages []carrierRecord
	for _, s := range originalLoadSteps() {
		if s.apply == nil {
			stages = append(stages, s.carrier)
		}
	}
	if want := []carrierRecord{archiveLiving, archiveDead, entryRecord}; !slices.Equal(stages, want) {
		t.Errorf("carrier stages %v, want %v", stages, want)
	}
}
