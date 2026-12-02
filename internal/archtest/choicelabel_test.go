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

func isChoiceType(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == "InspectionChoice"
}

// bareWordLabel reports whether lit, a choice literal, takes its Label from a
// bare word call, which is host UTF-8 and not the font's encoding.
func bareWordLabel(lit *ast.CompositeLit) bool {
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "Label" {
			continue
		}
		if c, ok := kv.Value.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "word" {
				return true
			}
		}
	}
	return false
}

func bareWordChoiceLabels(t *testing.T, files map[string]string) []string {
	t.Helper()
	fset := token.NewFileSet()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/game/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			var rows []*ast.CompositeLit
			switch {
			case isChoiceType(lit.Type):
				rows = append(rows, lit)
			default:
				if a, ok := lit.Type.(*ast.ArrayType); ok && isChoiceType(a.Elt) {
					for _, e := range lit.Elts {
						if row, ok := e.(*ast.CompositeLit); ok && row.Type == nil {
							rows = append(rows, row)
						}
					}
				}
			}
			for _, row := range rows {
				if bareWordLabel(row) {
					out = append(out, fset.Position(row.Pos()).String())
				}
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

func TestChoiceScanNamesEachBareWordLabel(t *testing.T) {
	got := bareWordChoiceLabels(t, map[string]string{
		"pkg/game/a.go": "package game\nvar a = ui.InspectionChoice{Label: x.word(\"k\")}\nvar b = []ui.InspectionChoice{{Label: x.word(\"k\")}, {Label: x.inspectionUTF8(x.word(\"k\"))}}\nvar c = ui.InspectionChoice{Label: x.inspectionUTF8(x.word(\"k\"))}\n",
	})
	if len(got) != 2 {
		t.Fatalf("bareWordChoiceLabels = %v", got)
	}
}

// A choice label is in the font's encoding; a word is UTF-8, so the label of a
// choice is never a bare word call. wordChoice and textChoice encode.
func TestChoiceLabelsAreNeverABareWord(t *testing.T) {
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
	if _, ok := files["pkg/game/mapinspection.go"]; !ok {
		t.Fatal("pkg/game/mapinspection.go is missing; the scan guards nothing")
	}
	for _, s := range bareWordChoiceLabels(t, files) {
		t.Errorf("a choice label is a bare word call, use wordChoice: %s", s)
	}
}
