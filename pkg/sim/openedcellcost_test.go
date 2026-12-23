package sim

import (
	"encoding/binary"
	"slices"
	"testing"
)

// Two ways of equal length lead through a wall: a gap of plain ground at cost
// 8 and a deck a Building opens at the cracked-ground cost 6 (TERR-STRUCT-071,
// R2-ENGINE-4545). Both searches take the deck on whichever side it lies, the
// step reads the same byte, and the deck's record keeps the ground's cost 8.
func TestRouteSearchPricesAnOpenedBuildingCell(t *testing.T) {
	b := Bounds{Width: 16, Height: 16}
	n := int(b.Width * b.Height)
	for _, rows := range [][2]int32{{6, 10}, {10, 6}} {
		deck, gap := rows[0], rows[1]
		block, cost := make([]byte, n), make([]byte, n)
		for i := range cost {
			cost[i] = 8
			if x, y := i%16, int32(i/16); x >= 7 && x <= 9 && y != gap {
				block[i] = blockGround
			}
		}
		w, err := NewTerrainWorld(1, b, ModeCanonical, Terrain{Block: block, Cost: cost},
			[]Entity{{ID: 1, X: 3, Y: 8, HP: 10, MaxHP: 10, Domain: DomainGround}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		st := Structure{ID: 1, Kind: 33, Col: 7, Row: deck, Width: 3, Height: 1, Attach: 7}
		w.DeclareStructures([]Structure{st})
		base := &SavedCellPlanes{Costs: [11]byte{255, 8, 8, 8, 14, 6, 12, 8, 16, 8, 6}}
		if err := w.ConstructSavedCellPlanes(CellPlaneStart{Base: base}); err != nil {
			t.Fatal(err)
		}
		source := SavedStructure{ID: 1, Class: GeneratedBuilding, SourceKey: 21, RuntimeID: 31,
			Position: [12]byte{7, byte(deck)}, Kind: 33}
		source.Base52[14], source.Base52[15] = st.Width, st.Height
		binary.LittleEndian.PutUint32(source.Base52[18:], st.Blocking)
		var cells []SavedStructureCell
		for x := uint16(7); x <= 9; x++ {
			key := uint16(deck)<<8 | x
			cells = append(cells, SavedStructureCell{Cell: key, ID: 1, HasStructure: true,
				BaselineCost: w.savedCellPlanes.Cost[key], BaselineStatic: w.savedCellPlanes.Static[key]})
		}
		if err := w.ConstructSavedStructures([]SavedStructure{source}, cells); err != nil {
			t.Fatal(err)
		}
		for _, c := range cells {
			at := cell{x: int32(c.Cell & 255), y: deck}
			if route, step, kept := w.RouteCost(at.x, at.y), w.costAt(at), w.motionCell(c.Cell).Payload[0]; route != 6 || step != 6 || kept != 8 {
				t.Errorf("deck cell %04x: route cost %d, step cost %d, kept ground cost %d, want 6, 6 and 8", c.Cell, route, step, kept)
			}
		}
		s := newRouteScratch(w)
		wave, _ := w.canonicalRoute(s, 0, unitRelation, noWindow, flatBudget, exactGoal, 13, 8)
		best, _ := w.optimisedRoute(s, 0, unitRelation, noWindow, exactGoal, 13, 8)
		for name, route := range map[string][]cell{"wave": wave, "optimised": best} {
			if !slices.Contains(route, cell{x: 8, y: deck}) {
				t.Errorf("deck at row %d: the %s route %v does not cross it", deck, name, route)
			}
		}
	}
}
