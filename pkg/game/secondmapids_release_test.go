package game

import (
	"maps"
	"slices"
	"testing"

	"againrom/pkg/sim"
)

// The second game's first shipped mission starts with every map-placed
// creature, person and structure under 0x6000 plus its map id, the hero under
// 1, and a summoned creature takes the lowest free id (R2-ENGINE-950,
// R2-ENGINE-857). A SAVE and its LOAD keep every id and the next one. Fails
// while the map's objects take the allocator's low ids.
func TestReleaseSecondMissionKeysMapObjectsByMapID(t *testing.T) {
	f, app := secondCheatMission(t, false, false)
	w := f.live.world
	party := f.live.mission.ids
	actors, structures := 0, 0
	for _, e := range w.Entities() {
		switch {
		case slices.Contains(party, e.ID):
			if e.SourceBinding.RuntimeID == 0 || int(e.SourceBinding.RuntimeID) > len(party) {
				t.Errorf("party actor %d holds id %d of a party of %d", e.ID, e.SourceBinding.RuntimeID, len(party))
			}
		case e.MapUnitID != 0:
			actors++
			if e.SourceBinding.RuntimeID != 0x6000+uint32(e.MapUnitID) {
				t.Errorf("the actor of map id %d holds id %d", e.MapUnitID, e.SourceBinding.RuntimeID)
			}
		}
	}
	rows, _, _ := w.SavedStructures()
	for _, s := range rows {
		structures++
		if s.RuntimeID != 0x6000+s.AuthoredID {
			t.Errorf("the structure of map id %d holds id %d", s.AuthoredID, s.RuntimeID)
		}
	}
	if actors == 0 || structures == 0 {
		t.Fatalf("the mission holds %d map actors and %d structures", actors, structures)
	}
	next := w.NextRuntimeID()
	if next == 0 || next >= 0x6000 {
		t.Fatalf("the next created unit takes id %d", next)
	}
	known := map[sim.EntityID]bool{}
	for _, e := range w.Entities() {
		known[e.ID] = true
	}
	secondCheatUnlock(t, f, app)
	secondCheatLines(t, f, app, "#summon 1 "+secondCheatActorName(t, f, f.Table.Units))
	made := 0
	for _, e := range w.Entities() {
		if !known[e.ID] {
			made++
			if e.SourceBinding.RuntimeID != next {
				t.Errorf("the summoned creature holds id %d, want %d", e.SourceBinding.RuntimeID, next)
			}
		}
	}
	if made != 1 {
		t.Fatalf("the summon made %d creatures", made)
	}

	ids := func(w *sim.World) map[sim.EntityID]uint32 {
		out := map[sim.EntityID]uint32{}
		for _, e := range w.Entities() {
			out[e.ID] = e.SourceBinding.RuntimeID
		}
		return out
	}
	out := secondMissionSaveDirectory(t)
	secondMissionNamedSave(t, f, app, out, "Ids")
	cold, _ := secondMissionColdAt(t, out, secondSaveFile(t, out, "Ids"), 10)
	loaded, _, _ := cold.live.world.SavedStructures()
	sameStructure := func(a, b sim.SavedStructure) bool { return a.ID == b.ID && a.RuntimeID == b.RuntimeID }
	if !maps.Equal(ids(cold.live.world), ids(w)) || !slices.EqualFunc(loaded, rows, sameStructure) || cold.live.world.NextRuntimeID() != w.NextRuntimeID() {
		t.Fatalf("the LOAD holds other ids: %v, want %v; next %d, want %d", ids(cold.live.world), ids(w), cold.live.world.NextRuntimeID(), w.NextRuntimeID())
	}
	t.Logf("%d map actors, %d structures, summoned under %d", actors, structures, next)
}
