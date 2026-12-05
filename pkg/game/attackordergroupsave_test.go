package game

import (
	"slices"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

func attackOrderGroupOf(w *sim.World, id sim.EntityID) (sim.SavedGroup, []sim.EntityID, bool) {
	groups, _, _ := w.SavedGroups()
	for _, g := range groups {
		var members []sim.EntityID
		for _, m := range g.Members {
			members = append(members, m.Entity)
		}
		if slices.Contains(members, id) {
			return g, members, true
		}
	}
	return sim.SavedGroup{}, nil, false
}

// TestAnAttackOrderGroupRoundTripsThroughSAV: the attack order's fresh order-0
// Group and its members in command order come back from SAV through the
// existing Group records (AI-1111).
func TestAnAttackOrderGroupRoundTripsThroughSAV(t *testing.T) {
	f := currentPoolFixtureFront(t, 91, 92)
	if err := f.App("attack order group save").OpenMission(f.MissionOpener(10)); err != nil {
		t.Fatal(err)
	}
	actors := []sim.Entity{
		{ID: 1, Owner: sim.SelfSlot, Group: 1, X: 10, Y: 10},
		{ID: 2, Owner: sim.SelfSlot, Group: 1, X: 10, Y: 12},
		{ID: 3, Owner: sim.SelfSlot, Group: 2, X: 12, Y: 12},
		{ID: 4, Owner: sim.SelfSlot, Group: 1, X: 8, Y: 10},
		{ID: 9, Owner: 3, Group: 3, X: 11, Y: 11},
	}
	for i := range actors {
		actors[i].HP, actors[i].MaxHP, actors[i].Reach, actors[i].AttackCharge = 100, 100, 1, 40
		actors[i].TokenSize, actors[i].TypeID, actors[i].Speed, actors[i].ScanRange = 1, 1, 10, 5
		actors[i].HealthRegenPeriod, actors[i].ManaRegenPeriod, actors[i].Capacity = 1, 1, data.UnitCapacity()
	}
	var relations sim.Relations
	relations.Set(sim.SelfSlot, 3, 1)
	relations.Set(3, sim.SelfSlot, 1)
	w, err := sim.NewRelatedWorld(1, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, relations)
	if err != nil {
		t.Fatal(err)
	}
	f.live.world, f.live.mission.state.World = insertFixtureRuntimeIDs(w), w
	w = f.live.world
	sim.Step(w, []sim.Command{sim.Attack(3, 9), sim.Attack(1, 9), sim.Attack(2, 9)})
	g, members, ok := attackOrderGroupOf(w, 1)
	if !ok || g.AI[0x20] != 0 || !slices.Equal(members, []sim.EntityID{3, 1, 2}) {
		t.Fatalf("before SAVE the attacker stands in Group %d at order %d with %v, want order 0 with [3 1 2]", g.ID, g.AI[0x20], members)
	}
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw)
	if w.Hash() != cold.live.world.Hash() {
		t.Fatal("the attack order Group SAVE changed the World on cold LOAD")
	}
	back, backMembers, ok := attackOrderGroupOf(cold.live.world, 1)
	if !ok || back.ID != g.ID || back.Selector != g.Selector || back.AI[0x20] != 0 || !slices.Equal(backMembers, members) {
		t.Fatalf("after cold LOAD the attacker stands in Group %d selector %d order %d with %v, want Group %d selector %d order 0 with %v",
			back.ID, back.Selector, back.AI[0x20], backMembers, g.ID, g.Selector, members)
	}
	if _, rest, ok := attackOrderGroupOf(cold.live.world, 4); !ok || !slices.Equal(rest, []sim.EntityID{4}) {
		t.Fatalf("after cold LOAD the unselected unit stands with %v, want alone in its Group", rest)
	}
}
