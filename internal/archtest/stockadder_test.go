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

// The map editor builds a stock in one place: one adder declaration, the
// stock rules declared in one file, and no format-named adder left in
// pkg/mapedit.
func TestMapStockHasOneAdder(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "pkg", "mapedit")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources in %s: %v", dir, err)
	}
	adders := 0
	literalFiles := map[string]int{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				switch n.Name.Name {
				case "addStock":
					adders++
				case "addShopStock", "stockAdder":
					t.Errorf("%s declares the format adder %s", filepath.Base(name), n.Name.Name)
				}
			case *ast.CompositeLit:
				if id, ok := n.Type.(*ast.Ident); ok && id.Name == "stockRule" {
					literalFiles[filepath.Base(name)]++
				}
			case *ast.TypeSpec:
				if n.Name.Name == "stockAdder" {
					t.Errorf("%s declares the format adder type stockAdder", filepath.Base(name))
				}
			}
			return true
		})
	}
	if adders != 1 {
		t.Errorf("pkg/mapedit declares %d stock adders, want 1", adders)
	}
	if len(literalFiles) != 1 || literalFiles["shopstock.go"] != 3 {
		t.Errorf("stock rules are declared in %v, want three in shopstock.go", literalFiles)
	}
}
