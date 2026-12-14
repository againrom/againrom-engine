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

func TestListPageHasNoPainterCallback(t *testing.T) {
	path := filepath.Join(moduleRootForTest(t), "pkg", "ui", "savepage.go")
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	pages := map[string]bool{"SavePage": true, "SavePageProfile": true, "PageButton": true}
	gone := map[string]bool{"plaquesLive": true, "artOnly": true, "standalone": true, "background": true}
	for node := range ast.Preorder(f) {
		spec, ok := node.(*ast.TypeSpec)
		if !ok || !pages[spec.Name.Name] {
			continue
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			t.Fatalf("%s is no longer a struct", spec.Name)
		}
		delete(pages, spec.Name.Name)
		for _, field := range st.Fields.List {
			for _, name := range field.Names {
				if gone[name.Name] {
					t.Errorf("%s.%s is back. A page's ground, sounds and blocked rule are its pageGround, pageSounds and blocked values", spec.Name, name)
				}
			}
			if _, callback := field.Type.(*ast.FuncType); !callback {
				continue
			}
			for _, name := range field.Names {
				if spec.Name.Name != "SavePage" || name.Name != "Slot" {
					t.Errorf("%s.%s is a callback. Give paintPage data instead", spec.Name, name)
				}
			}
		}
	}
	for name := range pages {
		t.Errorf("savepage.go has no %s to check", name)
	}
}

func TestPagePainterNamesNoCharacterFrame(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"load_draw.go", "load_window.go", "widgetscroll.go"} {
		b, err := os.ReadFile(filepath.Join(root, "pkg", "ui", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"CharacterFrame", "paintCharacterPage"} {
			if strings.Contains(string(b), word) {
				t.Errorf("pkg/ui/%s names %s: the character page is page data", name, word)
			}
		}
	}
}
