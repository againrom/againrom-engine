package game

import (
	"reflect"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// The first game's tables hold the values the editor held before they
// became per-install data.
func TestFirstEditorTablesKeepTheirValues(t *testing.T) {
	got := filesOf(base.GameROM1).editorTables
	want := editorTables{
		objectKinds:      []int32{27},
		handoutBuildings: []town.OfferTable{town.TavernTable, town.ShopTable, town.SchoolTable},
		heroChoices: map[string][3][2]string{
			"class": {{"", "editor.mod.anyhero"}, {herokind.Fighter, "editor.message.hero.fighter"}, {herokind.Mage, "editor.message.hero.mage"}},
			"sex":   {{"", "editor.mod.anyhero"}, {herokind.Male, "editor.unit.look.male"}, {herokind.Female, "editor.unit.look.female"}},
		},
		itemSuits: []itemSuit{{mod.SuitAny, "editor.items.for.any"}, {mod.SuitFighter, "editor.items.for.fighter"}, {mod.SuitMage, "editor.items.for.mage"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("first-game tables %+v, want %+v", got, want)
	}
	if !got.isObjectKind(27) || got.isObjectKind(26) {
		t.Error("the Magic Symbol alone lists in Objects")
	}
	if w, ok := got.heroWord("class", "1"); !ok || w != herokind.Fighter {
		t.Errorf("class choice 1 is %q, %v", w, ok)
	}
}

// The second game's tables hold the plain building kinds and nothing the
// research does not name.
func TestSecondEditorTablesHoldOnlyWhatIsNamed(t *testing.T) {
	got := filesOf(base.GameROM2).editorTables
	if !reflect.DeepEqual(got.handoutBuildings, []town.OfferTable{town.InnTable}) {
		t.Errorf("inn buildings %v", got.handoutBuildings)
	}
	if len(got.itemSuits) != 0 || !reflect.DeepEqual(got.heroChoices, modHeroChoices) {
		t.Errorf("second-game tables hold rows no claim names, or lack the inn hero choices: %+v", got)
	}
}

// The Add palette is the row's one list, and the row offers every kind on it.
func TestPaletteKindsAreAddableInTheirFormat(t *testing.T) {
	want := map[alm.Format][]ui.RecordKind{
		alm.FirstFormat: {ui.KindEnchantment, ui.KindUnit, ui.KindStructure, ui.KindSack, ui.KindPlayer,
			ui.KindTrigger, ui.KindMessage, ui.KindAction, ui.KindCondition},
		alm.SecondFormat: {ui.KindEnchantment, ui.KindUnit, ui.KindStructure, ui.KindSack, ui.KindPlayer, ui.KindMessage},
	}
	for format, row := range editRows {
		if !reflect.DeepEqual(row.adds, want[format]) {
			t.Errorf("format %v palette %v, want %v", format, row.adds, want[format])
		}
		for _, k := range row.adds {
			if !row.offersAdd(k) {
				t.Errorf("format %v lists kind %v that its row refuses", format, k)
			}
		}
	}
}

// Every kind on a row's Add palette is added through its row of
// newRecordKinds, and every row is on a palette.
func TestEveryPaletteKindAddsThroughItsRow(t *testing.T) {
	onPalette := map[ui.RecordKind]bool{}
	for format, row := range editRows {
		for _, k := range row.adds {
			onPalette[k] = true
			if nk, ok := newRecordKinds[k]; !ok || (nk.add == nil) == (nk.whole == nil) {
				t.Errorf("format %v palette kind %v has no one-way row", format, k)
			}
		}
	}
	for k := range newRecordKinds {
		if !onPalette[k] {
			t.Errorf("row of kind %v is on no palette", k)
		}
	}
}
