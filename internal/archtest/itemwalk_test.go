package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// itemWalkComposers are the functions outside pkg/data that compose an item
// code by calling ComposeItemCode, in the files where the item catalogue is
// read: best gear (pkg/mapload) and the editor's install item list. Both read
// the catalogue through data.CatalogueRows, which composes the code.
func itemWalkComposers(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/mapload/") && name != "pkg/game/mapeditormoditems.go" {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if !ok || name == "pkg/game/mapeditormoditems.go" && d.Name.Name != "installItems" {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ComposeItemCode" {
						out = append(out, name+" "+d.Name.Name)
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

func TestItemWalkScanNamesAComposer(t *testing.T) {
	got := itemWalkComposers(t, map[string]string{
		"pkg/mapload/a.go": "package mapload\nfunc f() { _ = data.ComposeItemCode(1, 2, 3, 4) }\n",
		"pkg/mapload/b.go": "package mapload\nfunc f(r R) { _ = r.Code(1, 2) }\n",
		"pkg/data/c.go":    "package data\nfunc f() { _ = ComposeItemCode(1, 2, 3, 4) }\n",
	})
	if len(got) != 1 || got[0] != "pkg/mapload/a.go f" {
		t.Fatalf("itemWalkComposers = %v", got)
	}
}

// TestItemCatalogueIsWalkedOnce holds best gear and the editor's install item
// list to the one catalogue walk: neither composes an item code itself.
func TestItemCatalogueIsWalkedOnce(t *testing.T) {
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
	if got := itemWalkComposers(t, files); len(got) != 0 {
		t.Fatalf("a site composes item codes beside data.CatalogueRows: %v", got)
	}
}
