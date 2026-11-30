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

const messageLineFile = "pkg/ui/words.go"

var messageLineEntryPoints = map[string]bool{
	"sayEngine": true, "sayInstall": true, "sayInstallThenEngine": true, "clearMessage": true,
}

// messageLineWriters names each assignment to the town message line (the
// flow's msg field, reached as f.msg or x.flow.msg) in the non-test source of
// pkg/ui that is not inside an entry point.
func messageLineWriters(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/ui/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			entry := name == messageLineFile && fn.Recv != nil && messageLineEntryPoints[fn.Name.Name]
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				a, ok := n.(*ast.AssignStmt)
				if !ok || entry {
					return true
				}
				for _, l := range a.Lhs {
					sel, ok := l.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "msg" {
						continue
					}
					switch x := sel.X.(type) {
					case *ast.Ident:
						if x.Name != "f" {
							continue
						}
					case *ast.SelectorExpr:
						if x.Sel.Name != "flow" {
							continue
						}
					default:
						continue
					}
					out = append(out, fset.Position(a.Pos()).String())
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

func TestMessageLineScanNamesEachWriterOutsideTheEntryPoints(t *testing.T) {
	got := messageLineWriters(t, map[string]string{
		messageLineFile: "package ui\nfunc (f *flow) sayInstall(s string) { f.msg = s }\n",
		"pkg/ui/a.go":   "package ui\nfunc g(a *App, f *flow) { a.flow.msg = \"x\"; f.msg = \"\"; var h flow; h.msg = \"y\" }\n",
	})
	if len(got) != 2 {
		t.Fatalf("messageLineWriters = %v", got)
	}
}

func TestTownMessageLineIsWrittenOnlyByItsEntryPoints(t *testing.T) {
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
	if _, ok := files[messageLineFile]; !ok {
		t.Fatalf("%s is missing; the scan guards nothing", messageLineFile)
	}
	for _, w := range messageLineWriters(t, files) {
		t.Errorf("the town message line is assigned outside its entry points: %s", w)
	}
}
