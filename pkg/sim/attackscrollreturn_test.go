package sim

import "testing"

// In the second game a unit attack order with a victim gives every listed
// member its parked scroll back before any order is dealt (R2-ENGINE-2881):
// a reserved scroll is returned and the member takes the order. The first
// game's member keeps refusing the order while the scroll is reserved.
func TestASecondGameAttackOrderReturnsAParkedScroll(t *testing.T) {
	scrollQueueGames(t, func(t *testing.T, second bool) {
		w := scrollQueueWorld(t, second, 1)
		// One batch: the scroll is reserved when the attack order is dealt.
		Step(w, []Command{UseScrollAt(1, 0, CellPoint{X: 6, Y: 5}), Attack(1, 2)})
		returned := len(w.scrollCasts) == 0 && teleportStack(w) == 1
		if returned != second {
			t.Fatalf("second=%t: scroll returned %t, casts %+v pack %+v", second, returned, w.scrollCasts, w.carried[0])
		}
		if second && !w.entities[0].HasAttackTarget {
			t.Fatalf("the member did not take the order after its scroll was returned: %+v", w.entities[0])
		}
	})
}
