package sim

import (
	"slices"
	"testing"
)

// leaveDraws answers each bounded draw from a queue in call order and logs
// each draw's width.
type leaveDraws struct {
	answers []int32
	widths  []int32
}

func (s *leaveDraws) draw(n int32) int32 {
	s.widths = append(s.widths, n)
	if len(s.answers) == 0 {
		return 0
	}
	v := s.answers[0]
	s.answers = s.answers[1:]
	return min(v, n)
}

// leaveWorld puts hero 1 inside a building of class from entry on a 40 x 40
// map, then stands a summoned unit on every taken cell.
func leaveWorld(t *testing.T, d ScriptDialect, visits bool, class VisitClass, entry CellPoint, taken ...CellPoint) (*World, int) {
	t.Helper()
	var script *Script
	if d == ScriptROM2 {
		script = secondGameScript(t, nil, nil, nil)
	}
	kind := uint16(34)
	if class == VisitInn {
		kind = 67
	}
	hero := Entity{ID: 1, Owner: SelfSlot, X: entry.X, Y: entry.Y, HP: 40, MaxHP: 40}
	building := Structure{ID: 0, Kind: kind, Col: 30, Row: 30, Width: 1, Height: 1}
	w, err := NewStructuredWorld(7, Bounds{Width: 40, Height: 40}, ModeCanonical, Terrain{}, []Entity{hero}, script,
		Relations{}, nil, nil, nil, GhostTemplate{}, []Structure{building})
	if err != nil {
		t.Fatal(err)
	}
	if w.game.dialect != d {
		t.Fatalf("world dialect %d, want %d", w.game.dialect, d)
	}
	w.SetBuildingVisits(visits, []EntityID{1})
	i := indexOfEntity(w.entities, 1)
	w.enterBuilding(i, w.structures[0], class)
	if !w.entities[i].OffMap {
		t.Fatal("the hero did not go off the map")
	}
	for _, c := range taken {
		id, err := w.CheatSummon(Entity{Owner: 3, HP: 50, MaxHP: 50}, nil, [EquipSlots]ItemInstance{}, c.X, c.Y)
		if err != nil {
			t.Fatal(err)
		}
		if e, _ := w.Entity(id); e.X != c.X || e.Y != c.Y {
			t.Fatalf("blocker stands at %d,%d, want %v", e.X, e.Y, c)
		}
	}
	return w, i
}

func leftAt(t *testing.T, w *World, i int) CellPoint {
	t.Helper()
	w.leaveBuilding(i)
	e := w.entities[i]
	if e.OffMap {
		t.Fatal("the hero is still off the map")
	}
	return CellPoint{e.X, e.Y}
}

// leavePairs answers the two radius 0 tries and then six radius 3 tries, each
// try's draws in call order.
func leavePairs(first, second int32) []int32 {
	out := []int32{0, 0, 0, 0}
	for range 6 {
		out = append(out, first, second)
	}
	return out
}

func TestSessionLeaveStandsOnItsFreeEntryCell(t *testing.T) {
	for _, class := range []VisitClass{VisitShop, VisitInn} {
		w, i := leaveWorld(t, ScriptROM2, true, class, CellPoint{20, 20})
		draws := &leaveDraws{}
		w.rng.scripted = draws
		if at := leftAt(t, w, i); at != (CellPoint{20, 20}) {
			t.Fatalf("class %d: left at %v, want the entry cell 20,20", class, at)
		}
		if !slices.Equal(draws.widths, []int32{0, 0}) {
			t.Fatalf("class %d: draw widths %v, want one radius 0 try", class, draws.widths)
		}
	}
}

func TestSessionLeaveDrawsYThenXUnderAFixedSeed(t *testing.T) {
	for _, class := range []VisitClass{VisitShop, VisitInn} {
		w, i := leaveWorld(t, ScriptROM2, true, class, CellPoint{20, 20}, CellPoint{20, 20})
		stream := w.rng
		for range 4 {
			stream.uniform(0)
		}
		dy, dx := stream.uniform(3), stream.uniform(3)
		if dx == dy {
			t.Fatalf("seed 7 draws %d twice; the draw order is not observable", dx)
		}
		want := CellPoint{19 + dx, 19 + dy}
		if at := leftAt(t, w, i); at != want {
			t.Fatalf("class %d: left at %v, want %v (y drawn %d first, x %d second)", class, at, want, dy, dx)
		}
		if w.rng.state != stream.state {
			t.Fatalf("class %d: stream state %x after the leave, want %x after six draws", class, w.rng.state, stream.state)
		}
	}
}

