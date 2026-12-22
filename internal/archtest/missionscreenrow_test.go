package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestMissionScreenLooksAreChosenOnce holds each game flag of the mission
// screen that picks a whole look to one read in pkg/ui: the builder of that
// look. Every other site reads the look's own values.
func TestMissionScreenLooksAreChosenOnce(t *testing.T) {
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
	builder := map[string]string{"InstalledGold": "goldBox", "OwnerRampNumerals": "numeralLook"}
	reads := map[string]int{}
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/ui/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			in := ""
			if fn, ok := d.(*ast.FuncDecl); ok {
				in = fn.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && builder[s.Sel.Name] != "" {
					reads[s.Sel.Name]++
					if in != builder[s.Sel.Name] {
						t.Errorf("%s: %s reads %s; %s alone does", name, in, s.Sel.Name, builder[s.Sel.Name])
					}
				}
				return true
			})
		}
	}
	for flag, by := range builder {
		if reads[flag] != 1 {
			t.Errorf("%s is read %d times, want once, in %s", flag, reads[flag], by)
		}
	}
}
