package sim

import "testing"

func TestEachGameBuildsItsCastApproachRow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		dialect ScriptDialect
		want    castApproachRow
	}{
		{"first game", ScriptROM1, castApproachRow{unitPursuit: true, cellWalk: true, armEndsOtherWalk: true}},
		{"second game", ScriptROM2, castApproachRow{}},
	} {
		got := newGameProfile(tc.dialect).castApproach
		if got.unitPursuit != tc.want.unitPursuit {
			t.Errorf("%s: at a unit, pursuit entry = %v, want %v", tc.name, got.unitPursuit, tc.want.unitPursuit)
		}
		if got.cellWalk != tc.want.cellWalk {
			t.Errorf("%s: at a cell, walk = %v, want %v", tc.name, got.cellWalk, tc.want.cellWalk)
		}
		if got.armEndsOtherWalk != tc.want.armEndsOtherWalk {
			t.Errorf("%s: at arm, ends another walk = %v, want %v", tc.name, got.armEndsOtherWalk, tc.want.armEndsOtherWalk)
		}
	}
}
