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

// spellBarPainters names each func called compose...SpellBar.
func spellBarPainters(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "compose") && strings.HasSuffix(fn.Name.Name, "SpellBar") {
				out = append(out, name+":"+fn.Name.Name)
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestSpellBarPainterScanNamesEachPainter(t *testing.T) {
	got := spellBarPainters(t, map[string]string{
		"a.go": "package ui\nfunc composeSpellBar() {}\nfunc composeOriginalSpellBar() {}\nfunc composeBar() {}\n",
	})
	if len(got) != 2 || got[0] != "a.go:composeOriginalSpellBar" {
		t.Fatalf("spellBarPainters = %v", got)
	}
}

func TestSpellbookBarHasOnePainter(t *testing.T) {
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
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files["pkg/ui/"+e.Name()] = string(b)
	}
	got := spellBarPainters(t, files)
	if len(got) != 1 || got[0] != "pkg/ui/spellbook.go:composeSpellBar" {
		t.Fatalf("the spellbook bar has one painter, composeSpellBar in pkg/ui/spellbook.go; found %v", got)
	}
}
