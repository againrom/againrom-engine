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

// TestEveryScreenStepsThroughItsHandler states that App.step reaches a
// screen's own step only through its screenHandlers row: no switch on the
// screen and no direct call of a screen step. A screen's name, Escape and list
// stand on its row too. The cutscene overlay is one
// function that Draw and headlessFrame both call, and only it composes the
// movie frame.
func TestEveryScreenStepsThroughItsHandler(t *testing.T) {
	root := moduleRootForTest(t)
	dir := filepath.Join(root, "pkg", "ui")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	screenSteps := map[string]bool{"stepMap": true, "stepChargen": true, "stepMedia": true, "stepTownAt": true, "stepGameMenu": true, "stepMenu": true}
	rowReaders := map[string]bool{"app.go step": true, "flow.go String": true, "flow.go escape": true, "headless.go headlessList": true, "headless.go HeadlessRows": true}
	overlayCallers := map[string]bool{}
	sawStep := false
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			step := e.Name() == "app.go" && fd.Recv != nil && fd.Name.Name == "step"
			sawStep = sawStep || step
			reader := fd.Recv != nil && rowReaders[e.Name()+" "+fd.Name.Name]
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SwitchStmt:
					if tag := exprText(n.Tag); reader && (tag == "s" || strings.HasSuffix(tag, ".screen")) {
						t.Errorf("%s: %s switches on the screen; read its screenHandlers row", e.Name(), fd.Name.Name)
					}
				case *ast.CallExpr:
					sel, ok := n.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if step && screenSteps[sel.Sel.Name] {
						t.Errorf("App.step calls %s directly; a screen steps through its screenHandlers row", sel.Sel.Name)
					}
					if sel.Sel.Name == "cutsceneOverlay" {
						overlayCallers[fd.Name.Name] = true
					}
					if sel.Sel.Name == "composeCutscene" && fd.Name.Name != "cutsceneOverlay" {
						t.Errorf("%s: %s composes the movie frame; the cutscene overlay is cutsceneOverlay", e.Name(), fd.Name.Name)
					}
				}
				return true
			})
		}
	}
	if !sawStep {
		t.Fatal("pkg/ui/app.go declares no App.step; the scan guards nothing")
	}
	for _, fn := range []string{"Draw", "headlessFrame"} {
		if !overlayCallers[fn] {
			t.Errorf("%s does not ask cutsceneOverlay before any screen draws", fn)
		}
	}
}

func exprText(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprText(e.X) + "." + e.Sel.Name
	}
	return ""
}
