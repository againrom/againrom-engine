package mapload_test

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A member kept from the last mission starts the next one with the action-run
// end he carried (SAV-1355); a member built in the town starts with an
// unknown run end, which the first tick sets.
func TestAKeptMemberStartsWithItsCarriedActionRunEnd(t *testing.T) {
	t.Parallel()

	kept := joinParty()
	kept[0].Kept = &mapload.KeptActor{Done: 1, Deadline: 577}
	w, st, err := mapload.StartMission(joinMap(), joinTable(), mapload.DifficultyNormal, kept)
	if err != nil {
		t.Fatalf("StartMission: %v", err)
	}
	if got := joinEntity(t, w, st.IDs[0]).ActionClock; got != (sim.ActionClock{Known: true, End: 577}) {
		t.Fatalf("kept member action clock = %+v, want known end 577", got)
	}

	w, st, err = mapload.StartMission(joinMap(), joinTable(), mapload.DifficultyNormal, joinParty())
	if err != nil {
		t.Fatalf("StartMission: %v", err)
	}
	if got := joinEntity(t, w, st.IDs[0]).ActionClock; got.Known {
		t.Fatalf("town-built member action clock = %+v, want unknown", got)
	}
}

// A kept member starts with the maxima, the kill value and the hand-over mark
// he holds; a change that derives him ends the maxima and nothing else
// (UNIT-351, HERO-216, R2-ENGINE-6289).
func TestAKeptMemberHoldsHisNumbersUntilADerive(t *testing.T) {
	t.Parallel()

	table := joinTable()
	start := func(p mapload.PartyMember) sim.Entity {
		t.Helper()
		w, st, err := mapload.StartMission(joinMap(), table, mapload.DifficultyNormal, []mapload.PartyMember{p})
		if err != nil {
			t.Fatalf("StartMission: %v", err)
		}
		return joinEntity(t, w, st.IDs[0])
	}
	derived := start(joinParty()[0])
	kept := joinParty()[0]
	kept.Kept = &mapload.KeptActor{Done: 1, Deadline: 577, HealthMax: derived.MaxHP + 7, ManaMax: derived.MaxMana + 3,
		KillValue: 777, KillValueHeld: true, HandedOver: true}
	if e := start(kept); e.MaxHP != derived.MaxHP+7 || e.HP != e.MaxHP || e.MaxMana != derived.MaxMana+3 || e.XPValue != 777 || !e.HandedOver {
		t.Fatalf("kept member starts with health %d/%d, mana %d, kill value %d, mark %v", e.HP, e.MaxHP, e.MaxMana, e.XPValue, e.HandedOver)
	}
	for name, derive := range map[string]bool{"no derive": false, "derive": true} {
		p, health := mapload.CloneParty([]mapload.PartyMember{kept})[0], derived.MaxHP+7
		if derive {
			health = derived.MaxHP
		}
		if err := mapload.UpdatePartyLoad(kept, &p, table, true, derive); err != nil {
			t.Fatal(err)
		}
		if e := start(p); e.MaxHP != health || e.XPValue != 777 || !e.HandedOver {
			t.Fatalf("%s: health maximum %d, kill value %d, mark %v, want %d, 777, true", name, e.MaxHP, e.XPValue, e.HandedOver, health)
		}
	}
	// Plain armour derives nobody unless the load crosses a step (HERO-251).
	bare := mapload.MaterializePartyCarry(kept, table)
	for _, tc := range []struct {
		name  string
		cell  int
		piece sim.ItemInstance
		holds bool
	}{
		{"light shield", 1, sim.ItemInstance{Code: 0x0201, Weight: 1, WeightPresent: true}, true},
		{"heavy shield", 1, sim.ItemInstance{Code: 0x0201, Weight: 32000, WeightPresent: true}, false},
		{"shield with an effect", 1, sim.ItemInstance{Code: 0x0201, Weight: 1, WeightPresent: true, Effects: make([]sim.ItemEffect, 1)}, false},
		{"weapon", 0, sim.ItemInstance{Code: 0x0101, Weight: 1, WeightPresent: true}, false},
	} {
		on := mapload.CloneParty([]mapload.PartyMember{bare})[0]
		on.Carry.EquippedItems[tc.cell], on.Carry.Equipped[tc.cell] = tc.piece, tc.piece.Code
		off := mapload.CloneParty([]mapload.PartyMember{bare})[0]
		for way, change := range map[string][2]*mapload.PartyMember{"put on": {&bare, &on}, "taken off": {&on, &off}} {
			before, after := mapload.CloneParty([]mapload.PartyMember{*change[0]})[0], change[1]
			if err := mapload.UpdatePartyLoad(before, after, table, true, true); err != nil {
				t.Fatal(err)
			}
			if got := after.Kept.HealthMax != 0; got != tc.holds {
				t.Errorf("%s %s: holds his maximum %v, want %v", tc.name, way, got, tc.holds)
			}
		}
	}
	if kept.Kept.HealthMax != derived.MaxHP+7 {
		t.Fatal("the derive wrote through the carrier")
	}
}

// The carrier is copied whole with the member, so a later write to one copy's
// lists does not reach the other.
func TestKeptActorClonesItsLists(t *testing.T) {
	t.Parallel()

	in := mapload.PartyMember{ID: "a", Kept: &mapload.KeptActor{Deadline: 9, StaticRoute: []uint16{1}, OrderRing: []uint16{2}}}
	out := mapload.CloneParty([]mapload.PartyMember{in})[0]
	if out.Kept == in.Kept || out.Kept.Deadline != 9 {
		t.Fatalf("clone kept = %+v", out.Kept)
	}
	out.Kept.StaticRoute[0], out.Kept.OrderRing[0] = 7, 7
	if in.Kept.StaticRoute[0] != 1 || in.Kept.OrderRing[0] != 2 {
		t.Fatal("clone shares its lists with the source")
	}
}

// The party a mission carries out holds no kept-actor state; the town fills
// it from the World for each member the mission kept.
func TestCarryPartyDropsTheKeptActor(t *testing.T) {
	t.Parallel()

	in := []mapload.PartyMember{{ID: "a", Kept: &mapload.KeptActor{Deadline: 9}}}
	out := mapload.CarryParty(in, nil, nil)
	if len(out) != 1 || out[0].Kept != nil || in[0].Kept == nil {
		t.Fatalf("carried kept = %+v, source kept = %+v", out[0].Kept, in[0].Kept)
	}
}