func TestSessionLeaveScansXMajorWhenEveryRandomCellIsTaken(t *testing.T) {
	for _, class := range []VisitClass{VisitShop, VisitInn} {
		// Every random try draws y' = 0 and x' = 2: cell 21,19, taken.
		w, i := leaveWorld(t, ScriptROM2, true, class, CellPoint{20, 20},
			CellPoint{20, 20}, CellPoint{21, 19}, CellPoint{19, 19})
		draws := &leaveDraws{answers: leavePairs(0, 2)}
		w.rng.scripted = draws
		if at := leftAt(t, w, i); at != (CellPoint{19, 20}) {
			t.Fatalf("class %d: left at %v, want 19,20, the scan's first free cell with x outer", class, at)
		}
		want := []int32{0, 0, 0, 0}
		for range 12 {
			want = append(want, 3)
		}
		if !slices.Equal(draws.widths, want) {
			t.Fatalf("class %d: draw widths %v, want %v", class, draws.widths, want)
		}
	}
}

func TestSessionLeaveClampsAndSkipsRowsBelowTwelve(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry CellPoint
		taken []CellPoint
		want  CellPoint
	}{
		// Every random try is 19,11 and skipped; the scan skips row 11 and
		// finds 19,12 taken.
		{"row bound", CellPoint{20, 12}, []CellPoint{{20, 12}, {19, 12}}, CellPoint{19, 13}},
		// The first random try draws 7,19 and is clamped to 8,19.
		{"band clamp", CellPoint{8, 20}, []CellPoint{{8, 20}}, CellPoint{8, 19}},
	} {
		w, i := leaveWorld(t, ScriptROM2, true, VisitShop, tc.entry, tc.taken...)
		w.rng.scripted = &leaveDraws{answers: leavePairs(0, 0)}
		if at := leftAt(t, w, i); at != tc.want {
			t.Fatalf("%s: left at %v, want %v", tc.name, at, tc.want)
		}
	}
}

func TestSessionLeaveWithNoPassingCellStandsOnTheNearestFreeCell(t *testing.T) {
	var taken []CellPoint
	for y := int32(19); y <= 22; y++ {
		for x := int32(19); x <= 22; x++ {
			taken = append(taken, CellPoint{x, y})
		}
	}
	w, i := leaveWorld(t, ScriptROM2, true, VisitInn, CellPoint{20, 20}, taken...)
	if at := leftAt(t, w, i); at != (CellPoint{20, 18}) {
		t.Fatalf("left at %v, want 20,18, the nearest free cell first in row order", at)
	}
}

func TestFirstGameAndCampaignLeavesKeepTheReturnSearch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		d      ScriptDialect
		visits bool
		class  VisitClass
	}{
		{"first game session Shop", ScriptROM1, true, VisitShop},
		{"second game campaign Inn", ScriptROM2, false, VisitInn},
	} {
		// The return search draws x first: x' = 0, y' = 2 is cell 19,21.
		w, i := leaveWorld(t, tc.d, tc.visits, tc.class, CellPoint{20, 20}, CellPoint{20, 20})
		w.rng.scripted = &leaveDraws{answers: leavePairs(0, 2)}
		if at := leftAt(t, w, i); at != (CellPoint{19, 21}) {
			t.Fatalf("%s: left at %v, want 19,21", tc.name, at)
		}
	}
}

func TestSessionLeaveFromInsideTheBandStartsRadiusThreeOnTheClampedCell(t *testing.T) {
	// Entry 5,20 is clamped to 8,20, which is free: the hero stands there.
	w, i := leaveWorld(t, ScriptROM2, true, VisitShop, CellPoint{5, 20})
	if at := leftAt(t, w, i); at != (CellPoint{8, 20}) {
		t.Fatalf("left at %v, want the clamped cell 8,20", at)
	}
	// With 8,20 taken, radius 3 starts from 8,20: y' = 20-1+2 and x' = 8-1+2.
	// An unclamped origin 5,20 would give x' 6, clamped to 8.
	w, i = leaveWorld(t, ScriptROM2, true, VisitShop, CellPoint{5, 20}, CellPoint{8, 20})
	w.rng.scripted = &leaveDraws{answers: leavePairs(2, 2)}
	if at := leftAt(t, w, i); at != (CellPoint{9, 21}) {
		t.Fatalf("left at %v, want 9,21 drawn from the clamped origin", at)
	}
}

func TestSecondPlacementSkipsRowsBelowTwelveOnASessionMapOnly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		visits bool
		want   CellPoint
	}{
		// Every try draws 0,0, which is 19,11 around 20,12. A session map
		// skips each such try and then row 11 of the scan.
		{"session map", true, CellPoint{19, 12}},
		{"campaign", false, CellPoint{19, 11}},
	} {
		w, i := leaveWorld(t, ScriptROM2, tc.visits, VisitShop, CellPoint{20, 12})
		w.rng.scripted = &leaveDraws{}
		x, y, ok := secondPlacement(20, 12, 3)(w, i)
		if !ok || (CellPoint{x, y}) != tc.want {
			t.Fatalf("%s: placed at %d,%d (%v), want %v", tc.name, x, y, ok, tc.want)
		}
		ox, oy, ok := outpostPlacement(20, 12, 3)(w, i)
		if !ok || (CellPoint{ox, oy}) != tc.want {
			t.Fatalf("%s: outpost placed at %d,%d (%v), want %v", tc.name, ox, oy, ok, tc.want)
		}
	}
}
