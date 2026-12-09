package words

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// TestARefusalReadsInTheBooksLanguage takes a refusal through Refuse: it
// reads in English as an error and in Russian on the Russian table, a
// refusal it wraps too, and the wrapped one stays reachable. Every refusal
// id of the map editor's commands has an English and a Russian row taking
// the same figures.
func TestARefusalReadsInTheBooksLanguage(t *testing.T) {
	inner := Refuse("editor.refusal.unknown_argument", "x")
	err := Refuse("editor.refusal.node", 3, inner)
	if got, want := err.Error(), `node 3: unknown argument "x"`; got != want {
		t.Errorf("English refusal %q, want %q", got, want)
	}
	if got, want := Said(For("ru"), err), `узел 3: неизвестный аргумент "x"`; got != want {
		t.Errorf("Russian refusal %q, want %q", got, want)
	}
	if !errors.Is(err, inner) {
		t.Error("the refusal does not wrap the refusal its %w figure holds")
	}

	en, ru := For("en"), For("ru")
	verbs := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)
	files, err := filepath.Glob(filepath.Join("../ui", "mapeditorcommand*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no map editor command files: %v", err)
	}
	ids := map[string]bool{}
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Refuse" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: a refusal id that is no literal", filepath.Base(name))
				return true
			}
			id, _ := strconv.Unquote(lit.Value)
			ids[id] = true
			return true
		})
	}
	if len(ids) < 200 {
		t.Fatalf("%d refusal ids found; the scan went blind", len(ids))
	}
	for id := range ids {
		e, r := en.Text(id), ru.Text(id)
		if e == id || r == id || r == e && verbs.ReplaceAllString(e, "") != ": " {
			t.Errorf("refusal %s lacks an English or a Russian row: %q / %q", id, e, r)
			continue
		}
		if !slices.Equal(verbs.FindAllString(e, -1), verbs.FindAllString(r, -1)) {
			t.Errorf("refusal %s: English %q and Russian %q take other figures", id, e, r)
		}
	}
}
