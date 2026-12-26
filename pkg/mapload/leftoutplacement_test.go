package mapload_test

import (
	"slices"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/random"
	"againrom/pkg/sim"
)

// A mission start leaves out the units and the items the original makes
// nothing of. The units that stay take consecutive ids and the facings of
// their own records, because a unit left out was built, and drew, first.
func TestAMissionStartLeavesOutWhatTheOriginalLeavesOut(t *testing.T) {
	big := domainRow(0x43, 1)
	big[slotMovement-1] = 2
	table := &mapload.Table{Units: append(bandTable().Units.(defCollection), defEntry{name: "big", params: big})}
	units := []alm.Unit{
		at(12, southRow, 0x40),   // kept
		at(12, southRow, 0x41),   // on the walker's cell
		at(12, southRow, 0x42),   // kept: the flyer has a layer of its own
		at(14, bandTop, 0x40),    // on water
		at(14, bandTop, 0x41),    // kept: the ghost passes water
		at(16, southRow, 0x50),   // no such class
		at(16, southRow, 0x40),   // kept: the unknown one took no cell
		at(18, bandTop-1, 0x43),  // its second row is water
		at(18, southRow, 0x43),   // kept
		at(19, southRow+1, 0x40), // on the big one's far cell
		at(3, southRow, 0x40),    // kept: seated inside the border ring, on column 8
		at(22, 9, 0x40),          // kept: row 9 is open in the first game
	}
	for i := range units {
		units[i].UnitID = uint16(100 + i)
	}
	m := bandMap(units)
	m.AuthoredUnits = slices.Clone(units)
	m.FormatVersion, m.Meta = 990, alm.Meta{Word2C: 1, Word70: 2}
	m.Enchantments = []alm.Enchantment{{X: 5, A: 9}}
	m.LootSection.Body = llJoin(llHead(4, 0, llCell(24), llCell(12), 0),
		llElement(0x0001, 0, 0), llElement(0x0f01, 0, 0), llElement(0x0102, 0, 1), llElement(0x0205, 0, 0))

	refused := func(m *alm.Map, t *mapload.Table, why mapload.Refusal) (out []int) {
		for i, fate := range mapload.PlacementFates(m, t) {
			if fate.Refusal == why {
				out = append(out, i)
			}
		}
		return out
	}
	server := &mapload.Table{UnitKeys: mapload.ServerUnitKeys}
	if got := refused(m, server, mapload.RefusedRow); !slices.Equal(got, []int{11}) {
		t.Errorf("the second game refuses placements %v above row 12 of a session map, want 11", got)
	}
	single := *m
	single.Meta.Word70 = 0xffffffff
	if got := refused(&single, server, mapload.RefusedRow); len(got) != 0 {
		t.Errorf("a negative mode word refuses placements %v, want none", got)
	}

	// A building closes cell 24 and opens cell 25; trees stand on 25 and 26.
	objects := bandMap([]alm.Unit{
		at(24, 16, 0x41), // the ghost stops at a building
		at(26, 16, 0x41), // and at a tree
		at(25, 16, 0x41), // kept: the building's open cell clears the tree
		at(24, 16, 0x42), // kept: the flyer passes both
		at(26, 16, 0x42), // kept
		at(24, 16, 0x40), // the walker stops at both
		at(26, 16, 0x40),
	})
	objects.Overlay = make([]uint8, bandW*bandH)
	objects.Overlay[16*bandW+25], objects.Overlay[16*bandW+26] = 1, 1
	objects.Objects = []alm.Object{place(1, 24, 16, nil)}
	built := &mapload.Table{Units: table.Units, Buildings: bldTable(map[int][]int32{1: bldRow(2, 1, 0b01, 0b11)}).Buildings}
	if got := refused(objects, built, mapload.RefusedGround); !slices.Equal(got, []int{0, 1, 5, 6}) {
		t.Errorf("trees and buildings refuse placements %v, want 0, 1, 5 and 6", got)
	}
	if got := mapload.PlacementFates(m, table)[9]; got != (mapload.PlacementFate{Refusal: mapload.RefusedTaken, By: 8}) {
		t.Errorf("the unit on the big one's cell: %+v", got)
	}

	want := []uint16{100, 102, 104, 106, 108, 110, 111}
	got, missing := mapload.WithdrawPlacementsWithReport(m, table)
	if !slices.Equal(missing, []uint16{105}) {
		t.Errorf("unknown class warning names %v, want unit 105", missing)
	}
	if got != len(units)-len(want) {
		t.Fatalf("%d placements left out, want %d", got, len(units)-len(want))
	}
	const state = 0x2468ace
	w, _, err := mapload.StartCampaignMissionScriptedWith(m, table, mapload.DifficultyNormal, nil, 0, nil, sim.NewOriginalDraws(state))
	if err != nil {
		t.Fatal(err)
	}
	ents, ref, next := w.Entities(), random.MSVC{State: state}, 0
	for _, u := range units {
		facing := uint8(0x40 + ref.Range(0x80))
		if !slices.Contains(want, u.UnitID) {
			continue
		}
		if e := ents[next]; e.ID != sim.EntityID(next) || e.MapUnitID != u.UnitID || e.Facing != facing {
			t.Errorf("entity %d is unit %d facing %#x, want unit %d facing %#x", e.ID, e.MapUnitID, e.Facing, u.UnitID, facing)
		}
		next++
	}
	if len(ents) != len(want) {
		t.Errorf("%d entities, want %d", len(ents), len(want))
	}
	if sacks := w.Sacks(); len(sacks) != 1 || !slices.Equal(sacks[0].Items, []uint16{0x0205}) {
		t.Errorf("sacks %+v, want one with item 0x0205", sacks)
	}
}
