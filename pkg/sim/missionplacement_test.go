package sim

import (
	"reflect"
	"testing"
)

func TestMissionPlacementOriginalCandidateControls(t *testing.T) {
	for _, c := range []struct {
		population int
		radius     int32
	}{
		{0, 5}, {1, 5}, {3, 5}, {4, 6}, {9, 7}, {63, 11}, {63503, 255}, {63504, 0},
	} {
		if got := missionPlacementRadius(c.population); got != c.radius {
			t.Errorf("population %d radius %d, want %d", c.population, got, c.radius)
		}
	}
	// Only the units of the member's own player widen his square.
	units := make([]Entity, 9)
	for i := range units {
		units[i].Owner = 1 + uint32(i%5)/4
	}
	if a, b := partyRadius(units, 0), partyRadius(units, 4); a != 6 || b != 5 {
		t.Fatalf("radius %d of eight units, %d of one, want 6 and 5", a, b)
	}
	draws := 0
	draw := func(limit int32) int32 {
		if limit != 32767 {
			t.Fatalf("random source limit %d", limit)
		}
		draws++
		if draws%2 == 1 {
			return 0
		}
		return 32767
	}
	free := func(x, y int32) (int32, int32) { return x, y }
	anyRow := func(int32) bool { return false }
	x, y, ok := missionPlacementCell(20, 30, 5, draw, free, anyRow, func(x, y int32) bool { return true })
	if !ok || x != 23 || y != 28 || draws != 2 {
		t.Fatalf("y-first endpoint control: (%d,%d), success %v, draws %d", x, y, ok, draws)
	}

	draws = 0
	var attempts [][2]int32
	x, y, ok = missionPlacementCell(20, 30, 5, draw, free, anyRow, func(x, y int32) bool {
		attempts = append(attempts, [2]int32{x, y})
		return false
	})
	if ok || draws != 28 || len(attempts) != 39 || attempts[38] != [2]int32{x, y} {
		t.Fatalf("refusal control: success %v, draws %d, attempts %d, left at (%d,%d)", ok, draws, len(attempts), x, y)
	}
	want := [][2]int32{{18, 28}, {18, 29}, {18, 30}, {18, 31}, {18, 32}, {19, 28}}
	if !reflect.DeepEqual(attempts[14:20], want) || attempts[38] != [2]int32{22, 32} {
		t.Fatalf("fallback order or odd-radius extent: %v", attempts[14:])
	}
	draws = 0
	attempts = nil
	missionPlacementCell(20, 30, 0, draw, free, anyRow, func(x, y int32) bool {
		attempts = append(attempts, [2]int32{x, y})
		return false
	})
	if draws != 0 || !reflect.DeepEqual(attempts, [][2]int32{{20, 30}, {20, 30}}) {
		t.Fatalf("radius zero consumed randomness or searched: %v / %d draws", attempts, draws)
	}
	// A session map of the second game keeps every row below 12 free: a skipped
	// try has drawn both values, and the scan leaves the row out.
	draws, attempts = 0, nil
	session := World{visits: true}
	missionPlacementCell(20, 11, 5, draw, free, func(y int32) bool { return secondGameSearch.skips(&session, y) }, func(x, y int32) bool {
		attempts = append(attempts, [2]int32{x, y})
		return false
	})
	if draws != 28 || len(attempts) != 10 || attempts[0] != [2]int32{18, 12} || attempts[9] != [2]int32{22, 13} {
		t.Fatalf("session row bound: attempts %v / %d draws", attempts, draws)
	}
	first := World{bounds: Bounds{Width: 80, Height: 72}}
	for _, c := range [][4]int32{{7, 30, 8, 30}, {8, 71, 8, 63}, {72, 0, 71, 8}, {-1, 64, 71, 63}} {
		if x, y := first.seatClamp(c[0], c[1]); x != c[2] || y != c[3] {
			t.Fatalf("candidate (%d,%d) is seated at (%d,%d), want (%d,%d)", c[0], c[1], x, y, c[2], c[3])
		}
	}
}

func TestMissionPlacementPreservesSavedCellsAndRespectsWholeFootprints(t *testing.T) {
	b := Bounds{Width: 40, Height: 40}
	grid := make([]byte, 1600)
	grid[21*40+21] = blockGround
	ents := []Entity{
		{ID: 0, Owner: 2, X: 20, Y: 20, HP: 100, MaxHP: 100},
		{ID: 1, Owner: SelfSlot, TokenSize: 2, HP: 100, MaxHP: 100},
		{ID: 2, Owner: SelfSlot, X: 21, Y: 21, HP: 100, MaxHP: 100},
		{ID: 3, Owner: SelfSlot, HP: 100, MaxHP: 100},
	}
	original := append([]Entity(nil), ents...)
	if refused := PlaceMissionParty(&World{bounds: b}, grid, ents, 1, nil, []bool{false, true, false}, 20, 20, NewDraws(1), false); refused != 0 {
		t.Fatalf("unexpected refused members: %d", refused)
	}
	if ents[0] != original[0] || ents[2] != original[2] {
		t.Fatal("authored or saved actor was moved, including the saved blocked cell")
	}
	for _, i := range []int{1, 3} {
		e := ents[i]
		if e.OffMap || !terrainOpenFootprintIn(b, grid, e, e.X, e.Y) {
			t.Fatalf("actor %d not placed on fully open ground: %+v", i, e)
		}
		for j, other := range ents {
			if i != j && footprintsOverlap(e.X, e.Y, e.TokenSize, other.X, other.Y, other.TokenSize) {
				t.Fatalf("actor %d overlaps actor %d", i, j)
			}
		}
	}
	PlaceMissionParty(&World{bounds: b}, grid, original, 1, nil, []bool{false, true, false}, 20, 20, NewDraws(1), false)
	if !reflect.DeepEqual(original, ents) {
		t.Fatal("same inputs produced different placement")
	}

	// Each player's hero is offered the drop cell; the next one scatters.
	heroes := []Entity{
		{ID: 0, Owner: 1, X: 30, Y: 30, HP: 100, MaxHP: 100},
		{ID: 1, Owner: 2, HP: 100, MaxHP: 100},
		{ID: 2, Owner: 3, HP: 100, MaxHP: 100},
	}
	refused := PlaceMissionParty(&World{bounds: b}, make([]byte, 1600), heroes, 0, nil, []bool{true, false, false}, 20, 20, NewDraws(1), false)
	if second, third := heroes[1], heroes[2]; refused != 0 || second.X != 20 || second.Y != 20 || third.OffMap || third.X == 20 && third.Y == 20 {
		t.Fatalf("refused %d, heroes at (%d,%d) and (%d,%d), want the drop cell and a cell beside it", refused, second.X, second.Y, third.X, third.Y)
	}
}
