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

// TestPackMoveHasOneExecutor states that the pack move planner is called
// only by ExecutePackDrag; the mission world, the town's item graph and the
// bag are stores handed to it.
func TestPackMoveHasOneExecutor(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"sim", "game"} {
		files, err := filepath.Glob(filepath.Join(root, "pkg", pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			base := filepath.Base(path)
			if strings.HasSuffix(base, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || fn.Name.Name == "ExecutePackDrag" {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && id.Name == "PlanPackDrag" {
						t.Errorf("%s: %s calls PlanPackDrag; a pack move has one executor, ExecutePackDrag", base, fn.Name.Name)
					}
					return true
				})
			}
		}
	}
}
