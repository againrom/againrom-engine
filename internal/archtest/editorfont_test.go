package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// editorFontSetters are the only editor functions that take a game font: they
// wrap it in the editor face, which converts the editor's UTF-8 text once.
var editorFontSetters = map[string]bool{"NewMapEditor": true, "face": true, "SetBodyFont": true, "SetCardFont": true}

func isEditorSource(name string) bool {
	if strings.HasSuffix(name, "_test.go") || name == "editorface.go" {
		return false
	}
	return strings.HasPrefix(name, "mapeditor") || strings.HasPrefix(name, "editor") ||
		strings.HasPrefix(name, "popup") || name == "chromepreview.go"
}

// rawFontUsers names each editor file position that spells text.Font outside the
// setters, which is where a game font could be drawn or measured unconverted.
func rawFontUsers(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, isFunc := d.(*ast.FuncDecl)
			if isFunc && editorFontSetters[fn.Name.Name] {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Font" {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "text" {
						out = append(out, fset.Position(sel.Pos()).String())
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

func TestEditorTextIsConvertedOnlyByTheEditorFace(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "pkg", "ui")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !isEditorSource(e.Name()) || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(b)
	}
	if len(files) < 50 {
		t.Fatalf("%d editor files found; the scan guards nothing", len(files))
	}
	for _, at := range rawFontUsers(t, files) {
		t.Errorf("an editor file names text.Font outside the face setters, so it could draw unconverted text: %s", at)
	}
}
