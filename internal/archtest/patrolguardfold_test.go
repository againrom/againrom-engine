package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Guard and patrol are each decided once. The block scan (postRefused,
// postEngage) is asked only by guardDecide, which only the per-actor guard arm
// and the original-runtime guard continuation ask; a patrol ring is built only
// in nativepatrol.go.
func TestGuardAndPatrolAreDecidedOnce(t *testing.T) {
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
	callers := map[string][]string{}
	ringBuilders := map[string]int{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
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
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
						switch sel.Sel.Name {
						case "postRefused", "postEngage", "guardDecide":
							callers[sel.Sel.Name] = append(callers[sel.Sel.Name], fn.Name.Name)
						}
					}
				case *ast.CompositeLit:
					if id, ok := n.Type.(*ast.Ident); ok && id.Name == "patrolRing" {
						ringBuilders[name]++
					}
				}
				return true
			})
		}
	}
	for _, name := range []string{"postRefused", "postEngage"} {
		if got := callers[name]; len(got) != 1 || got[0] != "guardDecide" {
			t.Errorf("%s is asked by %v, want guardDecide alone", name, got)
		}
	}
	got := callers["guardDecide"]
	sort.Strings(got)
	if len(got) != 2 || got[0] != "armGuard" || got[1] != "savedGuard" {
		t.Errorf("guardDecide is asked by %v, want armGuard and savedGuard", got)
	}
	for name, n := range ringBuilders {
		if name != "nativepatrol.go" {
			t.Errorf("%s builds %d patrol rings outside nativepatrol.go", name, n)
		}
	}
	if ringBuilders["nativepatrol.go"] == 0 {
		t.Error("nativepatrol.go builds no patrol ring")
	}
}
