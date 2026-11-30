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

// TestPlayerWidthAndOuterCellAreDeclaredOnce keeps the player width in the
// script profile and the position of a relation cell outside the first game's
// square in scriptprofile.OuterCellAt: no other package declares a width
// constant or a second outer-cell function, and a SAV session layout names its
// side through the profile and not a literal.
func TestPlayerWidthAndOuterCellAreDeclaredOnce(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	removed := map[string]bool{"diplomacySide": true, "outerSpan": true, "stanceAt": true, "narrowStance": true}
	seen := 0
	for _, pkg := range []string{"formats/sav", "sim", "mapload"} {
		dir := filepath.Join(root, "pkg", filepath.FromSlash(pkg))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			seen++
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if d.Recv == nil && removed[d.Name.Name] {
						t.Errorf("%s/%s declares %s again; use scriptprofile.OuterCellAt", pkg, name, d.Name.Name)
					}
				case *ast.GenDecl:
					for _, s := range d.Specs {
						if v, ok := s.(*ast.ValueSpec); ok {
							for _, id := range v.Names {
								if removed[id.Name] {
									t.Errorf("%s/%s declares %s again; the width is scriptprofile's", pkg, name, id.Name)
								}
							}
						}
					}
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				kv, ok := n.(*ast.KeyValueExpr)
				if !ok {
					return true
				}
				if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "diplomacySide" {
					if _, lit := kv.Value.(*ast.BasicLit); lit {
						t.Errorf("%s/%s gives a session side as a literal; take it from scriptprofile", pkg, name)
					}
				}
				return true
			})
		}
	}
	if seen == 0 {
		t.Fatal("no source scanned")
	}
}
