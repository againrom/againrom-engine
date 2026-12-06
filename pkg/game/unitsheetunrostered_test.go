package game

import (
	"reflect"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

// A placement whose owner names no Player is no entity: it keeps the empty
// sheet, and the placements after it take their own entity's.
func TestUnitSheetsSkipAPlacementWhoseOwnerHasNoPlayer(t *testing.T) {
	m := &alm.Map{Width: 40, Height: 40, Units: []alm.Unit{
		{Owner: 1, X: 0x0C80, Y: 0x0C80, ClassID: 7},
		{Owner: 0, X: 0x0D80, Y: 0x0C80, ClassID: 7},
		{Owner: 1, X: 0x0E80, Y: 0x0C80, ClassID: 7},
	}}
	sheets, err := unitSheets(m, &mapload.Table{})
	if err != nil {
		t.Fatalf("unitSheets: %v", err)
	}
	if len(sheets) != 3 {
		t.Fatalf("%d sheets, want one per placement", len(sheets))
	}
	if !reflect.DeepEqual(sheets[1], unitSheet{}) {
		t.Errorf("the ownerless placement has sheet %+v, want none", sheets[1])
	}
	if reflect.DeepEqual(sheets[2], unitSheet{}) {
		t.Error("the placement after the ownerless one has no sheet")
	}
}
