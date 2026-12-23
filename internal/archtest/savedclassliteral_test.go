package archtest

import (
	"go/ast"
	"go/token"
	"os"
	"strconv"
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
		list, err := sourceList(root, shippedGo, pkg)
		for _, f := range list {
			file, err := parseSource(f.Rel, f.Src)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil && names[s] {
						t.Errorf("%s: literal %s; take the class name from pkg/savedclass", sourceFiles.Position(lit.Pos()), lit.Value)
					}
				}
				return true
			})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}
