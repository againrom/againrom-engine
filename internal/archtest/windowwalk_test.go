package archtest

import (
	"go/ast"
	"os"
	"strings"
	"testing"
)

// TestWindowsReadTabThroughOneWalk holds the reads of the Tab key in pkg/ui to
// windowWalk and to the functions where Tab is no walk of a window's controls.
func TestWindowsReadTabThroughOneWalk(t *testing.T) {
	allowed := map[string]string{
		"pkg/ui/windowcontrols.go windowWalk":       "the walk itself",
		"pkg/ui/app.go readKeys":                    "the key reader",
		"pkg/ui/app.go stepTownAt":                  "the town panes' mode key (TOWN-355)",
		"pkg/ui/cheatinput.go stepCheatChat":        "the chat line completes a name",
		"pkg/ui/missionbindings.go repeatOtherKeys": "the key's repeat",
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadDrawnTextSources(root)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for name, src := range files {
		if !strings.HasPrefix(name, "pkg/ui/") || !strings.Contains(src, ".PaneMode") {
			continue
		}
		f, err := parseSource(name, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			at := name
			if fn, ok := decl.(*ast.FuncDecl); ok {
				at += " " + fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "PaneMode" {
					found[at] = true
				}
				return true
			})
		}
	}
	for at := range found {
		if allowed[at] == "" {
			t.Errorf("%s reads Tab itself; state the window's controls as a windowSpec", at)
		}
	}
	for at := range allowed {
		if !found[at] {
			t.Errorf("%s reads no Tab any more; remove its entry", at)
		}
	}
}
