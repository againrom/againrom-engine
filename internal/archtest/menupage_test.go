package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// menuPageInspectors are the page-specific headless/picture entry points that
// ask whether one named page is open. Shared open, apply, close, draw and step
// paths read gameMenuPages instead of comparing menuPage to a page constant.
var menuPageInspectors = map[string]bool{
	"headlessGameOptionsFrame": true,
	"HeadlessWaitKey":          true,
	"QuestObjectivePanel":      true,
}

func gameMenuPageConstants(src string) (map[string]bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "pkg/ui/gamemenu.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, decl := range f.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.CONST {
			continue
		}
		inBlock := false
		for _, spec := range d.Specs {
			v := spec.(*ast.ValueSpec)
			if v.Type != nil {
				id, ok := v.Type.(*ast.Ident)
				inBlock = ok && id.Name == "gameMenuPage"
			}
			if inBlock {
				for _, n := range v.Names {
					out[n.Name] = true
				}
			}
		}
	}
	return out, nil
}

func menuPageBranches(files map[string]string, consts map[string]bool) ([]string, error) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []string
	for _, name := range names {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		at := func(n ast.Node, what string) {
			out = append(out, name+":"+strconv.Itoa(fset.Position(n.Pos()).Line)+":"+what)
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil || menuPageInspectors[fd.Name.Name] {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SwitchStmt:
					if sel, ok := x.Tag.(*ast.SelectorExpr); ok && sel.Sel.Name == "menuPage" {
						at(x, "switch on menuPage")
					}
				case *ast.CaseClause:
					for _, e := range x.List {
						if id, ok := e.(*ast.Ident); ok && consts[id.Name] {
							at(e, "case "+id.Name)
						}
					}
				case *ast.BinaryExpr:
					if x.Op == token.EQL || x.Op == token.NEQ {
						if id, ok := x.X.(*ast.Ident); ok && consts[id.Name] {
							at(x, "comparison with "+id.Name)
						} else if id, ok := x.Y.(*ast.Ident); ok && consts[id.Name] {
							at(x, "comparison with "+id.Name)
						}
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out, nil
}

// TestMenuPageNotComparedOutsideRows guards the one-builder rule for game-menu
// pages: no shared code in pkg/ui switches on menuPage or compares it to a
// gameMenuPage constant.
func TestMenuPageNotComparedOutsideRows(t *testing.T) {
	root := moduleRootForTest(t)
	gamemenuSrc, err := os.ReadFile(filepath.Join(root, "pkg", "ui", "gamemenu.go"))
	if err != nil {
		t.Fatal(err)
	}
	consts, err := gameMenuPageConstants(string(gamemenuSrc))
	if err != nil || len(consts) == 0 {
		t.Fatalf("gameMenuPage constants: %v (%d)", err, len(consts))
	}

	probe, err := menuPageBranches(map[string]string{
		"pkg/ui/probe.go": "package ui\n" +
			"func bad(f *flow, page gameMenuPage) {\n" +
			"\tif f.menuPage == gameMenuDiplomacyPage {}\n" +
			"\tif page != gameMenuRoot {}\n" +
			"\tswitch f.menuPage {\n" +
			"\tcase gameMenuKeysPage:\n" +
			"\t}\n" +
			"}\n" +
			"func HeadlessWaitKey(f *flow) { if f.menuPage != gameMenuKeysPage {} }\n",
	}, consts)
	if err != nil {
		t.Fatal(err)
	}
	wantProbe := []string{
		"pkg/ui/probe.go:3:comparison with gameMenuDiplomacyPage",
		"pkg/ui/probe.go:4:comparison with gameMenuRoot",
		"pkg/ui/probe.go:5:switch on menuPage",
		"pkg/ui/probe.go:6:case gameMenuKeysPage",
	}
	if strings.Join(probe, "|") != strings.Join(wantProbe, "|") {
		t.Fatalf("menuPageBranches probe = %q, want %q", probe, wantProbe)
	}

	entries, err := os.ReadDir(filepath.Join(root, "pkg", "ui"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "pkg", "ui", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files["pkg/ui/"+e.Name()] = string(b)
	}
	got, err := menuPageBranches(files, consts)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range got {
		t.Errorf("game-menu page branch outside gameMenuPages: %s", s)
	}
}
