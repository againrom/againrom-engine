package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The cast approach is one body for both games: one castApproachEntry and no
// package-level castApproach* table.
func TestTheCastApproachIsOneBody(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	entries := 0
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/sim/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "castApproachEntry" {
				entries++
			}
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			for _, spec := range g.Specs {
				for _, id := range spec.(*ast.ValueSpec).Names {
					if strings.HasPrefix(id.Name, "castApproach") {
						t.Errorf("%s: package-level %s; the cast approach takes no table of bodies", name, id.Name)
					}
				}
			}
		}
	}
	if entries != 1 {
		t.Fatalf("castApproachEntry declared %d times in pkg/sim, want 1; the scan guards nothing", entries)
	}
}
