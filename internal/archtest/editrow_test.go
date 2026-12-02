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

// editRowFuncCeiling is the number of func-typed fields the row holds. The
// logic lives in one builder that reads the row; the count may only fall.
const editRowFuncCeiling = 3

// The row holds no more bool or func fields than the ceilings, and the Add
// palette's record kinds are listed once, in the row.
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
	bools, funcs := 0, 0
	var foundRow, foundBag bool
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok || spec.Name.Name != "editRow" && spec.Name.Name != "bagCodec" {
			return true
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			return true
		}
		if spec.Name.Name == "bagCodec" {
			foundBag = true
			for _, field := range st.Fields.List {
				id, ok := field.Type.(*ast.Ident)
				if _, fn := field.Type.(*ast.FuncType); fn || ok && id.Name == "bool" {
					t.Errorf("bagCodec field %v selects logic; use the stock field names", field.Names)
				}
			}
			return false
		}
		foundRow = true
		for _, field := range st.Fields.List {
			if id, ok := field.Type.(*ast.Ident); ok && id.Name == "bool" {
				bools += len(field.Names)
			}
			if _, ok := field.Type.(*ast.FuncType); ok {
				funcs += len(field.Names)
			}
		}
		return false
	})
	if !foundRow || !foundBag {
		t.Fatal("mapeditrow.go must declare editRow and bagCodec")
	}
	if bools > editRowBoolCeiling {
		t.Errorf("editRow holds %d bool fields, ceiling %d: a format's capability is a value, a word or a seam", bools, editRowBoolCeiling)
	}
	if funcs > editRowFuncCeiling {
		t.Errorf("editRow holds %d func fields, ceiling %d: a function in the row is a second builder", funcs, editRowFuncCeiling)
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
