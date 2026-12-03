package archtest

import (
	"go/types"
	"strings"
	"testing"
)

const editRowBoolCeiling = 0
const editRowFuncCeiling = 0

type rowFieldCounts struct{ bools, funcs int }

func rowFieldCountsOf(root types.Type) map[string]rowFieldCounts {
	counts := map[string]rowFieldCounts{}
	seen := map[types.Type]bool{}
	var visit func(types.Type)
	visit = func(t types.Type) {
		if seen[t] {
			return
		}
		seen[t] = true
		switch v := t.Underlying().(type) {
		case *types.Pointer:
			visit(v.Elem())
		case *types.Map:
			visit(v.Key())
			visit(v.Elem())
		case *types.Array:
			visit(v.Elem())
		case *types.Slice:
			visit(v.Elem())
		case *types.Struct:
			var c rowFieldCounts
			for i := 0; i < v.NumFields(); i++ {
				field := v.Field(i).Type()
				switch f := field.Underlying().(type) {
				case *types.Basic:
					if f.Kind() == types.Bool {
						c.bools++
					}
				case *types.Signature:
					c.funcs++
				}
				visit(field)
			}
			if c != (rowFieldCounts{}) {
				counts[t.String()] = c
			}
		}
	}
	visit(root)
	return counts
}

func TestEditRowHoldsDataAndOneKindsList(t *testing.T) {
	module, err := loadTypeCheckedModule(moduleRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	pkg := packageOfChecked(module.Packages["againrom/pkg/game"])
	row := pkg.Scope().Lookup("editRow")
	if row == nil {
		t.Fatal("editRow is missing")
	}
	ceilings := map[string]rowFieldCounts{
		"againrom/pkg/game.editRow":       {editRowBoolCeiling, editRowFuncCeiling},
		"againrom/pkg/game.cellAdmission": {4, 0},
		"againrom/pkg/game.messageStore":  {1, 1},
		"againrom/pkg/game.ruleOutcome":   {2, 0},
		"againrom/pkg/game.textSource":    {3, 0},
		"againrom/pkg/mapload.MarkRow":    {1, 1},
		"againrom/pkg/mapload.MarkTable":  {1, 0},
	}
	actual := rowFieldCountsOf(row.Type())
	for name, got := range actual {
		if got != ceilings[name] {
			t.Errorf("%s holds %+v, ceiling %+v", name, got, ceilings[name])
		}
	}
	for name, want := range ceilings {
		if _, ok := actual[name]; !ok && want != (rowFieldCounts{}) {
			t.Errorf("drop the unused ceiling for %s", name)
		}
	}
	files := gameSources(t)
	for name, text := range files {
		if strings.Contains(text, "addKinds") {
			t.Errorf("%s names addKinds: the Add palette's kinds are the row's adds", name)
		}
		if name != "mapeditrow.go" && strings.Contains(text, "[]ui.RecordKind{ui.KindEnchantment, ui.KindUnit") {
			t.Errorf("%s lists the Add palette's kinds again", name)
		}
	}
}

func TestEditRowCountsNestedFields(t *testing.T) {
	module := checkedFixture(t, fixturePackage{path: "fixture", files: map[string]string{
		"row.go": `package fixture
type flag bool
type lookup func(int) string
type child struct { a, b flag; f lookup }
type row struct { nodes map[string][]*child; flags map[string]bool; child *child }`,
	}})
	pkg := packageOfChecked(module.Packages["fixture"])
	got := rowFieldCountsOf(pkg.Scope().Lookup("row").Type())
	if len(got) != 1 || got["fixture.child"] != (rowFieldCounts{2, 1}) {
		t.Fatalf("nested field counts %v", got)
	}
}
