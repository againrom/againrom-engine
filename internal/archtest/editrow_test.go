package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// editRowBoolCeiling is the number of bool fields the map editor's game row
// holds. A capability that differs by format is a value, a word or a seam in
// the row; the count may only fall.
const editRowBoolCeiling = 5

// The row holds no more bool fields than the ceiling, and the Add palette's
// record kinds are listed once, in the row.
func TestEditRowHoldsDataAndOneKindsList(t *testing.T) {
	files := gameSources(t)
	src, ok := files["mapeditrow.go"]
	if !ok {
		t.Fatal("pkg/game/mapeditrow.go is missing")
	}
	f, err := parser.ParseFile(token.NewFileSet(), "mapeditrow.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	bools := 0
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "editRow" {
			return true
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			return true
		}
		found = true
		for _, field := range st.Fields.List {
			if id, ok := field.Type.(*ast.Ident); ok && id.Name == "bool" {
				bools += len(field.Names)
			}
		}
		return false
	})
	if !found {
		t.Fatal("editRow is not declared in mapeditrow.go")
	}
	if bools > editRowBoolCeiling {
		t.Errorf("editRow holds %d bool fields, ceiling %d: a format's capability is a value, a word or a seam", bools, editRowBoolCeiling)
	}
	for name, text := range files {
		if strings.Contains(text, "addKinds") {
			t.Errorf("%s names addKinds: the Add palette's kinds are the row's adds", name)
		}
		if name != "mapeditrow.go" && strings.Contains(text, "[]ui.RecordKind{ui.KindEnchantment, ui.KindUnit") {
			t.Errorf("%s lists the Add palette's kinds again", name)
		}
	}
}
