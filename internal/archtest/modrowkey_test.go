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

// modRowKeyHelpFile reads the help text of a field key and drops its numbers;
// it names no row.
const modRowKeyHelpFile = "pkg/game/mapeditormodfields.go"

// inlineRowKeySplits names each call in a mod page file of the host that
// splits a variable named key with strings.Split or strings.SplitN.
func inlineRowKeySplits(t *testing.T, files map[string]string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/game/mapeditormod") || strings.HasSuffix(name, "_test.go") || name == modRowKeyHelpFile {
			continue
		}
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) == 0 {
				return true
			}
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || (s.Sel.Name != "Split" && s.Sel.Name != "SplitN") {
				return true
			}
			if p, ok := s.X.(*ast.Ident); !ok || p.Name != "strings" {
				return true
			}
			if a, ok := c.Args[0].(*ast.Ident); ok && a.Name == "key" {
				out = append(out, fset.Position(c.Pos()).String())
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

func TestModRowKeyScanNamesEachInlineSplit(t *testing.T) {
	got := inlineRowKeySplits(t, map[string]string{
		"pkg/game/mapeditormoda.go":      "package game\nfunc f(key string) {\n_ = strings.SplitN(key, \".\", 3)\n_ = strings.Split(key, \".\")\n_ = strings.Split(value, \",\")\n}\n",
		"pkg/game/mapeditormodfields.go": "package game\nfunc f(key string) { _ = strings.Split(key, \".\") }\n",
	})
	if len(got) != 2 {
		t.Fatalf("inlineRowKeySplits = %v", got)
	}
}

// A row key of a mod page is split by ui.ModRowKey or ui.ModRowIDs, through
// modRowKey and modRowIDs, and nowhere inline.
func TestModPagesSplitARowKeyOnlyThroughTheSharedSplit(t *testing.T) {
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
	if _, ok := files["pkg/game/mapeditormodpage.go"]; !ok {
		t.Fatal("pkg/game/mapeditormodpage.go is missing; the scan guards nothing")
	}
	for _, s := range inlineRowKeySplits(t, files) {
		t.Errorf("a mod page splits a row key inline, use modRowKey or modRowIDs: %s", s)
	}
}
