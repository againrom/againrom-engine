package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A strike reads the worn weapon when its wind-up ends: with the staff taken
// off meanwhile the mage strikes with what he has, through a SAVE and a LOAD
// in the wind-up (MAGIC-540, MAGIC-377, R2-ENGINE-1763).
func TestAStaffTakenOffInTheWindUpLeavesABlow(t *testing.T) {
	f := midStrikeCastFront(t)
	staff := sim.ItemInstance{Code: 0x0101, Kind: 2, WeightPresent: true, Weight: 3,
		SourceEquipment: sim.SourceEquipment{Class: sim.SourceWeapon, DefinitionRow: 1},
		Effects:         []sim.ItemEffect{{Kind: 41, Operand: 6 | 10<<16}}}
	actors := f.live.world.Entities()
	actors[0].HasAttackTarget, actors[0].AttackTarget = false, 0
	actors[0].AttackPhase, actors[0].AttackCountdown = sim.AttackReady, 0
	w, err := sim.NewStockedSpelledWorld(17, f.live.world.Bounds(), sim.ModeCanonical, sim.Terrain{}, actors, nil, f.live.world.Relations(), nil,
		[]sim.Stock{{ID: 1, ItemInstances: []sim.ItemInstance{staff}}}, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	// LOAD makes the session timer and the Player's Diary where the file has none.
	w.ConstructSessionHead()
	w.SetDiaryUnits(f.Table.Units.Len(), nil)
	f.live.world, f.live.mission.state.World = w, w
	sim.Step(w, []sim.Command{sim.Equip(1, 0, 1)})
	sim.Step(w, []sim.Command{sim.Attack(1, 3)})
	for tick := 0; pendingVictimEntity(t, w, 1).AttackPhase != sim.AttackCasting; tick++ {
		if tick == 40 {
			t.Fatalf("the worn staff started no cast: %+v", pendingVictimEntity(t, w, 1))
		}
		sim.Step(w, nil)
	}
	sim.Step(w, []sim.Command{sim.Unequip(1, 1)})
	mage := pendingVictimEntity(t, w, 1)
	if mage.WeaponSpell != 0 || mage.AttackPhase != sim.AttackCasting || mage.AttackCountdown < 2 {
		t.Fatalf("fixture: no wind-up without the staff: %+v", mage)
	}
	hp := pendingVictimEntity(t, w, 3).HP
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw).live.world
	for range mage.AttackCountdown {
		if pendingVictimEntity(t, w, 3).HP != hp {
			t.Fatal("the blow landed before the wind-up ended")
		}
		if events := sim.StepObserved(w, nil); len(events) != 0 {
			t.Fatalf("the staff in the pack released %+v", events)
		}
		sim.Step(cold, nil)
		assertCurrentWorldEqual(t, w, cold, "wind-up without the staff")
	}
	if got := pendingVictimEntity(t, w, 3).HP; got >= hp || pendingVictimEntity(t, w, 1).AttackPhase != sim.AttackRelaxing {
		t.Fatalf("victim HP %d from %d, phase %d; want a blow and its recovery", got, hp, pendingVictimEntity(t, w, 1).AttackPhase)
	}
}
