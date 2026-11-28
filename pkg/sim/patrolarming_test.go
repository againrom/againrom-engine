package sim

import (
	"encoding/binary"
	"testing"
)

// The command that arms a patrol writes the entity's ring and the order block
// byte for byte: the ring's two nodes, the post at the actor's cell, the
// cursor at the clamped destination, a clear latch and activity.
func TestPatrolArmingWritesRingPostCursorAndLatch(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{false, true} {
		w := asWorld(t, second, asFighter(asHero, SelfSlot, 30, 40))
		w.commandPatrol([]int{0}, cell{x: 44, y: 41})
		e := w.entities[0]
		if e.ActorState != actorStatePatrol || e.PatrolLeg != patrolLegTail ||
			e.PatrolHeadX != 30 || e.PatrolHeadY != 40 || e.PatrolTailX != 44 || e.PatrolTailY != 41 ||
			e.PostX != 30 || e.PostY != 40 {
			t.Fatalf("second=%v: entity ring %+v", second, e)
		}
		o := w.savedOrder(asHero)
		if o == nil || o.State != 0xa || !o.Authored {
			t.Fatalf("second=%v: order %+v", second, o)
		}
		head, tail := uint16(30)|40<<8, uint16(44)|41<<8
		if len(o.Patrol) != 2 || o.Patrol[0] != head || o.Patrol[1] != tail {
			t.Fatalf("second=%v: ring words %#x, want %#x %#x", second, o.Patrol, head, tail)
		}
		if got := binary.LittleEndian.Uint16(o.Raw[:]); got != head {
			t.Fatalf("second=%v: post word %#x, want %#x", second, got, head)
		}
		if got := binary.LittleEndian.Uint16(o.Raw[2:]); got != tail {
			t.Fatalf("second=%v: cursor word %#x, want %#x", second, got, tail)
		}
		if got := binary.LittleEndian.Uint32(o.Raw[4:]); got != 0 || o.Raw[8] != 0 {
			t.Fatalf("second=%v: latch %d activity %d, want 0 and 0", second, got, o.Raw[8])
		}
	}
}

// A loaded order-0xa block whose actor stands on its cursor moves the cursor
// to the next ring node and walks toward it.
func TestLoadedPatrolCursorMovesOnAtItsNode(t *testing.T) {
	t.Parallel()
	w := asWorld(t, true, asFighter(asHero, SelfSlot, 30, 40))
	w.commandPatrol([]int{0}, cell{x: 44, y: 41})
	o := w.savedOrder(asHero)
	o.Authored = false
	w.entities[0].X, w.entities[0].Y = 44, 41
	binary.LittleEndian.PutUint16(o.Raw[:], 44|41<<8)
	w.savedPatrol(0, o)
	if got, want := binary.LittleEndian.Uint16(o.Raw[2:]), uint16(30)|40<<8; got != want {
		t.Fatalf("cursor word %#x, want the head %#x (activity %d)", got, want, o.Raw[8])
	}
	if got := binary.LittleEndian.Uint32(o.Raw[4:]); got != 1 {
		t.Fatalf("latch %d, want 1", got)
	}
}
