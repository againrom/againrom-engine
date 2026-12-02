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

// TestStrikeDistanceHasOneMeasure states that only reachmeasure.go turns two
// positions into a strike distance: every other file in pkg/sim calls
// strikeDistanceFrom and names no strikeDistanceUnits or reachPoint.
func TestStrikeDistanceHasOneMeasure(t *testing.T) {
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
	for _, path := range files {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") || base == "reachmeasure.go" {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && (id.Name == "strikeDistanceUnits" || id.Name == "reachPoint") {
				t.Errorf("%s names %s; the strike distance is measured only in reachmeasure.go", base, id.Name)
			}
			return true
		})
	}
}
