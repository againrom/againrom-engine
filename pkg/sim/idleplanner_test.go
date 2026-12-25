package sim

import "testing"

// An idle Teleport-ready computer unit with a hostile 8 cells away inside
// its attack range takes the in-place attack order on it and does not
// move. R2-ENGINE-3001, R2-ENGINE-501.
func TestIdlePlannerAttacksTheNearestHostileInRangeWithoutMoving(t *testing.T) {
	w := teleportWorld(t, true, true, 10, 30, 0, 30)
	self := &w.entities[0]
	self.Reach, self.ScanRange = 8, 10
	self.Book.Slots[22].Defensive = 1 // Teleport is defensive; no engage draw to cast.
	self.AttackCharge, self.AlwaysHits, self.DamageBase = 1, true, 1
	self.Facing = 64
	w.entities[1].X = self.X + 8
	if got := w.attackRange(0); got != 8 {
		t.Fatalf("fixture attack range %d, want 8", got)
	}
	regWithdrawalPass(w, nil)
	got := w.entities[0]
	if len(w.bookCasts) != 0 || !got.HasAttackTarget || got.AttackTarget != 2 || !got.AcquirePursuit || got.HasTarget {
		t.Fatalf("idle planner left casts %+v victim %d/%t acquisition %t destination %t",
			w.bookCasts, got.AttackTarget, got.HasAttackTarget, got.AcquirePursuit, got.HasTarget)
	}
	landed := false
	for range 40 {
		Step(w, nil)
		self, hero := w.entities[0], w.entities[1]
		if self.X != 20 || self.Y != 20 || self.HasTarget || len(w.bookCasts) != 0 {
			t.Fatalf("idle planner moved to (%d,%d), destination %t, casts %+v",
				self.X, self.Y, self.HasTarget, w.bookCasts)
		}
		if hero.HP < 100 {
			landed = true
			break
		}
	}
	if !landed {
		t.Fatal("the in-place attack on the hostile 8 cells away never landed")
	}
}

// An idle Teleport-ready computer unit whose only hostile stands beyond its
// attack range stays where it is and walks nowhere.
func TestIdlePlannerStaysWhenEveryHostileIsBeyondItsRange(t *testing.T) {
	w := teleportWorld(t, true, true, 10, 30, 0, 30)
	self := &w.entities[0]
	self.Reach = 6
	self.Facing = 64
	w.entities[1].X = self.X + 8
	regWithdrawalPass(w, nil)
	got := w.entities[0]
	if len(w.bookCasts) != 0 || got.HasAttackTarget || got.HasTarget || got.X != 20 || got.Y != 20 {
		t.Fatalf("idle planner acted beyond range: casts %+v victim %t destination %t at (%d,%d)",
			w.bookCasts, got.HasAttackTarget, got.HasTarget, got.X, got.Y)
	}
	for range 20 {
		Step(w, nil)
		got = w.entities[0]
		if len(w.bookCasts) != 0 || got.HasAttackTarget || got.HasTarget || got.X != 20 || got.Y != 20 {
			t.Fatalf("idle planner walked beyond range: casts %+v victim %t destination %t at (%d,%d)",
				w.bookCasts, got.HasAttackTarget, got.HasTarget, got.X, got.Y)
		}
	}
}
