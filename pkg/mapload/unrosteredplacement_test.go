package mapload_test

import (
	"slices"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A unit whose owner slot the map's roster lacks is not placed, in either game:
// the others keep their order and take consecutive entity ids, and the world
// built from them survives its byte form with the same ids and hash.
func TestWithdrawBorderPlacementsDropsAUnitOfAnOwnerTheMapLacks(t *testing.T) {
	second := base.GameROM2.Edition()
	for _, tc := range []struct {
		name  string
		table *mapload.Table
	}{
		{"first game", nil},
		{"second game", &mapload.Table{Edition: &second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owners := []uint32{1, 3, 2, 0, 2}
			var units []alm.Unit
			for i, o := range owners {
				x, y := cellAt(12+2*i, 20)
				units = append(units, alm.Unit{X: x, Y: y, UnitID: uint16(100 + i), Owner: o})
			}
			m := &alm.Map{Width: 40, Height: 36, Units: units, Groups: make([]alm.Group, 2)}

			if got := mapload.WithdrawBorderPlacements(m, nil); got != 2 {
				t.Fatalf("withdrew %d placements, want 2", got)
			}
			w, err := mapload.FromALMWith(m, tc.table, mapload.DifficultyNormal)
			if err != nil {
				t.Fatal(err)
			}
			ents := w.Entities()
			var ids []sim.EntityID
			var mapIDs []uint16
			var got []uint32
			for _, e := range ents {
				ids, mapIDs, got = append(ids, e.ID), append(mapIDs, e.MapUnitID), append(got, e.Owner)
			}
			if !slices.Equal(ids, []sim.EntityID{0, 1, 2}) || !slices.Equal(mapIDs, []uint16{100, 102, 104}) || !slices.Equal(got, []uint32{1, 2, 2}) {
				t.Fatalf("entity ids %v, map ids %v, owners %v", ids, mapIDs, got)
			}
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			hash := w.Hash()
			if err := w.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			after := w.Entities()
			if len(after) != 3 || after[2].ID != 2 || after[2].MapUnitID != 104 || w.Hash() != hash {
				t.Fatalf("after the byte form: %d entities, hash %x, want 3 entities, hash %x", len(after), w.Hash(), hash)
			}
		})
	}
}

// A map with no type-5 record has the one synthesised Player, and a map whose
// roster holds every owner keeps all its placements.
func TestWithdrawBorderPlacementsKeepsEveryRosteredUnit(t *testing.T) {
	x, y := cellAt(20, 20)
	m := &alm.Map{Width: 40, Height: 36, Units: []alm.Unit{{X: x, Y: y, UnitID: 1, Owner: 1}, {X: x, Y: y, UnitID: 2, Owner: 2}}}
	if got := mapload.WithdrawBorderPlacements(m, nil); got != 1 || len(m.Units) != 1 || m.Units[0].UnitID != 1 {
		t.Fatalf("a map with no roster record: withdrew %d, units %+v", got, m.Units)
	}
	m = &alm.Map{Width: 40, Height: 36, Groups: make([]alm.Group, 2), Units: []alm.Unit{{X: x, Y: y, UnitID: 1, Owner: 1}, {X: x, Y: y, UnitID: 2, Owner: 2}}}
	if got := mapload.WithdrawBorderPlacements(m, nil); got != 0 || len(m.Units) != 2 {
		t.Fatalf("a rostered map: withdrew %d, units %+v", got, m.Units)
	}
}
