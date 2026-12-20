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

// brushModeNames are the editor's brush modes other than brushOff. Code reads
// what a mode does from its brushModes row and never compares the mode.
var brushModeNames = map[string]bool{"brushTerrain": true, "brushHeight": true, "brushObjects": true, "brushPassability": true, "brushBridge": true}

// brushModeBranches are the places in source that compare a brush mode with
// == or != or name one in a switch case.
func brushModeBranches(t *testing.T, name, source string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	mode := func(x ast.Expr) bool {
		id, ok := x.(*ast.Ident)
		return ok && brushModeNames[id.Name]
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if (n.Op == token.EQL || n.Op == token.NEQ) && (mode(n.X) || mode(n.Y)) {
				out = append(out, fset.Position(n.Pos()).String())
			}
		case *ast.CaseClause:
			for _, x := range n.List {
				if mode(x) {
					out = append(out, fset.Position(x.Pos()).String())
				}
			}
		}
		return true
	})
	return out
}

// TestBrushModeIsReadFromItsRow: no production file of pkg/ui branches on a
// brush mode's identity; each reader takes the shown mode's brushModes row.
func TestBrushModeIsReadFromItsRow(t *testing.T) {
	probe := "package ui\nfunc f(m, n int) { _ = m == brushBridge; _ = m != brushOff; _ = s[brushHeight]\n switch m { case brushTerrain: } }\n"
	if got := brushModeBranches(t, "probe.go", probe); len(got) != 2 {
		t.Fatalf("the scan found %v in the probe, want its two branches", got)
	}
	dir := filepath.Join(moduleRootForTest(t), "pkg", "ui")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		hits = append(hits, brushModeBranches(t, name, string(src))...)
	}
	sort.Strings(hits)
	if len(hits) != 0 {
		t.Fatalf("brush mode compared outside its row: %v", hits)
	}
}
