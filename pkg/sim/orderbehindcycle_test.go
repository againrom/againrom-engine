package sim

import (
	"encoding/binary"
	"testing"
)

// A pickup given at any update of a running archer cycle ends the retained
// attack when the cycle ends, whichever update of the cycle the order lands on,
// so the archer walks with no victim and the cycle does not stay latched.
func TestPickupBehindACycleEndsTheAttack(t *testing.T) {
	for k := 70; k <= 84; k++ {
		w := lcPlayerWorld(t)
		w.sacks = []Sack{{X: 17, Y: 20, Gold: 500}}
		for i := 2; i < k; i++ {
			Step(w, nil)
		}
		stepRead(w, []Command{PickUp(1, CellPoint{X: 17, Y: 20})})
		for j := 0; j < 200; j++ {
			Step(w, nil)
		}
		if e := w.entities[0]; e.HasAttackTarget || e.AttackPhase != AttackReady {
			t.Fatalf("order at update %d: attack held %t in phase %d after the walk, want none", k, e.HasAttackTarget, e.AttackPhase)
		}
	}
}

// Once the old cycle ends the archer may acquire the victim anew.
func TestPickupOfAVanishedSackCanReacquireAfterTheCycle(t *testing.T) {
	for _, gone := range []int{2, 3, 4, 6} {
		w := lcPlayerWorld(t)
		w.sacks = []Sack{{X: 21, Y: 20, Gold: 500}}
		for i := 2; i < 75; i++ {
			Step(w, nil)
		}
		stepRead(w, []Command{PickUp(1, CellPoint{X: 21, Y: 20})})
		picked := false
		for j := 1; j <= 120 && w.entities[0].PendingOrder.Kind == PendingPickup; j++ {
			if j == gone {
				w.sacks = nil
			}
			Step(w, nil)
			picked = picked || w.entities[0].ActorState == actorStatePickupComplete
		}
		e := w.entities[0]
		if e.PendingOrder.Kind == PendingPickup || picked && (e.HasAttackTarget || e.AttackPhase != AttackReady) ||
			!picked && (!e.HasAttackTarget || e.AttackTarget != lcVictimID || !e.AcquirePursuit) {
			t.Fatalf("sack gone at %d: action 2 %v, archer %+v", gone, picked, e)
		}
	}
}

// An imported order whose progress byte reads one settles to zero at the ready
// turn between two cycles of a continuous fight.
func TestImportedProgressByteSettlesBetweenCycles(t *testing.T) {
	w := targetOrderWorld(t)
	e, o := &w.entities[0], w.savedOrder(1)
	e.AttackCharge, e.AttackRelax = 3, 2
	w.entities[1].HP, w.entities[1].MaxHP = 30000, 30000
	e.AttackTarget, e.HasAttackTarget = 2, true
	e.AttackPhase, e.AttackCountdown = AttackCharging, 3
	o.Raw[9] = 1
	binary.LittleEndian.PutUint32(o.Raw[0xc:], 2)
	for k := 1; k <= 40; k++ {
		Step(w, nil)
		if w.savedOrder(1).Raw[9] == 0 {
			return
		}
	}
	t.Fatalf("the progress byte stayed %d through 40 updates of a continuous fight", w.savedOrder(1).Raw[9])
}
