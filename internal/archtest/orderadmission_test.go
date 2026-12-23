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

// Executors ask the admission which arm owns an actor, not the carriers.
func TestExecutorGatesReadTheAdmission(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "sim", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	gates := map[string]bool{"stepBookCasts": true, "stepScrollCasts": true, "takePendingOrders": true, "executorProgress": true, "pendingLogicalProgress": true, "walkPass": true, "strikePass": true}
	actorPasses := map[string]string{"walkPass": "executeMove", "strikePass": "executeStrike"}
	stepBodies := map[string]bool{"stepWorld": true, "runStepPass": true, "closeStep": true}
	views := map[string]bool{"executorProgress": true, "pendingLogicalProgress": true}
	seen := map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Body != nil && actorPasses[fn.Name.Name] != "" {
				name, gate := fn.Name.Name, actorPasses[fn.Name.Name]
				seen[name] = true
				asked := map[string]bool{}
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					call, ok := node.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					switch sel.Sel.Name {
					case "motionActive":
						t.Errorf("%s tests motionActive beside the admission", name)
					case "waits":
						if id, ok := call.Args[0].(*ast.Ident); ok {
							asked[id.Name] = true
						}
					}
					return true
				})
				if !asked[gate] {
					t.Errorf("%s does not ask the admission for %s", name, gate)
				}
				continue
			}
			if ok && fn.Body != nil && stepBodies[fn.Name.Name] {
				seen[fn.Name.Name] = true
				ast.Inspect(fn.Body, func(node ast.Node) bool {
					if sel, ok := node.(*ast.SelectorExpr); ok && sel.Sel.Name == "motionActive" {
						t.Errorf("%s tests motionActive beside the admission", fn.Name.Name)
					}
					return true
				})
				continue
			}
			if !ok || fn.Body == nil || !gates[fn.Name.Name] {
				continue
			}
			seen[fn.Name.Name] = true
			admits := false
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "stoneCursed", "motionActive":
						t.Errorf("%s tests %s beside the admission", fn.Name.Name, sel.Sel.Name)
					case "admission":
						admits = true
					}
				}
				return true
			})
			if views[fn.Name.Name] && !admits {
				t.Errorf("%s does not read the admission", fn.Name.Name)
			}
		}
	}
	for _, names := range []map[string]bool{gates, stepBodies} {
		for name := range names {
			if !seen[name] {
				t.Errorf("executor gate or step body %s not found", name)
			}
		}
	}
}
