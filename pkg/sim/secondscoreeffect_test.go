package sim

import "testing"

// AI-COST-071, R2-ENGINE-1495 and R2-ENGINE-1496: the ordinary scorer adds
// 0x7f for a candidate under Stone Curse, spell 20 of the first game's table
// and 18 of the second's; the stand-ground scorer reads no effect.
func TestTheOrdinaryScoreAddsTheStoneCurseCost(t *testing.T) {
	t.Parallel()
	eachGame(t, func(t *testing.T, second bool) {
		self := asFighter(asHero, asSide, 30, 40)
		self.Facing, self.Mind = 64, 0
		w := asWorld(t, second, self, asFighter(asFoeA, SelfSlot, 30, 39))
		w.spells = []SpellRule{{ID: 18}, {ID: 20}}
		curse, other := uint16(20), uint16(18)
		if second {
			AssignSecondGameArms(w.spells)
			curse, other = other, curse
		}
		base, standing := w.candidateCost(0, 1, orderGuard), w.candidateCost(0, 1, orderStandGround)
		w.attached = append(w.attached, ActiveEffect{Target: asFoeA, Spell: other, Remaining: 100})
		if w.candidateCost(0, 1, orderGuard) != base {
			t.Fatal("another effect changed the score")
		}
		w.attached = append(w.attached[:0], ActiveEffect{Target: asFoeA, Spell: curse, Remaining: 100})
		if got := w.candidateCost(0, 1, orderGuard); got != base+0x7f {
			t.Fatalf("ordinary score %d, want %d", got, base+0x7f)
		}
		if got := w.candidateCost(0, 1, orderStandGround); got != standing {
			t.Fatalf("stand-ground score %d with the effect, %d without", got, standing)
		}
	})
}

// R2-ENGINE-4340.
func TestTheSecondGameAwayCellScalesByTheLargerAxis(t *testing.T) {
	t.Parallel()
	w := asWorld(t, true, asFighter(asHero, asSide, 10, 10), asFighter(asFoeA, SelfSlot, 13, 14))
	a := &w.entities[0]
	a.Stride = NativeStride{Present: true, FromX: 10, FromY: 10, ToX: 11, ToY: 10, StepX: 64, Direction: 2}
	a.Transit, a.TransitTotal = 3, 4
	var o SavedActorOrder
	w.recordBlow(0, 1, &o)
	if o.Strike.Away != 24<<8+19 {
		t.Fatalf("fractional vector gave %04x", o.Strike.Away)
	}
	for _, tc := range []struct {
		name         string
		ax, ay       int32
		vx, vy       int32
		wantX, wantY int32
	}{
		{"south-east", 10, 10, 13, 14, 20, 24},
		{"north-west", 30, 30, 27, 26, 19, 16},
		{"east", 10, 10, 12, 10, 22, 10},
		{"past east edge", 60, 10, 62, 10, 72, 10},
		{"west borrow", 5, 12, 2, 12, 248, 11},
		{"east carry", 248, 12, 252, 12, 6, 13},
		// A caster inside its own cloud strikes its own cell: no line, so
		// the scale divides by zero and the cell is 0 (R2-ENGINE-1898).
		{"on the victim's own cell", 10, 10, 10, 10, 0, 0},
	} {
		w := asWorld(t, true, asFighter(asHero, asSide, 1, 1), asFighter(asFoeA, SelfSlot, 2, 2))
		w.entities[0].X, w.entities[0].Y = tc.ax, tc.ay
		w.entities[1].X, w.entities[1].Y = tc.vx, tc.vy
		var o SavedActorOrder
		w.recordBlow(0, 1, &o)
		if got := (cell{int32(o.Strike.Away & 0xff), int32(o.Strike.Away >> 8)}); got != (cell{tc.wantX, tc.wantY}) {
			t.Errorf("%s: away cell %v, want (%d,%d)", tc.name, got, tc.wantX, tc.wantY)
		}
	}
}
