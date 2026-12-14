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

// A page refuses a press by its control's disabled value, never by the
// control's kind, and a disabled control has no second refusal flag.
func TestNoPageRefusesAPressByControlKind(t *testing.T) {
	root := moduleRootForTest(t)
	files, err := filepath.Glob(filepath.Join(root, "pkg", "game", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "TownSquareControlNone") {
			t.Errorf("%s names TownSquareControlNone: refuse a press by the control's Disabled value", filepath.Base(path))
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "pkg", "ui", "save_dialog.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "inert") {
		t.Error("save_dialog.go names inert: a control that looks live while disabled is controlState.live")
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
