package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSavedEffectClassNamesHaveOneTable states that no production file of
// pkg/sim, pkg/game or pkg/formats/sav spells a saved effect class name as a
// string literal; pkg/savedclass is the one table of those names.
func TestSavedEffectClassNamesHaveOneTable(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{"Effect": true, "Effect_DirectDamage": true, "SpellEffect": true,
		"PointEffect": true, "AreaEffect": true, "SpellTransport": true}
	for _, pkg := range []string{"pkg/sim", "pkg/game", "pkg/formats/sav"} {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(pkg)), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil && names[s] {
						t.Errorf("%s: literal %s; take the class name from pkg/savedclass", fset.Position(lit.Pos()), lit.Value)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
