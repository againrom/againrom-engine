package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// The second game's mission 60, the installed map: the five ogres of group 1
// stand on their placement cells, and the ogre of group 2 is sent by the map's
// first trigger on a patrol from its cell toward (82,83).
func TestReleaseSecondMissionSixtyOgreOfGroupTwoPatrols(t *testing.T) {
	f := secondGameFront(t)
	defs, err := LoadDefinitionsOf(f.Archives.Containers, f.Archives.Base.Profile)
	if err != nil {
		t.Fatal(err)
	}
	party := MissionPartyAs(false, defs.StartWeapon, defs.Bodies, defs.Table)
	ms, err := StartMission(f.Archives.Containers, 60, defs.Table, mapload.DifficultyNormal, party)
	if err != nil {
		t.Fatal(err)
	}
	w := ms.World
	type cell struct{ x, y int32 }
	start := map[sim.EntityID]cell{}
	for _, e := range w.Entities() {
		if e.Owner == 4 && (e.Group == 1 || e.Group == 2) {
			start[e.ID] = cell{e.X, e.Y}
		}
	}
	if len(start) != 6 {
		t.Fatalf("%d ogres of owner 4 in groups 1 and 2, want 6", len(start))
	}
	for range 600 {
		sim.Step(w, nil)
	}
	for _, e := range w.Entities() {
		s, ok := start[e.ID]
		if !ok {
			continue
		}
		if e.Group == 1 && (e.X != s.x || e.Y != s.y) {
			t.Errorf("group 1 ogre %d left its cell (%d,%d) for (%d,%d)", e.ID, s.x, s.y, e.X, e.Y)
		}
		if e.Group == 2 && (e.X <= s.x+2 || e.Y <= s.y+2 || e.X > 82 || e.Y > 83) {
			t.Errorf("group 2 ogre %d is at (%d,%d), want it walking from (%d,%d) toward (82,83)", e.ID, e.X, e.Y, s.x, s.y)
		}
	}
}
