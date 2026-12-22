package sim

import "testing"

// A unit attack order with a victim gives every listed member its parked
// scroll back before any order is dealt (AI-490, AI-1018, R2-ENGINE-2313): a
// reserved scroll is returned and the member takes the order.
func TestAnAttackOrderReturnsAParkedScroll(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 1)
		// One batch: the scroll is reserved when the attack order is dealt.
		Step(w, []Command{UseScrollAt(1, 0, CellPoint{X: 6, Y: 5}), Attack(1, 2)})
		if len(w.scrollCasts) != 0 || teleportStack(w) != 1 {
			t.Fatalf("the scroll was not returned: casts %+v pack %+v", w.scrollCasts, w.carried[0])
		}
		if !w.entities[0].HasAttackTarget {
			t.Fatalf("the member did not take the order after its scroll was returned: %+v", w.entities[0])
		}
	})
}
