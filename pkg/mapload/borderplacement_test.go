package mapload_test

import (
	"image"
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
)

func cellAt(x, y int) (fx, fy uint32) { return uint32(x) << 8, uint32(y) << 8 }

// A ring placement is seated on the nearest inner cell, an inner one stays
// where it is, and all keep their order (MISSION-172, R2-ENGINE-2094).
func TestWithdrawBorderPlacementsSeatsARingUnitOnTheNearestInnerCell(t *testing.T) {
	t.Parallel()
	const w, h = 40, 36
	cells := [][2]int{
		{20, 20},          // interior
		{0, 20},           // ring, west edge
		{7, 20},           // ring, innermost west column
		{8, 20},           // interior
		{20, 7},           // ring, innermost north row
		{20, 8},           // interior, first row after the ring
		{w - 8, 20},       // ring, innermost east column
		{w - 9, 20},       // interior, last column before the ring
		{20, h - 8},       // ring, innermost south row
		{20, h - 9},       // interior, last row before the ring
		{43 % w, 136 % h}, // ring on the south side
	}
	var units []alm.Unit
	for i, c := range cells {
		x, y := cellAt(c[0], c[1])
		units = append(units, alm.Unit{X: x, Y: y, UnitID: uint16(100 + i), Owner: 1})
	}
	m := &alm.Map{Width: w, Height: h, Units: units}

	if got := mapload.WithdrawBorderPlacements(m, nil); got != 0 {
		t.Fatalf("withdrew %d placements, want none", got)
	}
	want := [][2]int{{20, 20}, {8, 20}, {8, 20}, {8, 20}, {20, 8}, {20, 8}, {w - 9, 20}, {w - 9, 20}, {20, h - 9}, {20, h - 9}, {8, h - 9}}
	if len(m.Units) != len(want) {
		t.Fatalf("%d units stay, want %d", len(m.Units), len(want))
	}
	for i, u := range m.Units {
		if got := [2]int{int(u.X >> 8), int(u.Y >> 8)}; got != want[i] || u.UnitID != uint16(100+i) {
			t.Errorf("unit %d of cell %v stands on %v, want unit %d on %v", u.UnitID, cells[i], got, 100+i, want[i])
		}
	}
	if again := mapload.WithdrawBorderPlacements(m, nil); again != 0 {
		t.Fatalf("a second pass withdrew %d placements, want 0", again)
	}
	if mapload.WithdrawBorderPlacements(nil, nil) != 0 {
		t.Fatal("nil map withdrew placements")
	}
}

// The playable area is the cells InBorderRing leaves; a map of 16 cells or
// fewer on an axis has none.
func TestPlayableIsTheCellsInsideTheRing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		w, h int
		want image.Rectangle
	}{{40, 36, image.Rect(8, 8, 32, 28)}, {64, 64, image.Rect(8, 8, 56, 56)}, {17, 40, image.Rect(8, 8, 9, 32)}, {16, 64, image.Rectangle{}}, {0, 0, image.Rectangle{}}} {
		m := &alm.Map{Width: c.w, Height: c.h}
		got := mapload.Playable(m)
		if got != c.want {
			t.Fatalf("%dx%d: playable %v, want %v", c.w, c.h, got, c.want)
		}
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				if mapload.InBorderRing(m, x, y) == image.Pt(x, y).In(got) {
					t.Fatalf("%dx%d: cell %d,%d disagrees with the ring", c.w, c.h, x, y)
				}
			}
		}
	}
}

// A record whose owner names no Player yields no actor from a world built
// straight from a map, and the mission-start withdrawal drops the same record.
func TestFromALMWithDropsOwnerlessRecord(t *testing.T) {
	t.Parallel()
	const w, h = 40, 36
	build := func() *alm.Map {
		var units []alm.Unit
		for i, owner := range []uint32{1, 0, 1, 2} {
			x, y := cellAt(20+i, 20)
			units = append(units, alm.Unit{X: x, Y: y, UnitID: uint16(100 + i), Owner: owner})
		}
		return &alm.Map{Width: w, Height: h, Units: units}
	}
	// The roster has one Player, so owners 0 and 2 name none.
	m := build()
	world, err := mapload.FromALMWith(m, &mapload.Table{}, mapload.DifficultyNormal)
	if err != nil {
		t.Fatalf("FromALMWith: %v", err)
	}
	if got := len(world.Entities()); got != 2 {
		t.Fatalf("world has %d actors, want 2", got)
	}
	if len(m.Units) != 4 {
		t.Fatalf("FromALMWith changed the caller's map: %d units", len(m.Units))
	}
	start := build()
	if got := mapload.WithdrawBorderPlacements(start, nil); got != 2 {
		t.Fatalf("mission start withdrew %d records, want 2", got)
	}
	if len(start.Units) != 2 || start.Units[0].UnitID != 100 || start.Units[1].UnitID != 102 {
		t.Fatalf("mission start kept %+v", start.Units)
	}
}
