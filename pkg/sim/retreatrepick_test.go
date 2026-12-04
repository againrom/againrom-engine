package sim

import "testing"

func secondGamePocketedRetreater(t *testing.T, intruder Entity) *World {
	t.Helper()
	w := pocketedRetreater(t, intruder)
	w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	return w
}

// R2-ENGINE-2530
func TestSecondGameRefusedRetreatKeepsTheOrderAndPicksTheHostileInReach(t *testing.T) {
	w := secondGamePocketedRetreater(t, retreatIntruder(2, 21, 20))
	commandBeforePass(w, []Command{GroupRetreat(1, SelfSlot, 91)})

	got := w.entities[0]
	if got.ActorState != actorStateRetreat {
		t.Fatalf("state after the refused flee = %d, want Retreat %d", got.ActorState, actorStateRetreat)
	}
	if got.X != 20 || got.Y != 20 || got.HasTarget {
		t.Fatalf("unit at (%d,%d) with destination %t, want it standing on (20,20) with none", got.X, got.Y, got.HasTarget)
	}
	if !got.HasAttackTarget || got.AttackTarget != 2 {
		t.Fatalf("unit holds attack %t on %d, want its hostile 2", got.HasAttackTarget, got.AttackTarget)
	}
}

// R2-ENGINE-2530
func TestSecondGameRefusedRetreatWithNoHostileInReachStandsUnderRetreat(t *testing.T) {
	w := secondGamePocketedRetreater(t, retreatIntruder(2, 23, 20))
	commandBeforePass(w, []Command{GroupRetreat(1, SelfSlot, 91)})
	for i := 0; i < 48; i++ {
		Step(w, nil)
		if e := w.entities[0]; e.X != 20 || e.Y != 20 || e.HasTarget || e.HasAttackTarget || e.ActorState != actorStateRetreat {
			t.Fatalf("tick %d: unit at (%d,%d) destination %t attack %t state %d, want it standing under Retreat",
				w.tick, e.X, e.Y, e.HasTarget, e.HasAttackTarget, e.ActorState)
		}
	}
}
