package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// Every foe population admits a candidate through standingFoe: none of them
// spells the on-map, targetable and hostile tests again.
func TestFoePopulationsAdmitThroughStandingFoe(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	for path, names := range map[string][]string{
		"engage.go": {"groupCandidates"}, "escort.go": {"actorCandidates", "coverEngage"},
		"guardarm.go": {"postCandidates"}, "withdraw.go": {"withdrawalHostiles"},
		"groupengaged.go": {"engagedFoes"}, "reacquire.go": {"reacquisitionVictim"},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "pkg", "sim", path), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			found, admits := false, 0
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != name {
					continue
				}
				found = true
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					method, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					switch method.Sel.Name {
					case "standingFoe":
						admits++
					case "OrdinaryTargetable", "hostileTo":
						t.Errorf("%s.%s asks %s outside standingFoe", path, name, method.Sel.Name)
					}
					return true
				})
			}
			if !found || admits != 1 {
				t.Errorf("%s.%s has %d standingFoe calls, found=%v", path, name, admits, found)
			}
		}
	}
}
