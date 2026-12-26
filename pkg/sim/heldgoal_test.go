package sim

import "testing"

// A computer's Move member next to its held goal plans where it stands in the
// second game: idle, or at the foe in reach. It is not latched, its order
// keeps the cell, and the first pass that finds the cell open sends it there
// (R2-ENGINE-5463, R2-ENGINE-6292). In the first game every pass sends the
// walk again (AI-659).
func TestAMoveMemberBesideItsHeldGoalPlansThere(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, foe := range []bool{false, true} {
			goal := cell{x: 11, y: 10}
			ents := []Entity{asFighter(1, asSide, 10, 10), asFighter(2, asSide, goal.x, goal.y)}
			if foe {
				ents = append(ents, asFighter(3, SelfSlot, 9, 10))
			}
			w := asWorld(t, second, ents...)
			wakeGroups(w)
			w.commandGroup([]int{0}, orderMove, goal)
			w.walkAtStateOne([]int{0})
			w.issueGroupDestination([]int{0}, goal)
			keeps := func(when string) {
				t.Helper()
				if o := w.savedOrder(1); latched(o) || o.walkCell() != goal {
					t.Fatalf("foe %v, %s: latched %v, order cell %v; want no latch and %v", foe, when, latched(o), o.walkCell(), goal)
				}
			}
			w.savedGroupMove(w.savedGroupFor(1).ID, 0, w.savedOrder(1))
			keeps("goal held")
			if e := w.entities[0]; e.HasTarget == second || e.HasAttackTarget != (second && foe) {
				t.Fatalf("foe %v: walks %v, attacks %v beside the held goal", foe, e.HasTarget, e.HasAttackTarget)
			}
			if !w.takeOffMap(1) {
				t.Fatal("fixture: the holder stayed")
			}
			w.savedGroupMove(w.savedGroupFor(1).ID, 0, w.savedOrder(1))
			keeps("goal open")
			if e := w.entities[0]; !e.HasTarget || e.HasAttackTarget || e.TargetX != goal.x || e.TargetY != goal.y {
				t.Fatalf("foe %v: the open goal was not walked to: %+v", foe, e)
			}
		}
	})
}

// A player's plain walk to a far cell, closed in by enemies, keeps its order
// and strikes nobody in the second game (R2-ENGINE-7675). In the first game
// the refused walk fights the enemies beside it (AI-1221).
func TestAWalkClosedByEnemiesKeepsItsOrderInTheSecondGame(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		ents := []Entity{asFighter(1, SelfSlot, 10, 10)}
		id := EntityID(2)
		for dx := int32(-1); dx <= 1; dx++ {
			for dy := int32(-1); dy <= 1; dy++ {
				if dx != 0 || dy != 0 {
					ents = append(ents, asFoe(id, 10+dx, 10+dy))
					id++
				}
			}
		}
		w := asWorld(t, second, ents...)
		Step(w, []Command{MoveTo(1, CellPoint{X: 30, Y: 10})})
		asRun(w, 600)
		var hurt int32
		for _, e := range w.entities[1:] {
			hurt += e.MaxHP - e.HP
		}
		e := w.entities[0]
		if !e.HasTarget || e.TargetX != 30 || e.TargetY != 10 || e.X != 10 || e.Y != 10 {
			t.Fatalf("the walk was not kept: %+v", e)
		}
		if second == (hurt > 0) {
			t.Fatalf("damage dealt %d under the move order", hurt)
		}
		if o := w.savedOrder(1); second && (o == nil || o.State != 1) {
			t.Fatalf("the move order was stood down: %+v", o)
		}
	})
}
