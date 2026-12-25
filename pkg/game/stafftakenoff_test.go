package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A cast begun with a staff keeps the staff's spell: with the staff taken off in
// the wind-up the mage casts it all the same, once, through a SAVE and a LOAD in
// the wind-up (ANIM-775, DIV-7518).
func TestAStaffTakenOffInTheWindUpStillCasts(t *testing.T) {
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
	startFixtureWorld(t, f, w)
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
	if mage.WeaponSpell != 0 || mage.HeldCastSpell != 6 || mage.AttackPhase != sim.AttackCasting || mage.AttackCountdown < 2 {
		t.Fatalf("fixture: no wind-up without the staff: %+v", mage)
	}
	hp := pendingVictimEntity(t, w, 3).HP
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw).live.world
	for left := mage.AttackCountdown; left > 0; left-- {
		if pendingVictimEntity(t, w, 3).HP != hp {
			t.Fatal("the cast landed before the wind-up ended")
		}
		events := sim.StepObserved(w, nil)
		if cast := len(events) == 1 && events[0].Spell == 6 && events[0].Caster == 1 && events[0].Target == 3; cast != (left == 1) || !cast && len(events) != 0 {
			t.Fatalf("%d steps before the end of the wind-up: released %+v", left-1, events)
		}
		sim.Step(cold, nil)
		assertCurrentWorldEqual(t, w, cold, "wind-up without the staff")
	}
	if mage = pendingVictimEntity(t, w, 1); mage.AttackPhase != sim.AttackRelaxing || mage.HeldCastSpell != 0 {
		t.Fatalf("after the cast: phase %d, held spell %d; want the recovery and none", mage.AttackPhase, mage.HeldCastSpell)
	}
}
