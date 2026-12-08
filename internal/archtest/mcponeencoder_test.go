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

// mcpOneEncoderBreaks names a plainFields method and a modPending call in a
// tool's decode: fieldState and confirmedFor are the one builders.
func mcpOneEncoderBreaks(t *testing.T, files map[string]string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/ui/mapeditor") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Name.Name == "plainFields" {
				out = append(out, fset.Position(fn.Pos()).String())
			}
			if !strings.HasPrefix(fn.Name.Name, "decode") || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "modPending" {
						out = append(out, fset.Position(c.Pos()).String())
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

func TestMCPOneEncoderScanNamesEachBreak(t *testing.T) {
	got := mcpOneEncoderBreaks(t, map[string]string{
		"pkg/ui/mapeditorx.go": "package ui\nfunc (e *E) plainFields() {}\nfunc (e *E) decodeX() { e.modPending() }\nfunc (e *E) other() { e.modPending() }\n",
	})
	if len(got) != 2 {
		t.Fatalf("mcpOneEncoderBreaks = %v", got)
	}
}

func TestMCPFieldsAndConfirmedAnswersHaveOneBuilder(t *testing.T) {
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
	if _, ok := files["pkg/ui/mapeditormcp.go"]; !ok {
		t.Fatal("pkg/ui/mapeditormcp.go is missing; the scan guards nothing")
	}
	for _, s := range mcpOneEncoderBreaks(t, files) {
		t.Errorf("a second field encoder or a tool's own confirmed-answer test: %s", s)
	}
}
