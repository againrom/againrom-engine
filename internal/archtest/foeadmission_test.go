package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// Every foe population is built by the one candidate builder, foeCandidates,
// which admits through standingFoe once: no list walks the entities, spells the
// on-map, targetable and hostile tests or asks standingFoe itself.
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
		"groupengaged.go": {"engagedFoes"}, "reacquire.go": {"nearestHostilesWithin"},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "pkg", "sim", path), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			found, builds := false, 0
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != name {
					continue
				}
				found = true
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					switch n := node.(type) {
					case *ast.RangeStmt:
						if sel, ok := n.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "entities" {
							t.Errorf("%s.%s walks the entities itself", path, name)
						}
					case *ast.CallExpr:
						method, ok := n.Fun.(*ast.SelectorExpr)
						if !ok {
							return true
						}
						switch method.Sel.Name {
						case "foeCandidates":
							builds++
						case "standingFoe", "OrdinaryTargetable", "hostileTo", "actorTraversalIDs":
							t.Errorf("%s.%s asks %s outside the builder", path, name, method.Sel.Name)
						}
					}
					return true
				})
			}
			if !found || builds != 1 {
				t.Errorf("%s.%s has %d foeCandidates calls, found=%v", path, name, builds, found)
			}
		}
	}
}
